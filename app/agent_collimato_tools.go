// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/twigex/twigex/collimato"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/tlog"
)

type agentDataset struct {
	Name       string   `json:"name"`
	Title      string   `json:"title,omitempty"`
	View       bool     `json:"view,omitempty"`
	Folder     string   `json:"folder,omitempty"`
	Connection string   `json:"connection,omitempty"`
	Fields     []string `json:"fields"`
	TimeFields []string `json:"time_fields"`
	Measures   []string `json:"measures"`
}

// agentDatasetName is a dataset listed without its fields, for a workspace
// whose fields would not fit at once.
type agentDatasetName struct {
	Name       string `json:"name"`
	Title      string `json:"title,omitempty"`
	View       bool   `json:"view,omitempty"`
	Folder     string `json:"folder,omitempty"`
	Connection string `json:"connection,omitempty"`
	Fields     int    `json:"fields"`
	TimeFields int    `json:"time_fields"`
	Measures   int    `json:"measures"`
}

const agentDatasetNamesAbout = "%d datasets, too many fields to list at once, so only their names and how many fields each has are listed. " +
	"Call list_datasets again with dataset set to a name to see that dataset's fields."

func (a *App) agentCollimatoTools() []agentTool {
	return []agentTool{
		{tool: a.listCollimatoWorkspacesTool(), onByDefault: true},
		{tool: a.listDashboardsTool(), onByDefault: true},
		{tool: a.listChartsTool(), onByDefault: true},
		{tool: a.listDatasetsTool(), onByDefault: true},
		{tool: a.queryDatasetTool(), onByDefault: true},
		{tool: a.createDashboardTool(), onByDefault: false, changesData: true},
		{tool: a.editDashboardTool(), onByDefault: false, changesData: true},
		{tool: a.createChartTool(), onByDefault: false, changesData: true},
		{tool: a.getChartTool(), onByDefault: true},
		{tool: a.editChartTool(), onByDefault: false, changesData: true},
		{tool: a.listDatabaseTablesTool(), onByDefault: true},
		{tool: a.createDatasetsFromTablesTool(), onByDefault: false, changesData: true},
		{tool: a.editDatasetTool(), onByDefault: false, changesData: true},
		{tool: a.createViewTool(), onByDefault: false, changesData: true},
		{tool: a.editViewTool(), onByDefault: false, changesData: true},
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
		Dataset     string `json:"dataset"`
	}

	return newAgentTool(
		"list_datasets",
		"Lists the datasets and views (marked view) in a Collimato workspace with the connection each reads, and the fields, time fields and measures the user is allowed to see. When they are too many to list at once, it lists their names; then ask for one dataset by name.",
		objectSchema(map[string]any{
			"workspace_id": textField("The workspace id from list_collimato_workspaces."),
			"dataset":      textField("Optional. Part of a dataset's name, title or folder, to list only those datasets with their fields."),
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

			folders, appErr := a.workspaceFolders(ctx, workspaceID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			paths := folderPaths(folders)
			connections := a.agentDatasetConnections(user, workspaceID)

			search := strings.ToLower(strings.TrimSpace(values.Dataset))
			datasets := []agentDataset{}

			for _, datasetFields := range fieldList.Datasets {
				nameMatches := strings.Contains(strings.ToLower(datasetFields.Name), search)
				titleMatches := strings.Contains(strings.ToLower(datasetFields.Title), search)
				folder := paths[datasetFields.FolderID]
				folderMatches := strings.Contains(strings.ToLower(folder), search)

				if search != "" && !nameMatches && !titleMatches && !folderMatches {
					continue
				}

				dataset := agentDataset{
					Name:       datasetFields.Name,
					Title:      datasetFields.Title,
					View:       datasetFields.IsView,
					Folder:     folder,
					Connection: connections[datasetFields.Name],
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

			fullOutput, err := toolOutput(datasets)
			if err != nil {
				return "", err
			}

			// Asking for some datasets by name always lists their fields.
			if search != "" || len(fullOutput) <= agentResultMaxBytes {
				return fullOutput, nil
			}

			names := []agentDatasetName{}

			for _, dataset := range datasets {
				name := agentDatasetName{
					Name:       dataset.Name,
					Title:      dataset.Title,
					View:       dataset.View,
					Folder:     dataset.Folder,
					Connection: dataset.Connection,
					Fields:     len(dataset.Fields),
					TimeFields: len(dataset.TimeFields),
					Measures:   len(dataset.Measures),
				}

				names = append(names, name)
			}

			result := map[string]any{
				"about":    fmt.Sprintf(agentDatasetNamesAbout, len(names)),
				"datasets": names,
			}

			return toolOutput(result)
		},
	)
}

func (a *App) queryDatasetTool() agentFuncTool {
	type input struct {
		agentQueryInput
		Limit    int  `json:"limit"`
		RowsOnly bool `json:"rows_only"`
	}

	schema := agentQuerySchemaFields()
	schema["limit"] = map[string]any{"type": "integer", "description": "Optional. The most rows to return, up to 200. Defaults to 100."}
	schema["rows_only"] = map[string]any{"type": "boolean", "description": "Optional. True to get every row even when there are many, for example when the user asks for a full list."}

	return newAgentTool(
		"query_dataset",
		"Runs a query on Collimato datasets, to answer questions with real numbers. Measures are totals such as counts and sums; fields group them. A small result comes back as rows; a large one as an exact summary: totals, lowest and highest rows, top, bottom and first rows.",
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

			answer, err := a.runAgentQuery(ctx, user, workspaceID, query)
			if err != nil {
				return "", err
			}

			rowCount := len(answer.Rows)
			maybeMore := rowCount >= limit

			// Without the columns' kinds there is nothing to summarize by.
			canSummarize := len(answer.Columns) > 0

			result := map[string]any{
				"rows":       answer.Rows,
				"row_count":  rowCount,
				"maybe_more": maybeMore,
			}

			rowsOutput, err := toolOutput(result)
			if err != nil {
				return "", err
			}

			if !canSummarize || !needsAgentSummary(len(rowsOutput), values.RowsOnly) {
				return rowsOutput, nil
			}

			summary := a.summarizeAgentQuery(ctx, user, workspaceID, query, answer, maybeMore)

			summaryOutput, err := toolOutput(summary)
			if err != nil {
				return "", err
			}

			// A few narrow rows can take less space than their summary, and
			// rows are always exact.
			if len(summaryOutput) >= len(rowsOutput) {
				return rowsOutput, nil
			}

			return summaryOutput, nil
		},
	)
}

func (a *App) createDashboardTool() agentFuncTool {
	type input struct {
		WorkspaceID string   `json:"workspace_id"`
		Title       string   `json:"title"`
		Description string   `json:"description"`
		ChartIDs    []string `json:"chart_ids"`
	}

	return newAgentTool(
		"create_dashboard",
		"Creates a dashboard in a Collimato workspace, with the charts given. Only when the user asks for a dashboard. Make missing charts with create_chart first; add charts later with edit_dashboard.",
		objectSchema(map[string]any{
			"workspace_id": textField("The workspace id from list_collimato_workspaces."),
			"title":        textField("The dashboard title."),
			"description":  textField("Optional. What the dashboard shows."),
			"chart_ids":    textListField("Optional. The ids of charts to put on it, from list_charts or create_chart."),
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

			chartIDs := uniqueValues(values.ChartIDs)

			// Placing charts needs the right to edit dashboards; checked first,
			// so a user without it is not left with an empty dashboard.
			canPlaceCharts := a.CollimatoWorkspaceHasPermission(user, workspaceID, model.CollimatoPermissions.PermissionEditDashboards)
			if len(chartIDs) > 0 && !canPlaceCharts {
				return "", errors.New("you may create dashboards here but not put charts on them; create it without charts or ask the user")
			}

			err = a.requireAgentCharts(user, workspaceID, chartIDs)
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

			_, err = a.addAgentDashboardCharts(user, workspaceID, dashboard.ID, chartIDs)
			if err != nil {
				return "", fmt.Errorf("the dashboard %s was created, but its charts were not added: %w", dashboard.ID, err)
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
		Name      string            `json:"name"`
		ChartType string            `json:"chart_type"`
		Dataset   string            `json:"dataset"`
		Display   agentChartDisplay `json:"display"`
	}

	schema := agentQuerySchemaFields()
	schema["name"] = textField("The chart name.")
	schema["chart_type"] = map[string]any{
		"type":        "string",
		"enum":        agentChartTypes,
		"description": "big_number shows one total; time_bar needs a time_field, and only line and time_bar take one; pie takes exactly one measure.",
	}
	schema["dataset"] = textField("The name of the main dataset from list_datasets.")
	schema["display"] = agentChartDisplayField()

	return newAgentTool(
		"create_chart",
		"Creates a chart in a Collimato workspace from a query on a dataset. Only when the user asks for a chart. To put it on a dashboard, use create_dashboard or edit_dashboard with its id. The query is tried first, so a wrong field fails before anything is saved.",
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

			configuration, err := agentChartConfiguration(chartType, nil, values.Display, query.Dimensions)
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
				Configuration: configuration,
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

func (a *App) agentConnectionNames(workspaceID string) map[string]string {
	names := map[string]string{
		model.TwigexDataConnectionID: twigexDataConnection.DisplayName,
	}

	connections, err := a.Store.Collimato.GetConnections(workspaceID)
	if err != nil {
		tlog.Warnw("Failed to read connection names for an agent", "workspace_id", workspaceID, "error", err)
		return names
	}

	for _, connection := range connections {
		names[connection.ID] = connection.DisplayName + " (" + connection.Database + ")"
	}

	return names
}

// As in approvals, only those who may make or change data models see
// connection names; for anyone else it is empty.
func (a *App) agentDatasetConnections(user model.User, workspaceID string) map[string]string {
	byDataset := map[string]string{}

	canCreate := a.CollimatoWorkspaceHasPermission(user, workspaceID, model.CollimatoPermissions.PermissionCreateDataModels)
	canEdit := a.CollimatoWorkspaceHasPermission(user, workspaceID, model.CollimatoPermissions.PermissionEditDataModels)

	if !canCreate && !canEdit {
		return byDataset
	}

	files, err := a.Store.Collimato.GetWorkspaceFiles(workspaceID, model.CollimatoFileTypeDataset)
	if err != nil {
		tlog.Warnw("Failed to read datasets' connections for an agent", "workspace_id", workspaceID, "error", err)
		return byDataset
	}

	models, _ := collimato.EngineModels(files)
	names := a.agentConnectionNames(workspaceID)

	for _, dataset := range models.Datasets {
		name, known := names[dataset.ConnectionID]
		if !known {
			name = dataset.ConnectionID
		}

		byDataset[dataset.Name] = name
	}

	return byDataset
}
