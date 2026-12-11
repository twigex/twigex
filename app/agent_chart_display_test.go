// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"strings"
	"testing"

	"github.com/twigex/twigex/model"
)

var chartEditor = append(chartMaker, model.CollimatoPermissions.PermissionEditCharts.Id)

func (f *fakeChartStore) GetChartByID(id string) (*model.Chart, error) {
	query := map[string]any{"measures": []any{"orders.count"}, "dimensions": []any{"orders.status"}}

	chart := model.Chart{
		ID:            id,
		Name:          "Orders by status",
		ChartType:     "bar",
		WorkspaceID:   "ws",
		Configuration: map[string]any{"stack": true},
		Data:          map[string]any{"query": query, "model": "orders"},
	}

	return &chart, nil
}

func (f *fakeChartStore) UpdateChart(_ string, chart model.Chart) (*model.Chart, error) {
	f.updatedCharts = append(f.updatedCharts, chart)

	return &chart, nil
}

func TestCreateChartSavesItsDisplay(t *testing.T) {
	a, collimatoStore, _ := collimatoToolApp(chartMaker)

	input := `{"workspace_id":"ws","name":"Orders by status","chart_type":"bar","dataset":"orders","measures":["orders.count"],"fields":["orders.status"],` +
		`"display":{"x_axis":"orders.status","horizontal":true,"legend":"none","sort":"desc"}}`

	_, err := a.createChartTool().Run(context.Background(), analyst(), input)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	saved := collimatoStore.savedCharts[0].Configuration

	wanted := map[string]any{"xAxisField": "orders.status", "orientation": "horizontal", "legend": false, "sortBars": "desc"}
	for key, value := range wanted {
		if saved[key] != value {
			t.Errorf("want %s %v, got %v", key, value, saved[key])
		}
	}
}

func TestChartDisplayRefusesWhatTheChartCannotShow(t *testing.T) {
	horizontal := true
	missingField := "orders.city"

	_, err := agentChartConfiguration("pie", nil, agentChartDisplay{Horizontal: &horizontal}, nil)
	if err == nil || !strings.Contains(err.Error(), "a pie chart has no horizontal setting") {
		t.Errorf("want a bar setting refused on a pie, got %v", err)
	}

	_, err = agentChartConfiguration("bar", nil, agentChartDisplay{XAxis: &missingField}, []string{"orders.status"})
	if err == nil || !strings.Contains(err.Error(), "x_axis must be one of the chart's fields (orders.status)") {
		t.Errorf("want an X axis outside the query refused, got %v", err)
	}
}

func TestPieDisplayUsesTheEditorsValues(t *testing.T) {
	labels := "category_percentage"
	donut := true

	configuration, err := agentChartConfiguration("pie", nil, agentChartDisplay{Labels: &labels, Donut: &donut}, nil)
	if err != nil {
		t.Fatalf("agentChartConfiguration: %v", err)
	}

	if configuration["labelType"] != "category, percentage" || configuration["innerRadius"] != agentDonutRadius {
		t.Errorf("want the editor's label type and a donut, got %v", configuration)
	}
}

func TestEditChartKeepsTheSettingsNotGiven(t *testing.T) {
	a, collimatoStore, engine := collimatoToolApp(chartEditor)

	input := `{"workspace_id":"ws","chart_id":"chart-1","display":{"legend":"bottom"}}`

	_, err := a.editChartTool().Run(context.Background(), analyst(), input)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(engine.queries) != 0 {
		t.Errorf("want no query run for a display change, got %+v", engine.queries)
	}

	saved := collimatoStore.updatedCharts[0].Configuration
	if saved["stack"] != true || saved["legendPosition"] != "Bottom" {
		t.Errorf("want the old setting kept and the new one added, got %v", saved)
	}
}

func TestEditChartTriesANewQueryBeforeSaving(t *testing.T) {
	a, collimatoStore, engine := collimatoToolApp(chartEditor)

	input := `{"workspace_id":"ws","chart_id":"chart-1","measures":["orders.count"],"fields":["orders.status","orders.city"]}`

	_, err := a.editChartTool().Run(context.Background(), analyst(), input)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(engine.queries) != 1 || engine.queries[0].Limit != 1 {
		t.Errorf("want the new query tried once, got %+v", engine.queries)
	}

	if len(collimatoStore.updatedCharts) != 1 {
		t.Fatalf("want the chart saved, got %d", len(collimatoStore.updatedCharts))
	}
}

func TestEditChartRefusesHalfAQuery(t *testing.T) {
	a, collimatoStore, _ := collimatoToolApp(chartEditor)

	input := `{"workspace_id":"ws","chart_id":"chart-1","date_range":"this year"}`

	_, err := a.editChartTool().Run(context.Background(), analyst(), input)
	if err == nil || !strings.Contains(err.Error(), "replaces the old one whole") {
		t.Fatalf("want half a query refused, got %v", err)
	}

	if len(collimatoStore.updatedCharts) != 0 {
		t.Errorf("want nothing saved, got %d", len(collimatoStore.updatedCharts))
	}
}

func TestGetChartShowsTheQueryAndDisplayInToolNames(t *testing.T) {
	a, _, _ := collimatoToolApp(chartMaker)

	output, err := a.getChartTool().Run(context.Background(), analyst(), `{"workspace_id":"ws","chart_id":"chart-1"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	wanted := []string{`"measures":["orders.count"]`, `"fields":["orders.status"]`, `"display":{"stacked":true}`, `"dataset":"orders"`}
	for _, part := range wanted {
		if !strings.Contains(output, part) {
			t.Errorf("want %s, got %s", part, output)
		}
	}
}
