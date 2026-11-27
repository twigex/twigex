// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"slices"

	"github.com/twigex/twigex/model"
)

func (a *App) canUseAgents(user model.User) bool {
	if !a.agentsEnabled() {
		return false
	}

	if user.Role == model.SystemAdminRoleId {
		return true
	}

	settings := a.ConfigStore.Config.AgentSettings

	switch *settings.UseAccess {
	case model.AgentAccessEveryone:
		return true
	case model.AgentAccessSelected:
		return slices.Contains(settings.AllowedUserIDs, user.ID)
	}

	return false
}

func (a *App) canCreateAgents(user model.User) bool {
	if !a.canUseAgents(user) {
		return false
	}

	if user.Role == model.SystemAdminRoleId {
		return true
	}

	return *a.ConfigStore.Config.AgentSettings.CreateAccess == model.AgentAccessEveryone
}

func (a *App) GetAgentAccess(user model.User) model.AgentAccess {
	access := model.AgentAccess{
		CanUse:    a.canUseAgents(user),
		CanCreate: a.canCreateAgents(user),
	}

	return access
}

// A user who may no longer create agents keeps the ones made earlier, but
// cannot use them, or the rule would be easy to get around.
func (a *App) agentUsableBy(agent model.Agent, user model.User) bool {
	if !agentVisibleTo(agent, user) {
		return false
	}

	if agent.IsSystem {
		return true
	}

	return a.canCreateAgents(user)
}
