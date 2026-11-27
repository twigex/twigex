// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"net/http"
	"testing"
)

func TestOwnerChangesTheToolsOfTheirAgent(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	agent := seedAgent(agentStore, "user-a", false)

	input := validAgentInput()
	input.Name = "Planner"
	input.ToolOverrides = map[string]bool{"create_table": true}

	updated, appErr := a.UpdateAgent(context.Background(), agentTestUser(), agent.ID, input)
	if appErr != nil {
		t.Fatalf("UpdateAgent: %v", appErr)
	}

	if updated.Name != "Planner" || !updated.ToolOverrides["create_table"] {
		t.Errorf("want the new name and tool, got %+v", updated)
	}

	saved := agentStore.agents[agent.ID]
	if saved.Name != "Planner" || !saved.ToolOverrides["create_table"] {
		t.Errorf("want the change saved, got %+v", saved)
	}
}

func TestAdminChangesASystemAgent(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	agent := seedAgent(agentStore, "someone-else", true)

	input := validAgentInput()
	input.Name = "Company helper"
	input.IsSystem = true

	_, appErr := a.UpdateAgent(context.Background(), agentTestAdmin(), agent.ID, input)
	if appErr != nil {
		t.Fatalf("UpdateAgent: %v", appErr)
	}

	saved := agentStore.agents[agent.ID]
	if saved.Name != "Company helper" || !saved.IsSystem {
		t.Errorf("want the system agent changed, got %+v", saved)
	}
}

func TestOwnerDeletesTheirAgent(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	agent := seedAgent(agentStore, "user-a", false)

	appErr := a.DeleteAgent(context.Background(), agentTestUser(), agent.ID)
	if appErr != nil {
		t.Fatalf("DeleteAgent: %v", appErr)
	}

	if agentStore.agents[agent.ID].DeletedAt == 0 {
		t.Errorf("want the agent deleted")
	}
}

func TestDeletingAnAgentNeedsTheRightToEditIt(t *testing.T) {
	cases := map[string]struct {
		createdBy  string
		isSystem   bool
		wantStatus int
	}{
		"someone else's agent": {createdBy: "user-b", isSystem: false, wantStatus: http.StatusNotFound},
		"a system agent":       {createdBy: "admin", isSystem: true, wantStatus: http.StatusForbidden},
	}

	for name, test := range cases {
		t.Run(name, func(t *testing.T) {
			agentStore := newFakeAgentStore()
			a := newAgentTestApp(true, agentStore)
			agent := seedAgent(agentStore, test.createdBy, test.isSystem)

			appErr := a.DeleteAgent(context.Background(), agentTestUser(), agent.ID)
			if appErr == nil || appErr.Status != test.wantStatus {
				t.Fatalf("want %d, got %v", test.wantStatus, appErr)
			}

			if agentStore.agents[agent.ID].DeletedAt != 0 {
				t.Errorf("want the agent kept")
			}
		})
	}
}

func TestADeletedAgentCannotBeChanged(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	agent := seedAgent(agentStore, "user-a", false)

	appErr := a.DeleteAgent(context.Background(), agentTestUser(), agent.ID)
	if appErr != nil {
		t.Fatalf("DeleteAgent: %v", appErr)
	}

	_, appErr = a.UpdateAgent(context.Background(), agentTestUser(), agent.ID, validAgentInput())
	if appErr == nil || appErr.Status != http.StatusNotFound {
		t.Fatalf("want 404 for a deleted agent, got %v", appErr)
	}
}
