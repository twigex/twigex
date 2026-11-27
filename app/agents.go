// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/tlog"
)

const (
	agentNameMaxLength         = 255
	agentInstructionsMaxLength = 20000
	agentThreadListLimit       = 100
)

func (a *App) agentsEnabled() bool {
	return *a.ConfigStore.Config.FeatureFlags.Agents
}

func agentVisibleTo(agent model.Agent, user model.User) bool {
	if agent.DeletedAt != 0 {
		return false
	}

	if agent.IsSystem {
		return true
	}

	return agent.CreatedBy == user.ID
}

func agentEditableBy(agent model.Agent, user model.User) bool {
	if agent.IsSystem {
		return user.Role == model.SystemAdminRoleId
	}

	return agent.CreatedBy == user.ID
}

func (a *App) findAgentProvider(providerID string, modelName string) (model.AIProvider, bool) {
	for _, provider := range a.ConfigStore.Config.AgentSettings.Providers {
		if provider.ID != providerID {
			continue
		}

		if slices.Contains(provider.Models, modelName) {
			return provider, true
		}
	}

	return model.AIProvider{}, false
}

func (a *App) GetAgentProviderChoices(user model.User) ([]model.AgentProviderChoice, *model.AppError) {
	if !a.agentsEnabled() {
		return nil, model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	choices := []model.AgentProviderChoice{}

	for _, provider := range a.ConfigStore.Config.AgentSettings.Providers {
		choice := model.AgentProviderChoice{
			ID:     provider.ID,
			Name:   provider.Name,
			Models: provider.Models,
		}

		choices = append(choices, choice)
	}

	return choices, nil
}

func (a *App) GetAgents(ctx context.Context, user model.User) ([]model.Agent, *model.AppError) {
	if !a.agentsEnabled() {
		return nil, model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	ctx, cancel := a.dbCtx(ctx)
	defer cancel()

	agents, err := a.Store.Agents.GetAgentsForUser(ctx, user.ID)
	if err != nil {
		tlog.Errorw("Failed to get agents", "user_id", user.ID, "error", err)
		return nil, model.NewAppError("agents.get_failed", http.StatusInternalServerError)
	}

	return agents, nil
}

func (a *App) CreateAgent(ctx context.Context, user model.User, input model.AgentInput) (*model.Agent, *model.AppError) {
	if !a.agentsEnabled() {
		return nil, model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	if input.IsSystem && user.Role != model.SystemAdminRoleId {
		return nil, model.NewAppError("agents.forbidden", http.StatusForbidden)
	}

	appErr := a.validateAgentInput(input)
	if appErr != nil {
		return nil, appErr
	}

	now := time.Now().Unix()

	agent := model.Agent{
		ID:            model.NewID(),
		Name:          strings.TrimSpace(input.Name),
		Instructions:  strings.TrimSpace(input.Instructions),
		ProviderID:    input.ProviderID,
		Model:         input.Model,
		ToolOverrides: input.ToolOverrides,
		IsSystem:      input.IsSystem,
		CreatedBy:     user.ID,
		CreatedAt:     now,
		UpdatedAt:     now,
	}

	if agent.ToolOverrides == nil {
		agent.ToolOverrides = map[string]bool{}
	}

	ctx, cancel := a.dbCtx(ctx)
	defer cancel()

	err := a.Store.Agents.CreateAgent(ctx, agent)
	if err != nil {
		tlog.Errorw("Failed to create agent", "user_id", user.ID, "error", err)
		return nil, model.NewAppError("agents.save_failed", http.StatusInternalServerError)
	}

	return &agent, nil
}

func (a *App) UpdateAgent(ctx context.Context, user model.User, agentID string, input model.AgentInput) (*model.Agent, *model.AppError) {
	if !a.agentsEnabled() {
		return nil, model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	ctx, cancel := a.dbCtx(ctx)
	defer cancel()

	agent, appErr := a.getEditableAgent(ctx, user, agentID)
	if appErr != nil {
		return nil, appErr
	}

	if input.IsSystem && user.Role != model.SystemAdminRoleId {
		return nil, model.NewAppError("agents.forbidden", http.StatusForbidden)
	}

	appErr = a.validateAgentInput(input)
	if appErr != nil {
		return nil, appErr
	}

	agent.Name = strings.TrimSpace(input.Name)
	agent.Instructions = strings.TrimSpace(input.Instructions)
	agent.ProviderID = input.ProviderID
	agent.Model = input.Model
	agent.ToolOverrides = input.ToolOverrides
	agent.IsSystem = input.IsSystem
	agent.UpdatedAt = time.Now().Unix()

	if agent.ToolOverrides == nil {
		agent.ToolOverrides = map[string]bool{}
	}

	err := a.Store.Agents.UpdateAgent(ctx, *agent)
	if err != nil {
		tlog.Errorw("Failed to update agent", "agent_id", agentID, "error", err)
		return nil, model.NewAppError("agents.save_failed", http.StatusInternalServerError)
	}

	return agent, nil
}

func (a *App) DeleteAgent(ctx context.Context, user model.User, agentID string) *model.AppError {
	if !a.agentsEnabled() {
		return model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	ctx, cancel := a.dbCtx(ctx)
	defer cancel()

	_, appErr := a.getEditableAgent(ctx, user, agentID)
	if appErr != nil {
		return appErr
	}

	err := a.Store.Agents.DeleteAgent(ctx, agentID, time.Now().Unix())
	if err != nil {
		tlog.Errorw("Failed to delete agent", "agent_id", agentID, "error", err)
		return model.NewAppError("agents.save_failed", http.StatusInternalServerError)
	}

	return nil
}

func (a *App) getVisibleAgent(ctx context.Context, user model.User, agentID string) (*model.Agent, *model.AppError) {
	agent, err := a.Store.Agents.GetAgent(ctx, agentID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.NewAppError("agents.not_found", http.StatusNotFound)
	}

	if err != nil {
		tlog.Errorw("Failed to get agent", "agent_id", agentID, "error", err)
		return nil, model.NewAppError("agents.get_failed", http.StatusInternalServerError)
	}

	if !agentVisibleTo(*agent, user) {
		return nil, model.NewAppError("agents.not_found", http.StatusNotFound)
	}

	return agent, nil
}

func (a *App) getEditableAgent(ctx context.Context, user model.User, agentID string) (*model.Agent, *model.AppError) {
	agent, appErr := a.getVisibleAgent(ctx, user, agentID)
	if appErr != nil {
		return nil, appErr
	}

	if !agentEditableBy(*agent, user) {
		return nil, model.NewAppError("agents.forbidden", http.StatusForbidden)
	}

	return agent, nil
}

func (a *App) validateAgentInput(input model.AgentInput) *model.AppError {
	name := strings.TrimSpace(input.Name)

	if name == "" || utf8.RuneCountInString(name) > agentNameMaxLength {
		return model.NewAppError("agents.invalid_name", http.StatusBadRequest)
	}

	if utf8.RuneCountInString(input.Instructions) > agentInstructionsMaxLength {
		return model.NewAppError("agents.instructions_too_long", http.StatusBadRequest)
	}

	_, allowed := a.findAgentProvider(input.ProviderID, input.Model)
	if !allowed {
		return model.NewAppError("agents.model_not_allowed", http.StatusBadRequest)
	}

	for toolName := range input.ToolOverrides {
		if !a.isKnownAgentTool(toolName) {
			return model.NewAppError("agents.unknown_tool", http.StatusBadRequest)
		}
	}

	return nil
}
