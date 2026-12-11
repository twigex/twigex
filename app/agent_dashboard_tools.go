// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/twigex/twigex/model"
)

// New charts get the size the dashboard screen gives a chart added by hand,
// in rows of a 12 column grid below the charts already there.
const (
	agentDashboardColumns     = 12
	agentDashboardChartWidth  = 3
	agentDashboardChartHeight = 2
)

func (a *App) listChartsTool() agentFuncTool {
	type input struct {
		WorkspaceID string `json:"workspace_id"`
	}

	return newAgentTool(
		"list_charts",
		"Lists the charts in a Collimato workspace the user can see, with their ids, names and types, and the dashboards each is on.",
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

			charts, appErr := a.GetCharts(user, workspaceID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			onDashboards := a.agentChartDashboards(user, workspaceID)
			result := []map[string]any{}

			for _, chart := range charts {
				item := map[string]any{
					"id":         chart.ID,
					"name":       chart.Name,
					"chart_type": chart.ChartType,
					"dashboards": onDashboards[chart.ID],
				}

				result = append(result, item)
			}

			return toolOutput(result)
		},
	)
}

func (a *App) agentChartDashboards(user model.User, workspaceID string) map[string][]string {
	onDashboards := map[string][]string{}

	dashboards, appErr := a.GetDashboards(user, workspaceID)
	if appErr != nil {
		return onDashboards
	}

	for _, dashboard := range dashboards {
		for _, chart := range dashboard.Charts {
			onDashboards[chart.ID] = append(onDashboards[chart.ID], dashboard.Title)
		}
	}

	return onDashboards
}

func (a *App) editDashboardTool() agentFuncTool {
	type input struct {
		WorkspaceID string   `json:"workspace_id"`
		DashboardID string   `json:"dashboard_id"`
		Title       string   `json:"title"`
		Description string   `json:"description"`
		ChartIDs    []string `json:"chart_ids"`
	}

	return newAgentTool(
		"edit_dashboard",
		"Changes a dashboard in a Collimato workspace: adds charts to it, below the ones already there, or changes its title or description. It never removes a chart. Give only what changes.",
		objectSchema(map[string]any{
			"workspace_id": textField("The workspace id from list_collimato_workspaces."),
			"dashboard_id": textField("The dashboard id from list_dashboards."),
			"title":        textField("Optional. A new title."),
			"description":  textField("Optional. A new description."),
			"chart_ids":    textListField("Optional. The ids of charts to add, from list_charts or create_chart."),
		}, "workspace_id", "dashboard_id"),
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

			dashboardID, err := requireToolText(values.DashboardID, "dashboard_id")
			if err != nil {
				return "", err
			}

			title := strings.TrimSpace(values.Title)
			description := strings.TrimSpace(values.Description)
			chartIDs := uniqueValues(values.ChartIDs)

			if title == "" && description == "" && len(chartIDs) == 0 {
				return "", errors.New("give at least one field to change")
			}

			patch := model.DashboardPatch{}

			if title != "" {
				patch.Title = &title
			}

			if description != "" {
				patch.Description = &description
			}

			added, err := a.addAgentDashboardCharts(user, workspaceID, dashboardID, chartIDs)
			if err != nil {
				return "", err
			}

			if patch.Title != nil || patch.Description != nil {
				_, appErr := a.UpdateDashboard(user, workspaceID, dashboardID, patch)
				if appErr != nil {
					return "", fmt.Errorf("%w. Charts already added: %d", agentToolError(appErr), added)
				}
			}

			return toolOutput(map[string]any{"result": "updated", "charts_added": added})
		},
	)
}

// The dashboard's charts are saved all at once, so those already on it are
// saved again where they are.
func (a *App) addAgentDashboardCharts(user model.User, workspaceID, dashboardID string, chartIDs []string) (int, error) {
	if len(chartIDs) == 0 {
		return 0, nil
	}

	err := a.requireAgentCharts(user, workspaceID, chartIDs)
	if err != nil {
		return 0, err
	}

	dashboard, appErr := a.GetDashboardByID(user, workspaceID, dashboardID)
	if appErr != nil {
		return 0, agentToolError(appErr)
	}

	layout, added := agentDashboardLayout(dashboard.Charts, chartIDs)

	appErr = a.UpdateDashboardCharts(user, workspaceID, dashboardID, layout)
	if appErr != nil {
		return 0, agentToolError(appErr)
	}

	return added, nil
}

func (a *App) requireAgentCharts(user model.User, workspaceID string, chartIDs []string) error {
	if len(chartIDs) == 0 {
		return nil
	}

	charts, appErr := a.GetCharts(user, workspaceID)
	if appErr != nil {
		return agentToolError(appErr)
	}

	for _, chartID := range chartIDs {
		isKnown := slices.ContainsFunc(charts, func(chart model.Chart) bool {
			return chart.ID == chartID
		})

		if !isKnown {
			return fmt.Errorf("there is no chart with the id %s in this workspace; find it with list_charts", chartID)
		}
	}

	return nil
}

func agentDashboardLayout(current []model.Chart, newChartIDs []string) ([]model.DashboardChartPatch, int) {
	layout := []model.DashboardChartPatch{}
	bottom := 0

	for _, chart := range current {
		position := agentChartPosition(chart.Position)
		bottom = max(bottom, position.Y+position.H)

		layout = append(layout, model.DashboardChartPatch{ID: chart.ID, Position: position})
	}

	added := 0

	for _, chartID := range newChartIDs {
		isOnDashboard := slices.ContainsFunc(layout, func(item model.DashboardChartPatch) bool {
			return item.ID == chartID
		})

		if isOnDashboard {
			continue
		}

		chartsPerRow := agentDashboardColumns / agentDashboardChartWidth
		row := added / chartsPerRow
		column := added % chartsPerRow

		position := model.DashboardChartPosition{
			X: column * agentDashboardChartWidth,
			Y: bottom + row*agentDashboardChartHeight,
			W: agentDashboardChartWidth,
			H: agentDashboardChartHeight,
		}

		layout = append(layout, model.DashboardChartPatch{ID: chartID, Position: position})
		added++
	}

	return layout, added
}

// A saved position's numbers come back from JSON as float64.
func agentChartPosition(saved map[string]any) model.DashboardChartPosition {
	position := model.DashboardChartPosition{
		X: agentPositionNumber(saved, "x"),
		Y: agentPositionNumber(saved, "y"),
		W: agentPositionNumber(saved, "w"),
		H: agentPositionNumber(saved, "h"),
	}

	return position
}

func agentPositionNumber(saved map[string]any, key string) int {
	value, isNumber := saved[key].(float64)
	if !isNumber {
		return 0
	}

	return int(value)
}
