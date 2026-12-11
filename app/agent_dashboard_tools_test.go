// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"testing"

	"github.com/twigex/twigex/model"
)

func TestNewDashboardChartsGoBelowTheOnesThere(t *testing.T) {
	current := []model.Chart{
		{ID: "a", Position: map[string]any{"x": 0.0, "y": 0.0, "w": 6.0, "h": 3.0}},
	}

	layout, added := agentDashboardLayout(current, []string{"b", "c", "d", "e", "f"})

	if added != 5 || len(layout) != 6 {
		t.Fatalf("want 5 charts added to 1, got %d added, %d in all", added, len(layout))
	}

	kept := model.DashboardChartPosition{X: 0, Y: 0, W: 6, H: 3}
	if layout[0].Position != kept {
		t.Errorf("want the chart there kept where it is, got %+v", layout[0].Position)
	}

	firstNew := model.DashboardChartPosition{X: 0, Y: 3, W: 3, H: 2}
	if layout[1].Position != firstNew {
		t.Errorf("want the first new chart below it, got %+v", layout[1].Position)
	}

	fifthNew := model.DashboardChartPosition{X: 0, Y: 5, W: 3, H: 2}
	if layout[5].Position != fifthNew {
		t.Errorf("want the fifth new chart on the next row, got %+v", layout[5].Position)
	}
}

func TestAChartAlreadyOnTheDashboardIsNotAddedTwice(t *testing.T) {
	current := []model.Chart{{ID: "a", Position: map[string]any{"x": 0.0, "y": 0.0, "w": 3.0, "h": 2.0}}}

	layout, added := agentDashboardLayout(current, []string{"a"})

	if added != 0 || len(layout) != 1 {
		t.Errorf("want nothing added, got %d added, %d in all", added, len(layout))
	}
}

func TestEditDashboardNeedsSomethingToChange(t *testing.T) {
	a := &App{}

	_, err := a.editDashboardTool().Run(context.Background(), model.User{ID: "user-a"}, `{"workspace_id":"ws","dashboard_id":"d1"}`)
	if err == nil || err.Error() != "give at least one field to change" {
		t.Fatalf("want a request for a change, got %v", err)
	}
}
