// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"github.com/twigex/twigex/internal/agents"
)

// agentTool pairs a tool with its default. An agent stores only the tools it
// switched away from their default, so a tool added later follows its default
// on every agent without updating any of them.
type agentTool struct {
	tool        agents.Tool
	onByDefault bool
}

func (a *App) agentToolList() []agentTool {
	return []agentTool{}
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
