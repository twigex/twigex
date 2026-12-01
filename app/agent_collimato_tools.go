// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"net/http"
	"strings"

	"github.com/twigex/twigex/collimato"
	"github.com/twigex/twigex/model"
)

type agentDataset struct {
	Name       string   `json:"name"`
	Title      string   `json:"title,omitempty"`
	Fields     []string `json:"fields"`
	TimeFields []string `json:"time_fields"`
	Measures   []string `json:"measures"`
}

func (a *App) agentCollimatoTools() []agentTool {
	return []agentTool{
		{tool: a.listCollimatoWorkspacesTool(), onByDefault: true},
		{tool: a.listDashboardsTool(), onByDefault: true},
		{tool: a.listDatasetsTool(), onByDefault: true},
		{tool: a.queryDatasetTool(), onByDefault: true},
		{tool: a.createDashboardTool(), onByDefault: false, changesData: true},
		{tool: a.createChartTool(), onByDefault: false, changesData: true},
		{tool: a.listDatabaseTablesTool(), onByDefault: true},
		{tool: a.createDatasetsFromTablesTool(), onByDefault: false, changesData: true},
	}
}

func (a *App) listCollimatoWorkspacesTool() agentFuncTool {
	return newAgentTool(
		"list_collimato_workspaces",
		"Lists the Collimato (business intelligence) workspaces the user can open, with their ids.",
		objectSchema(map[string]any{}),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			workspaces, appErr := a.GetWorkspaces(ctx, user)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			result := []map[string]string{}

			for _, workspace := range workspaces {
				item := map[string]string{
					"id":          workspace.ID,
					"name":        workspace.Name,
					"description": shortenForAgent(workspace.Description),
					"status":      workspace.Status,
				}

				result = append(result, item)
			}

			return toolOutput(result)
		},
	)
}

func (a *App) listDashboardsTool() agentFuncTool {
	type input struct {
		WorkspaceID string `json:"workspace_id"`
	}

	return newAgentTool(
		"list_dashboards",
		"Lists the dashboards in a Collimato workspace the user can see, with how many charts each has.",
		objectSchema(map[string]any{
			"workspace_id": textField("The workspace id from list_collimato_workspaces."),
		}, "workspace_id"),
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

			dashboards, appErr := a.GetDashboards(user, workspaceID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			result := []map[string]any{}

			for _, dashboard := range dashboards {
				item := map[string]any{
					"id":          dashboard.ID,
					"title":       dashboard.Title,
					"description": shortenForAgent(dashboard.Description),
					"charts":      len(dashboard.Charts),
				}

				result = append(result, item)
			}

			return toolOutput(result)
		},
	)
}

func (a *App) listDatasetsTool() agentFuncTool {
	type input struct {
		WorkspaceID string `json:"workspace_id"`
	}

	return newAgentTool(
		"list_datasets",
		"Lists the datasets in a Collimato workspace with the fields, time fields and measures the user is allowed to see.",
		objectSchema(map[string]any{
			"workspace_id": textField("The workspace id from list_collimato_workspaces."),
		}, "workspace_id"),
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

			fieldList, appErr := a.GetWorkspaceFieldList(ctx, user, workspaceID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			datasets := []agentDataset{}

			for _, datasetFields := range fieldList.Datasets {
				dataset := agentDataset{
					Name:       datasetFields.Name,
					Title:      datasetFields.Title,
					Fields:     []string{},
					TimeFields: []string{},
					Measures:   []string{},
				}

				for _, field := range datasetFields.Fields {
					if field.Kind == collimato.FieldKindMeasure {
						dataset.Measures = append(dataset.Measures, field.Key)
						continue
					}

					if field.Type == "time" {
						dataset.TimeFields = append(dataset.TimeFields, field.Key)
						continue
					}

					dataset.Fields = append(dataset.Fields, field.Key)
				}

				datasets = append(datasets, dataset)
			}

			return toolOutput(datasets)
		},
	)
}

func (a *App) queryDatasetTool() agentFuncTool {
	type input struct {
		agentQueryInput
		Limit int `json:"limit"`
	}

	schema := agentQuerySchemaFields()
	schema["limit"] = map[string]any{"type": "integer", "description": "Optional. The most rows to return, up to 200. Defaults to 100."}

	return newAgentTool(
		"query_dataset",
		"Runs a query on Collimato datasets and returns the result rows, to answer questions with real numbers. Measures are totals such as counts and sums; fields group them.",
		objectSchema(schema, "workspace_id"),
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

			limit := values.Limit
			if limit <= 0 {
				limit = agentQueryRowLimit
			}

			if limit > agentQueryRowLimitMax {
				limit = agentQueryRowLimitMax
			}

			query, err := agentDataQuery(values.agentQueryInput, limit)
			if err != nil {
				return "", err
			}

			rows, err := a.runAgentQuery(ctx, user, workspaceID, query)
			if err != nil {
				return "", err
			}

			result := map[string]any{
				"rows":       rows,
				"row_count":  len(rows),
				"maybe_more": len(rows) >= limit,
			}

			return toolOutput(result)
		},
	)
}

func (a *App) createDashboardTool() agentFuncTool {
	type input struct {
		WorkspaceID string `json:"workspace_id"`
		Title       string `json:"title"`
		Description string `json:"description"`
	}

	return newAgentTool(
		"create_dashboard",
		"Creates an empty dashboard in a Collimato workspace.",
		objectSchema(map[string]any{
			"workspace_id": textField("The workspace id from list_collimato_workspaces."),
			"title":        textField("The dashboard title."),
			"description":  textField("Optional. What the dashboard shows."),
		}, "workspace_id", "title"),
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

			title, err := requireToolText(values.Title, "title")
			if err != nil {
				return "", err
			}

			newDashboard := model.Dashboard{
				Title:       title,
				Description: strings.TrimSpace(values.Description),
			}

			dashboard, appErr := a.CreateDashboard(user, workspaceID, newDashboard)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			created := map[string]string{
				"result":       "created",
				"workspace_id": workspaceID,
				"dashboard_id": dashboard.ID,
				"title":        dashboard.Title,
			}

			return toolOutput(created)
		},
	)
}

func (a *App) createChartTool() agentFuncTool {
	type input struct {
		agentQueryInput
		Name      string `json:"name"`
		ChartType string `json:"chart_type"`
		Dataset   string `json:"dataset"`
	}

	schema := agentQuerySchemaFields()
	schema["name"] = textField("The chart name.")
	schema["chart_type"] = map[string]any{
		"type":        "string",
		"enum":        agentChartTypes,
		"description": "big_number shows one total; time_bar needs a time_field, and only line and time_bar take one; pie takes exactly one measure.",
	}
	schema["dataset"] = textField("The name of the main dataset from list_datasets.")

	return newAgentTool(
		"create_chart",
		"Creates a chart in a Collimato workspace from a query on a dataset. It does not add the chart to any dashboard. The query is tried first, so a wrong field fails before anything is saved.",
		objectSchema(schema, "workspace_id", "name", "chart_type", "dataset"),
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

			name, err := requireToolText(values.Name, "name")
			if err != nil {
				return "", err
			}

			dataset, err := requireToolText(values.Dataset, "dataset")
			if err != nil {
				return "", err
			}

			chartType := strings.TrimSpace(values.ChartType)

			appErr := a.requireAgentDataset(ctx, user, workspaceID, dataset)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			query, err := agentDataQuery(values.agentQueryInput, 1)
			if err != nil {
				return "", err
			}

			err = agentChartQueryProblem(chartType, query)
			if err != nil {
				return "", err
			}

			_, err = a.runAgentQuery(ctx, user, workspaceID, query)
			if err != nil {
				return "", err
			}

			query.Limit = model.CollimatoMaxQueryLimit

			newChart := model.NewChart{
				Name:          name,
				Query:         query,
				ChartType:     chartType,
				Configuration: map[string]interface{}{},
				Model:         dataset,
			}

			chart, appErr := a.CreateChart(user, workspaceID, newChart)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			created := map[string]string{
				"result":       "created",
				"workspace_id": workspaceID,
				"chart_id":     chart.ID,
				"name":         chart.Name,
			}

			return toolOutput(created)
		},
	)
}

// requireAgentDataset refuses a dataset the user cannot see, since the chart
// editor finds a saved chart's fields through its dataset.
func (a *App) requireAgentDataset(ctx context.Context, user model.User, workspaceID string, dataset string) *model.AppError {
	fieldList, appErr := a.GetWorkspaceFieldList(ctx, user, workspaceID)
	if appErr != nil {
		return appErr
	}

	for _, datasetFields := range fieldList.Datasets {
		if datasetFields.Name == dataset {
			return nil
		}
	}

	return model.NewAppError("collimato.not_found", http.StatusNotFound)
}
