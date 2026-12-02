// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/twigex/twigex/collimato"
	"github.com/twigex/twigex/model"
)

const (
	agentQueryRowLimit        = 100
	agentQueryRowLimitMax     = 200
	agentQueryCellMaxLength   = 500
	agentQueryOrderDescending = "desc"
	agentQueryOrderAscending  = "asc"
)

var agentFilterOperators = []string{
	"equals", "notEquals", "contains", "notContains", "startsWith", "endsWith",
	"gt", "gte", "lt", "lte", "set", "notSet",
	"inDateRange", "notInDateRange", "beforeDate", "afterDate",
}

var agentTimeGranularities = []string{"hour", "day", "week", "month", "quarter", "year"}

var agentChartTypes = []string{"big_number", "line", "bar", "time_bar", "pie"}

// Line and time bar charts are drawn along time; the chart editor keeps a
// time field only for those, so the others filter on dates instead.
var agentTimeChartTypes = []string{"line", "time_bar"}

type agentQueryFilter struct {
	Field    string   `json:"field"`
	Operator string   `json:"operator"`
	Values   []string `json:"values"`
}

type agentQueryInput struct {
	WorkspaceID     string             `json:"workspace_id"`
	Measures        []string           `json:"measures"`
	Fields          []string           `json:"fields"`
	Filters         []agentQueryFilter `json:"filters"`
	TimeField       string             `json:"time_field"`
	TimeGranularity string             `json:"time_granularity"`
	DateRange       string             `json:"date_range"`
	OrderBy         string             `json:"order_by"`
	OrderDirection  string             `json:"order_direction"`
}

func agentQuerySchemaFields() map[string]any {
	filter := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"field":    textField("A field or measure name from list_datasets."),
			"operator": map[string]any{"type": "string", "enum": agentFilterOperators},
			"values":   textListField("The values to compare with. For inDateRange, a start and an end date as YYYY-MM-DD. Leave out for set and notSet."),
		},
		"required": []string{"field", "operator"},
	}

	return map[string]any{
		"workspace_id":     textField("The workspace id from list_collimato_workspaces."),
		"measures":         textListField("Measure names from list_datasets, such as orders.count."),
		"fields":           textListField("Field names from list_datasets to group by, such as orders.status."),
		"filters":          map[string]any{"type": "array", "items": filter, "description": "Optional. Only rows matching every filter are counted."},
		"time_field":       textField("Optional. A time field from list_datasets to group by over time."),
		"time_granularity": map[string]any{"type": "string", "enum": agentTimeGranularities, "description": "Optional. How to group time_field."},
		"date_range":       textField("Optional. Limits time_field, such as \"last 30 days\", \"this year\" or \"from 2025-01-01 to 2025-03-31\"."),
		"order_by":         textField("Optional. A measure or field to sort by."),
		"order_direction":  map[string]any{"type": "string", "enum": []string{agentQueryOrderDescending, agentQueryOrderAscending}, "description": "Optional. Defaults to desc."},
	}
}

func agentDataQuery(values agentQueryInput, limit int) (model.DataQuery, error) {
	query := model.DataQuery{
		Measures:       trimmedValues(values.Measures),
		Dimensions:     trimmedValues(values.Fields),
		Filters:        []model.QueryFilter{},
		TimeDimensions: []model.QueryTimeDimension{},
		Order:          [][]string{},
		Limit:          limit,
	}

	if len(query.Measures) == 0 && len(query.Dimensions) == 0 {
		return query, errors.New("give at least one measure or field")
	}

	for _, filter := range values.Filters {
		field := strings.TrimSpace(filter.Field)
		if field == "" {
			return query, errors.New("every filter needs a field")
		}

		if !slices.Contains(agentFilterOperators, filter.Operator) {
			return query, errors.New("unknown filter operator: " + filter.Operator)
		}

		queryFilter := model.QueryFilter{
			Member:   field,
			Operator: filter.Operator,
			Values:   filter.Values,
		}

		query.Filters = append(query.Filters, queryFilter)
	}

	timeField := strings.TrimSpace(values.TimeField)

	timeOptionsGiven := strings.TrimSpace(values.TimeGranularity) != "" || strings.TrimSpace(values.DateRange) != ""
	if timeField == "" && timeOptionsGiven {
		return query, errors.New("time_granularity and date_range need a time_field")
	}

	if timeField != "" {
		granularity := strings.TrimSpace(values.TimeGranularity)
		if granularity != "" && !slices.Contains(agentTimeGranularities, granularity) {
			return query, errors.New("unknown time_granularity: " + granularity)
		}

		timeDimension := model.QueryTimeDimension{
			Dimension:   timeField,
			DateRange:   agentDateRange(values.DateRange),
			Granularity: granularity,
		}

		query.TimeDimensions = append(query.TimeDimensions, timeDimension)
	}

	orderBy := strings.TrimSpace(values.OrderBy)
	if orderBy != "" {
		direction := agentQueryOrderDescending
		if values.OrderDirection == agentQueryOrderAscending {
			direction = agentQueryOrderAscending
		}

		query.Order = append(query.Order, []string{orderBy, direction})
	}

	return query, nil
}

// agentDateRange reads a range the way the engine takes it: a name such as
// "this year", or a start and an end date, which the agent writes as
// "from 2025-01-01 to 2025-03-31".
func agentDateRange(text string) model.QueryDateRange {
	trimmed := strings.TrimSpace(text)

	startsWithFrom := strings.HasPrefix(strings.ToLower(trimmed), "from ")
	if !startsWithFrom {
		return model.QueryDateRange{StringValue: trimmed}
	}

	afterFrom := trimmed[len("from "):]

	start, end, hasEnd := strings.Cut(afterFrom, " to ")
	if !hasEnd {
		return model.QueryDateRange{StringValue: trimmed}
	}

	dates := []string{strings.TrimSpace(start), strings.TrimSpace(end)}

	return model.QueryDateRange{ArrayValue: dates, IsArray: true}
}

func trimmedValues(values []string) []string {
	trimmed := []string{}

	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			trimmed = append(trimmed, value)
		}
	}

	return trimmed
}

func agentChartQueryProblem(chartType string, query model.DataQuery) error {
	if !slices.Contains(agentChartTypes, chartType) {
		return errors.New("chart_type must be one of: " + strings.Join(agentChartTypes, ", "))
	}

	usesTime := len(query.TimeDimensions) > 0
	drawnOverTime := slices.Contains(agentTimeChartTypes, chartType)

	if usesTime && !drawnOverTime {
		return errors.New("time_field works only with line and time_bar charts; filter on the date with inDateRange instead")
	}

	if chartType == "time_bar" && !usesTime {
		return errors.New("a time_bar chart needs a time_field")
	}

	if chartType == "pie" && len(query.Measures) != 1 {
		return errors.New("a pie chart needs exactly one measure")
	}

	if chartType == "big_number" && len(query.Measures) == 0 {
		return errors.New("a big_number chart needs a measure")
	}

	return nil
}

// When the engine refuses a query, its reason and the field concerned go back
// to the model, which can then fix a misspelled field; the chart editor shows
// people the same reason.
func (a *App) runAgentQuery(ctx context.Context, user model.User, workspaceID string, query model.DataQuery) (*collimato.Answer, error) {
	answer, appErr := a.queryData(ctx, user, workspaceID, query)
	if appErr != nil {
		return nil, agentQueryError(appErr)
	}

	for _, row := range answer.Rows {
		for name, value := range row {
			text, isText := value.(string)
			if isText {
				row[name] = shortenQueryCell(text)
			}
		}
	}

	return answer, nil
}

// shortenQueryCell keeps a result small enough for the model's context: up to
// 200 rows come back, and a long text field would repeat in every one.
func shortenQueryCell(text string) string {
	runes := []rune(text)
	if len(runes) <= agentQueryCellMaxLength {
		return text
	}

	return string(runes[:agentQueryCellMaxLength]) + "…"
}

func agentQueryError(appErr *model.AppError) error {
	switch appErr.Status {
	case http.StatusBadRequest:
		reason := strings.TrimPrefix(appErr.ID, "collimato.query.")
		reason = strings.ReplaceAll(reason, "_", " ")
		detail := fmt.Sprint(appErr.Values["Detail"])

		if detail == "" || detail == "<nil>" {
			return errors.New("the query was not accepted: " + reason)
		}

		return errors.New("the query was not accepted: " + reason + ": " + shortenForAgent(detail))

	case http.StatusGatewayTimeout:
		return errors.New("the query took too long; ask for less, for example fewer fields or a shorter date range")

	case http.StatusBadGateway:
		return errors.New("the database could not answer the query: " + shortenForAgent(appErr.ID))
	}

	return agentToolError(appErr)
}
