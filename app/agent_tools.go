// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"net/http"

	"github.com/twigex/twigex/internal/agents"
	"github.com/twigex/twigex/model"
)

// agentTool pairs a tool with its default. An agent stores only the tools it
// switched away from their default, so a tool added later follows its default
// on every agent without updating any of them.
type agentTool struct {
	tool                agents.Tool
	onByDefault         bool
	changesData         bool
	needsKnowledgeGraph bool
}

func (a *App) agentToolList() []agentTool {
	if a.testAgentTools != nil {
		return a.testAgentTools
	}

	tools := []agentTool{}

	tools = append(tools, a.agentChatTools()...)
	tools = append(tools, a.agentFileTools()...)
	tools = append(tools, a.agentProjectTools()...)
	tools = append(tools, a.agentCollimatoTools()...)
	tools = append(tools, a.agentMeetingTools()...)
	tools = append(tools, a.agentNotificationTools()...)
	tools = append(tools, a.agentGraphTools()...)

	return tools
}

// While the knowledge graph is off its tools stay known, so agents saved with
// them stay valid, but no agent is offered them.
func (a *App) agentToolAvailable(entry agentTool) bool {
	if entry.needsKnowledgeGraph {
		return a.knowledgeGraphOn()
	}

	return true
}

func (a *App) isKnownAgentTool(name string) bool {
	for _, entry := range a.agentToolList() {
		if entry.tool.Definition().Name == name {
			return true
		}
	}

	return false
}

func (a *App) agentToolsFor(toolOverrides map[string]bool) []agents.Tool {
	tools := []agents.Tool{}

	for _, entry := range a.agentToolList() {
		if !a.agentToolAvailable(entry) {
			continue
		}

		name := entry.tool.Definition().Name
		enabled := entry.onByDefault

		override, overridden := toolOverrides[name]
		if overridden {
			enabled = override
		}

		if enabled {
			tools = append(tools, entry.tool)
		}
	}

	return tools
}

func (a *App) GetAgentToolChoices(user model.User) ([]model.AgentToolChoice, *model.AppError) {
	if !a.canUseAgents(user) {
		return nil, model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	choices := []model.AgentToolChoice{}

	for _, entry := range a.agentToolList() {
		if !a.agentToolAvailable(entry) {
			continue
		}

		choice := model.AgentToolChoice{
			Name:        entry.tool.Definition().Name,
			OnByDefault: entry.onByDefault,
			ChangesData: entry.changesData,
		}

		choices = append(choices, choice)
	}

	return choices, nil
}
