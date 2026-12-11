// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/twigex/twigex/model"
)

// Each setting is optional, so editing a chart changes only what is given.
type agentChartDisplay struct {
	XAxis         *string  `json:"x_axis"`
	Stacked       *bool    `json:"stacked"`
	Horizontal    *bool    `json:"horizontal"`
	ShowValues    *bool    `json:"show_values"`
	Sort          *string  `json:"sort"`
	Legend        *string  `json:"legend"`
	XAxisTitle    *string  `json:"x_axis_title"`
	YAxisTitle    *string  `json:"y_axis_title"`
	LabelAngle    *int     `json:"label_angle"`
	Zoom          *bool    `json:"zoom"`
	MissingValues *string  `json:"missing_values"`
	Labels        *string  `json:"labels"`
	Donut         *bool    `json:"donut"`
	HideUnder     *float64 `json:"hide_under_percent"`
}

// The chart editor's own values, which the dashboard reads.
const (
	agentXAxisAuto   = ""
	agentXAxisNone   = "none"
	agentDonutRadius = 35
)

var (
	agentAxisChartTypes = []string{"line", "bar", "time_bar"}

	agentLegendPositions = map[string]string{
		"top":    "Top",
		"bottom": "Bottom",
		"left":   "Left",
		"right":  "Right",
	}

	agentSortOrders = map[string]string{
		"none": "",
		"asc":  "asc",
		"desc": "desc",
	}

	agentMissingValues = []string{"connect", "gap", "zero"}

	agentLabelAngles = []int{0, 45, 90}

	agentPieLabels = map[string]string{
		"category":                  "category",
		"value":                     "value",
		"percentage":                "percentage",
		"category_value":            "category, value",
		"category_percentage":       "category, percentage",
		"category_value_percentage": "category, value, percentage",
	}
)

func agentChartDisplayField() map[string]any {
	pieLabels := slices.Sorted(maps.Keys(agentPieLabels))
	pieLabels = append(pieLabels, "none")

	properties := map[string]any{
		"x_axis":             textField("line, bar, time_bar: the field from fields to put on the X axis; the other fields become separate series. auto puts all of them there, none puts none."),
		"stacked":            agentFlagField("line, bar, time_bar: stack the series."),
		"horizontal":         agentFlagField("bar: draw the bars sideways."),
		"show_values":        agentFlagField("bar: write each bar's value on it."),
		"sort":               agentChoiceField([]string{"none", "asc", "desc"}, "line, bar, time_bar: sort by value."),
		"legend":             agentChoiceField([]string{"top", "bottom", "left", "right", "none"}, "line, bar, time_bar, pie: where the legend goes, or none."),
		"x_axis_title":       textField("line, bar, time_bar: the X axis title."),
		"y_axis_title":       textField("line, bar, time_bar: the Y axis title."),
		"label_angle":        map[string]any{"type": "integer", "enum": agentLabelAngles, "description": "line, bar, time_bar: how far to turn the X axis labels, for long ones."},
		"zoom":               agentFlagField("line, bar, time_bar: add a slider to zoom along the X axis."),
		"missing_values":     agentChoiceField(agentMissingValues, "line: what to draw where a value is missing."),
		"labels":             agentChoiceField(pieLabels, "pie: what each slice's label says; none hides them."),
		"donut":              agentFlagField("pie: a ring instead of a full pie."),
		"hide_under_percent": map[string]any{"type": "number", "description": "pie: hide the labels of slices smaller than this percentage."},
	}

	field := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
		"description":          "Optional. How the chart looks, as in the chart editor. Give only what should differ from the editor's defaults.",
	}

	return field
}

func agentFlagField(description string) map[string]any {
	return map[string]any{"type": "boolean", "description": description}
}

func agentChoiceField(choices []string, description string) map[string]any {
	return map[string]any{"type": "string", "enum": choices, "description": description}
}

// Settings the chart type has no use for are refused, so a mistake is told
// rather than ignored.
func agentChartConfiguration(chartType string, current map[string]any, display agentChartDisplay, fields []string) (map[string]any, error) {
	configuration := maps.Clone(current)
	if configuration == nil {
		configuration = map[string]any{}
	}

	isAxisChart := slices.Contains(agentAxisChartTypes, chartType)
	isBar := chartType == "bar"
	isLine := chartType == "line"
	isPie := chartType == "pie"

	checks := []struct {
		given   bool
		allowed bool
		name    string
	}{
		{display.XAxis != nil, isAxisChart, "x_axis"},
		{display.Stacked != nil, isAxisChart, "stacked"},
		{display.Horizontal != nil, isBar, "horizontal"},
		{display.ShowValues != nil, isBar, "show_values"},
		{display.Sort != nil, isAxisChart, "sort"},
		{display.Legend != nil, isAxisChart || isPie, "legend"},
		{display.XAxisTitle != nil, isAxisChart, "x_axis_title"},
		{display.YAxisTitle != nil, isAxisChart, "y_axis_title"},
		{display.LabelAngle != nil, isAxisChart, "label_angle"},
		{display.Zoom != nil, isAxisChart, "zoom"},
		{display.MissingValues != nil, isLine, "missing_values"},
		{display.Labels != nil, isPie, "labels"},
		{display.Donut != nil, isPie, "donut"},
		{display.HideUnder != nil, isPie, "hide_under_percent"},
	}

	for _, check := range checks {
		if check.given && !check.allowed {
			return nil, fmt.Errorf("a %s chart has no %s setting", chartType, check.name)
		}
	}

	if display.XAxis != nil {
		xAxis, err := agentXAxisField(*display.XAxis, fields)
		if err != nil {
			return nil, err
		}

		configuration["xAxisField"] = xAxis
	}

	if display.Stacked != nil {
		configuration["stack"] = *display.Stacked
	}

	if display.Horizontal != nil {
		configuration["orientation"] = "vertical"

		if *display.Horizontal {
			configuration["orientation"] = "horizontal"
		}
	}

	if display.ShowValues != nil {
		configuration["showValues"] = *display.ShowValues
	}

	if display.Sort != nil {
		order, known := agentSortOrders[*display.Sort]
		if !known {
			return nil, errors.New("sort must be none, asc or desc")
		}

		configuration["sortBars"] = order
	}

	if display.Legend != nil {
		err := agentApplyLegend(configuration, *display.Legend)
		if err != nil {
			return nil, err
		}
	}

	if display.XAxisTitle != nil {
		configuration["xAxisLabel"] = strings.TrimSpace(*display.XAxisTitle)
	}

	if display.YAxisTitle != nil {
		configuration["yAxisLabel"] = strings.TrimSpace(*display.YAxisTitle)
	}

	if display.LabelAngle != nil {
		if !slices.Contains(agentLabelAngles, *display.LabelAngle) {
			return nil, errors.New("label_angle must be 0, 45 or 90")
		}

		configuration["angle"] = *display.LabelAngle
	}

	if display.Zoom != nil {
		configuration["dataZoom"] = *display.Zoom
	}

	if display.MissingValues != nil {
		if !slices.Contains(agentMissingValues, *display.MissingValues) {
			return nil, errors.New("missing_values must be connect, gap or zero")
		}

		configuration["missingValues"] = *display.MissingValues
	}

	if display.Labels != nil {
		err := agentApplyPieLabels(configuration, *display.Labels)
		if err != nil {
			return nil, err
		}
	}

	if display.Donut != nil {
		configuration["innerRadius"] = 0

		if *display.Donut {
			configuration["innerRadius"] = agentDonutRadius
		}
	}

	if display.HideUnder != nil {
		if *display.HideUnder < 0 || *display.HideUnder > 100 {
			return nil, errors.New("hide_under_percent must be between 0 and 100")
		}

		configuration["threshold"] = *display.HideUnder
	}

	return configuration, nil
}

func agentXAxisField(value string, fields []string) (string, error) {
	field := strings.TrimSpace(value)

	if field == "auto" {
		return agentXAxisAuto, nil
	}

	if field == agentXAxisNone {
		return agentXAxisNone, nil
	}

	if !slices.Contains(fields, field) {
		return "", fmt.Errorf("x_axis must be one of the chart's fields (%s), auto or none", strings.Join(fields, ", "))
	}

	return field, nil
}

func agentApplyLegend(configuration map[string]any, legend string) error {
	if legend == "none" {
		configuration["legend"] = false
		return nil
	}

	position, known := agentLegendPositions[legend]
	if !known {
		return errors.New("legend must be top, bottom, left, right or none")
	}

	configuration["legend"] = true
	configuration["legendPosition"] = position

	return nil
}

func agentApplyPieLabels(configuration map[string]any, labels string) error {
	if labels == "none" {
		configuration["showLabels"] = false
		return nil
	}

	labelType, known := agentPieLabels[labels]
	if !known {
		return errors.New("labels must be none or one of: " + strings.Join(slices.Sorted(maps.Keys(agentPieLabels)), ", "))
	}

	configuration["showLabels"] = true
	configuration["labelType"] = labelType

	return nil
}

func (a *App) editChartTool() agentFuncTool {
	type input struct {
		agentQueryInput
		ChartID   string            `json:"chart_id"`
		Name      string            `json:"name"`
		ChartType string            `json:"chart_type"`
		Dataset   string            `json:"dataset"`
		Display   agentChartDisplay `json:"display"`
	}

	schema := agentQuerySchemaFields()
	schema["chart_id"] = textField("The chart id from list_charts or create_chart; read it with get_chart first.")
	schema["name"] = textField("Optional. A new name.")
	schema["chart_type"] = map[string]any{"type": "string", "enum": agentChartTypes, "description": "Optional. A new chart type; the query must suit it, as in create_chart."}
	schema["dataset"] = textField("Optional. A new main dataset, when the new query reads another one.")
	schema["measures"] = textListField("Optional. With fields, replaces the whole query: give every measure, field, filter and time setting the chart should keep.")
	schema["display"] = agentChartDisplayField()

	return newAgentTool(
		"edit_chart",
		"Changes a chart in a Collimato workspace: its name, type, display (such as which field goes on the X axis) or query. Give only what changes; a new query replaces the old one whole, so repeat what should stay. The new query is tried before anything is saved.",
		objectSchema(schema, "workspace_id", "chart_id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			values := input{}

			err := readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			workspaceID, err := requireToolText(values.WorkspaceID, "workspace_id")
			if err != nil {
				return "", err
			}

			chartID, err := requireToolText(values.ChartID, "chart_id")
			if err != nil {
				return "", err
			}

			chart, appErr := a.GetChartByID(user, workspaceID, chartID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			query, err := savedChartQuery(*chart)
			if err != nil {
				return "", err
			}

			patch := model.ChartPatch{}
			chartType := chart.ChartType

			name := strings.TrimSpace(values.Name)
			if name != "" {
				patch.Name = &name
			}

			newType := strings.TrimSpace(values.ChartType)
			if newType != "" {
				chartType = newType
				patch.ChartType = &chartType
			}

			dataset := strings.TrimSpace(values.Dataset)
			if dataset != "" {
				appErr = a.requireAgentDataset(ctx, user, workspaceID, dataset)
				if appErr != nil {
					return "", agentToolError(appErr)
				}

				patch.Model = &dataset
			}

			queryGiven := len(values.Measures) > 0 || len(values.Fields) > 0
			queryPartsGiven := len(values.Filters) > 0 || values.TimeField != "" || values.DateRange != "" || values.OrderBy != ""

			if queryPartsGiven && !queryGiven {
				return "", errors.New("a new query replaces the old one whole: give its measures and fields too")
			}

			if queryGiven {
				query, err = agentDataQuery(values.agentQueryInput, 1)
				if err != nil {
					return "", err
				}
			}

			if queryGiven || patch.ChartType != nil {
				err = agentChartQueryProblem(chartType, query)
				if err != nil {
					return "", err
				}

				query.Limit = 1

				_, err = a.runAgentQuery(ctx, user, workspaceID, query)
				if err != nil {
					return "", err
				}

				query.Limit = model.CollimatoMaxQueryLimit
				patch.Query = &query
			}

			displayGiven := values.Display != agentChartDisplay{}
			if displayGiven {
				configuration, err := agentChartConfiguration(chartType, chart.Configuration, values.Display, query.Dimensions)
				if err != nil {
					return "", err
				}

				patch.Configuration = &configuration
			}

			nothingToChange := patch == model.ChartPatch{}
			if nothingToChange {
				return "", errors.New("give at least one field to change")
			}

			updated, appErr := a.UpdateChart(user, workspaceID, chartID, patch)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(map[string]string{"result": "updated", "chart_id": updated.ID, "name": updated.Name})
		},
	)
}

// A saved query comes back from the database as plain JSON.
func savedChartQuery(chart model.Chart) (model.DataQuery, error) {
	query := model.DataQuery{}

	encoded, err := json.Marshal(chart.Data["query"])
	if err != nil {
		return query, errAgentToolFailed
	}

	err = json.Unmarshal(encoded, &query)
	if err != nil {
		return query, errAgentToolFailed
	}

	return query, nil
}

func (a *App) getChartTool() agentFuncTool {
	type input struct {
		WorkspaceID string `json:"workspace_id"`
		ChartID     string `json:"chart_id"`
	}

	return newAgentTool(
		"get_chart",
		"Shows one chart: its name, type, dataset, the query it draws (measures, fields, filters, time) and its display settings, in the names create_chart and edit_chart take. Read it before changing a chart's query, since a new query replaces the old one whole.",
		objectSchema(map[string]any{
			"workspace_id": textField("The workspace id from list_collimato_workspaces."),
			"chart_id":     textField("The chart id from list_charts."),
		}, "workspace_id", "chart_id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			values := input{}

			err := readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			workspaceID, err := requireToolText(values.WorkspaceID, "workspace_id")
			if err != nil {
				return "", err
			}

			chartID, err := requireToolText(values.ChartID, "chart_id")
			if err != nil {
				return "", err
			}

			chart, appErr := a.GetChartByID(user, workspaceID, chartID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			query, err := savedChartQuery(*chart)
			if err != nil {
				return "", err
			}

			result := agentQueryDescription(query)
			result["chart_id"] = chart.ID
			result["name"] = chart.Name
			result["chart_type"] = chart.ChartType
			result["dataset"] = chart.Data["model"]
			result["display"] = agentChartDisplayOf(chart.Configuration)

			return toolOutput(result)
		},
	)
}

// Uses create_chart's input names, so the model can repeat what should stay.
func agentQueryDescription(query model.DataQuery) map[string]any {
	filters := []agentQueryFilter{}

	for _, filter := range query.Filters {
		described := agentQueryFilter{Field: filter.Member, Operator: filter.Operator, Values: filter.Values}
		filters = append(filters, described)
	}

	description := map[string]any{
		"measures": query.Measures,
		"fields":   query.Dimensions,
		"filters":  filters,
	}

	if len(query.TimeDimensions) > 0 {
		timeDimension := query.TimeDimensions[0]

		description["time_field"] = timeDimension.Dimension
		description["time_granularity"] = timeDimension.Granularity
		description["date_range"] = agentDateRangeText(timeDimension.DateRange)
	}

	if len(query.Order) > 0 && len(query.Order[0]) == 2 {
		description["order_by"] = query.Order[0][0]
		description["order_direction"] = query.Order[0][1]
	}

	return description
}

func agentDateRangeText(dateRange model.QueryDateRange) string {
	if dateRange.IsArray && len(dateRange.ArrayValue) == 2 {
		return "from " + dateRange.ArrayValue[0] + " to " + dateRange.ArrayValue[1]
	}

	return dateRange.StringValue
}

// Settings left at the editor's defaults are not saved, so they are not
// listed.
func agentChartDisplayOf(configuration map[string]any) map[string]any {
	display := map[string]any{}

	xAxis, isText := configuration["xAxisField"].(string)
	if isText && xAxis != agentXAxisAuto {
		display["x_axis"] = xAxis
	}

	agentCopySetting(configuration, "stack", display, "stacked")
	agentCopySetting(configuration, "showValues", display, "show_values")
	agentCopySetting(configuration, "dataZoom", display, "zoom")
	agentCopySetting(configuration, "missingValues", display, "missing_values")
	agentCopySetting(configuration, "angle", display, "label_angle")
	agentCopySetting(configuration, "threshold", display, "hide_under_percent")

	orientation, isText := configuration["orientation"].(string)
	if isText {
		display["horizontal"] = orientation == "horizontal"
	}

	sortBars, isText := configuration["sortBars"].(string)
	if isText && sortBars != "" {
		display["sort"] = sortBars
	}

	xAxisTitle, isText := configuration["xAxisLabel"].(string)
	if isText && xAxisTitle != "" {
		display["x_axis_title"] = xAxisTitle
	}

	yAxisTitle, isText := configuration["yAxisLabel"].(string)
	if isText && yAxisTitle != "" {
		display["y_axis_title"] = yAxisTitle
	}

	legendShown, isFlag := configuration["legend"].(bool)
	position, isText := configuration["legendPosition"].(string)

	if isFlag && !legendShown {
		display["legend"] = "none"
	} else if isText {
		display["legend"] = strings.ToLower(position)
	}

	labelsShown, isFlag := configuration["showLabels"].(bool)
	labelType, isText := configuration["labelType"].(string)

	if isFlag && !labelsShown {
		display["labels"] = "none"
	} else if isText {
		display["labels"] = agentPieLabelName(labelType)
	}

	innerRadius, isNumber := configuration["innerRadius"].(float64)
	if isNumber {
		display["donut"] = innerRadius > 0
	}

	return display
}

func agentCopySetting(configuration map[string]any, key string, display map[string]any, name string) {
	value, saved := configuration[key]
	if saved {
		display[name] = value
	}
}

func agentPieLabelName(labelType string) string {
	for name, value := range agentPieLabels {
		if value == labelType {
			return name
		}
	}

	return labelType
}
