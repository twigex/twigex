// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package queryengine

// QueryReads is what a request reads, so that the application can check it
// against what the asker may see.
type QueryReads struct {
	// View is the view the request asks for, or empty for a request on
	// datasets.
	View string

	// Datasets are the datasets whose rows the request reads, also those it
	// only joins through. For a view, they are all the datasets the view is
	// built on, whichever of its fields are asked for, so that a limit on any
	// of them always limits the view.
	Datasets []string

	// FieldSources gives, for each field the request names, the dataset
	// fields its values come from: the field itself, the dataset field a view
	// shows, and the measures a formula uses.
	FieldSources map[string][]string
}

// ReadsOf finds what a request reads, without writing its SQL.
func ReadsOf(models Models, request Request) (QueryReads, error) {
	builder := newQueryBuilder(models, request)

	read, err := builder.readRequest()
	if err != nil {
		return QueryReads{}, err
	}

	reads := QueryReads{FieldSources: make(map[string][]string)}

	view, isView := builder.viewsByName[builder.firstSourceName]
	if isView {
		reads.View = view.Name
		reads.Datasets = viewDatasetNames(view)
	} else {
		reads.Datasets, err = builder.joinedDatasets(read.measureParts)
		if err != nil {
			return QueryReads{}, err
		}
	}

	for key, field := range builder.fieldsByKey {
		sources, err := builder.fieldSources(field, make(map[string]bool))
		if err != nil {
			return QueryReads{}, err
		}

		reads.FieldSources[key] = sources
	}

	return reads, nil
}

// joinedDatasets lists every dataset the SQL joins: those of the request's
// joins, or for a combined query, those each part finds for itself.
func (builder *queryBuilder) joinedDatasets(measureParts queryMeasures) ([]string, error) {
	plans, err := builder.sqlPlans(measureParts)
	if err != nil {
		return nil, err
	}

	var names []string
	listed := make(map[string]bool)

	for _, plan := range plans {
		for _, dataset := range plan.datasets() {
			if listed[dataset.Name] {
				continue
			}

			listed[dataset.Name] = true
			names = append(names, dataset.Name)
		}
	}

	return names, nil
}

// fieldSources lists the dataset fields a field's values come from: its own,
// and for a formula, those of every measure it uses, however deep.
func (builder *queryBuilder) fieldSources(field requestedField, seen map[string]bool) ([]string, error) {
	ownKey := field.dataset.Name + "." + field.nameInDataset()
	if seen[ownKey] {
		return nil, nil
	}

	seen[ownKey] = true
	sources := []string{ownKey}

	isFormula := field.isMeasure() && field.measure.Type == MeasureFormula
	if !isFormula {
		return sources, nil
	}

	references, err := builder.formulaReferences(field)
	if err != nil {
		return nil, err
	}

	for _, reference := range references {
		referenceSources, err := builder.fieldSources(reference, seen)
		if err != nil {
			return nil, err
		}

		sources = append(sources, referenceSources...)
	}

	return sources, nil
}

func (field requestedField) nameInDataset() string {
	if field.isMeasure() {
		return field.measure.Name
	}

	return field.dimension.Name
}

// viewDatasetNames lists every dataset a view is built on, each once.
func viewDatasetNames(view View) []string {
	var names []string
	listed := make(map[string]bool)

	for _, part := range view.Parts {
		for _, name := range part.Path {
			if listed[name] {
				continue
			}

			listed[name] = true
			names = append(names, name)
		}
	}

	return names
}
