// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package queryengine

import "strings"

// planJoins finds the datasets the request reads and how to join them all.
// Datasets only formulas refer to come last.
func (builder *queryBuilder) planJoins(parts []queryPart) (joinPlan, error) {
	fields := builder.fieldsInStartOrder()

	for _, part := range parts {
		fields = append(fields, part.measures...)
	}

	return builder.joinPlanForFields(fields)
}

// partPlan finds the joins one part of a combined query needs: those for the
// fields shown, sorted and filtered on, and for the part's own measures. A part
// does not join the datasets only other parts need.
func (builder *queryBuilder) partPlan(part queryPart) (joinPlan, error) {
	fields := builder.fieldsInStartOrder()

	var partFields []requestedField

	for _, field := range fields {
		if !field.isMeasure() {
			partFields = append(partFields, field)
		}
	}

	partFields = append(partFields, part.measures...)

	return builder.joinPlanForFields(partFields)
}

func (builder *queryBuilder) joinPlanForFields(fields []requestedField) (joinPlan, error) {
	var neededNames []string
	var viewPaths [][]string

	isNeeded := make(map[string]bool)
	_, isView := builder.viewsByName[builder.firstSourceName]

	for _, field := range fields {
		datasetName := field.dataset.Name

		// In a view, a formula can refer to a dataset the view does not
		// reach.
		if isView && field.viewPath == nil {
			return joinPlan{}, newRequestError(ErrorNoJoinPath, datasetName)
		}

		if field.viewPath != nil {
			viewPaths = append(viewPaths, field.viewPath)
		}

		if !isNeeded[datasetName] {
			isNeeded[datasetName] = true
			neededNames = append(neededNames, datasetName)
		}
	}

	plan, err := builder.findPlan(neededNames, viewPaths)
	if err != nil {
		return joinPlan{}, err
	}

	if err := builder.checkPlanDatasets(plan); err != nil {
		return joinPlan{}, err
	}

	return plan, nil
}

func (builder *queryBuilder) findPlan(neededNames []string, viewPaths [][]string) (joinPlan, error) {
	if len(viewPaths) > 0 {
		return viewJoinPlan(builder.firstSourceName, viewPaths, builder.datasetsByName)
	}

	return findJoinPlan(neededNames, builder.datasetsByName)
}

// checkPlanDatasets checks the datasets joined on the way too, not only those
// the request names.
func (builder *queryBuilder) checkPlanDatasets(plan joinPlan) error {
	for _, dataset := range plan.datasets() {
		if builder.brokenDatasets[dataset.Name] {
			return newRequestError(ErrorDatasetHasErrors, dataset.Name)
		}

		if dataset.ConnectionID != plan.start.ConnectionID {
			return newRequestError(ErrorDifferentConnections, dataset.Name)
		}
	}

	return nil
}

// fieldsInStartOrder lists every field the request uses, in the order in which
// their datasets are tried as the start of the joins: dimensions, sort
// fields, date fields, filters on fields, measures, then filters on measures.
// The order matters when two datasets join each other.
func (builder *queryBuilder) fieldsInStartOrder() []requestedField {
	var firstKeys []string
	firstKeys = append(firstKeys, builder.request.Dimensions...)

	for _, sortField := range builder.request.SortBy {
		firstKeys = append(firstKeys, sortField.Field)
	}

	for _, dateField := range builder.request.DateFields {
		firstKeys = append(firstKeys, dateField.Field)
	}

	firstFields := builder.fieldsByKeys(firstKeys)
	filterFields := builder.fieldsByKeys(builder.routeFilterKeys())
	measures := builder.fieldsByKeys(builder.request.Measures)

	ordered := firstFields

	for _, field := range filterFields {
		if !field.isMeasure() {
			ordered = append(ordered, field)
		}
	}

	ordered = append(ordered, measures...)

	for _, field := range filterFields {
		if field.isMeasure() {
			ordered = append(ordered, field)
		}
	}

	return ordered
}

func (builder *queryBuilder) fieldsByKeys(keys []string) []requestedField {
	fields := make([]requestedField, 0, len(keys))

	for _, key := range keys {
		fields = append(fields, builder.field(key))
	}

	return fields
}

// allFilters is the request's own filters and its access filters, which all
// apply together. An access filter group that must all match is taken apart,
// because an application's limits may mix a field and a measure: one goes in
// WHERE, the other in HAVING, and a group cannot be split between them.
func (builder *queryBuilder) allFilters() []Filter {
	var filters []Filter
	filters = append(filters, builder.request.Filters...)
	filters = append(filters, withoutAllOfGroups(builder.request.AccessFilters)...)

	return filters
}

// routeFilterKeys are the filter fields that take part in choosing the
// joins. Outside a view, a field only an access filter names does not: a
// limit must not lead the joins through another dataset, or what the
// application checked would no longer be what the query reads. A limit on a
// measure still needs the measure worked out, which can take joins of its
// own; BuiltQuery.Datasets shows them. In a view the joins follow the view's
// own paths, which a limit cannot change.
func (builder *queryBuilder) routeFilterKeys() []string {
	_, isViewRequest := builder.viewsByName[builder.firstSourceName]

	var keys []string

	for _, key := range filterFieldKeys(builder.allFilters()) {
		field := builder.field(key)

		leftOut := builder.accessOnlyKeys[key] && !isViewRequest && !field.isMeasure()
		if leftOut {
			continue
		}

		keys = append(keys, key)
	}

	return keys
}

// filtersForPlan is the request's own filters and the access filters that
// apply to the datasets a plan joins. Outside a view, an access filter limits
// only a query, or a part of a combined one, that reads its dataset.
func (builder *queryBuilder) filtersForPlan(plan joinPlan) []Filter {
	var filters []Filter
	filters = append(filters, builder.request.Filters...)

	for _, filter := range withoutAllOfGroups(builder.request.AccessFilters) {
		if builder.accessFilterApplies(filter, plan) {
			filters = append(filters, filter)
		}
	}

	return filters
}

func (builder *queryBuilder) accessFilterApplies(filter Filter, plan joinPlan) bool {
	_, isViewRequest := builder.viewsByName[builder.firstSourceName]
	if isViewRequest {
		return true
	}

	joined := make(map[string]bool)
	for _, dataset := range plan.datasets() {
		joined[dataset.Name] = true
	}

	for _, key := range filterFieldKeys([]Filter{filter}) {
		field := builder.field(key)

		if !field.isMeasure() && !joined[field.dataset.Name] {
			return false
		}
	}

	return true
}

// checkAccessFiltersJoined makes sure every access filter limits the SQL
// somewhere: the query, or at least one part of a combined query, reads its
// dataset. A limit that applies nowhere would let rows through unlimited.
func (builder *queryBuilder) checkAccessFiltersJoined(measureParts queryMeasures) error {
	plans, err := builder.sqlPlans(measureParts)
	if err != nil {
		return err
	}

	for _, filter := range withoutAllOfGroups(builder.request.AccessFilters) {
		applies := false

		for _, plan := range plans {
			if builder.accessFilterApplies(filter, plan) {
				applies = true
				break
			}
		}

		if !applies {
			keys := filterFieldKeys([]Filter{filter})
			return newRequestError(ErrorAccessFilterNotJoined, strings.Join(keys, ", "))
		}
	}

	return nil
}

// sqlPlans are the joins the SQL is written with: the request's, or for a
// combined query, each part's own.
func (builder *queryBuilder) sqlPlans(measureParts queryMeasures) ([]joinPlan, error) {
	if !builder.needsCombinedQuery(measureParts) {
		return []joinPlan{builder.plan}, nil
	}

	var plans []joinPlan

	for _, part := range measureParts.parts {
		plan, err := builder.partPlan(part)
		if err != nil {
			return nil, err
		}

		plans = append(plans, plan)
	}

	return plans, nil
}

func withoutAllOfGroups(filters []Filter) []Filter {
	var flat []Filter

	for _, filter := range filters {
		isAllOfGroup := len(filter.AllOf) > 0 && len(filter.AnyOf) == 0
		if isAllOfGroup {
			flat = append(flat, withoutAllOfGroups(filter.AllOf)...)
			continue
		}

		flat = append(flat, filter)
	}

	return flat
}

func filterFieldKeys(filters []Filter) []string {
	var keys []string

	for _, filter := range filters {
		if filter.Field != "" {
			keys = append(keys, filter.Field)
		}

		keys = append(keys, filterFieldKeys(filter.AllOf)...)
		keys = append(keys, filterFieldKeys(filter.AnyOf)...)
	}

	return keys
}
