// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/twigex/twigex/crypto"
	"github.com/twigex/twigex/internal/agents"
	"github.com/twigex/twigex/internal/parse"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/tlog"
)

const (
	agentSettingEnabled             = "agents.enabled"
	agentSettingProviders           = "agents.providers"
	agentSettingMaxStepsPerReply    = "agents.max_steps_per_reply"
	agentSettingMaxTokensPerReply   = "agents.max_tokens_per_reply"
	agentSettingReplyTimeoutSeconds = "agents.reply_timeout_seconds"
)

var agentProviderKinds = []string{
	agents.ProviderKindOpenRouter,
	agents.ProviderKindOpenAI,
	agents.ProviderKindOpenAICompatible,
	agents.ProviderKindAnthropic,
}

type agentLimitRange struct {
	min int
	max int
}

var (
	agentStepsRange   = agentLimitRange{min: 1, max: 50}
	agentTokensRange  = agentLimitRange{min: 1000, max: 10000000}
	agentTimeoutRange = agentLimitRange{min: 10, max: 3600}
)

func (r agentLimitRange) contains(value int) bool {
	return value >= r.min && value <= r.max
}

func (a *App) GetAgentSettings(user model.User) (*model.AgentAdminSettings, *model.AppError) {
	if user.Role != model.SystemAdminRoleId {
		return nil, model.NewAppError("session.not_authorized", http.StatusForbidden)
	}

	config := a.ConfigStore.Config

	providers := []model.AgentProviderSettings{}

	for _, provider := range config.AgentSettings.Providers {
		maskedKey := ""
		if provider.APIKey != "" {
			maskedKey = model.AgentAPIKeyUnchanged
		}

		providerSettings := model.AgentProviderSettings{
			ID:      provider.ID,
			Name:    provider.Name,
			Kind:    provider.Kind,
			BaseURL: provider.BaseURL,
			APIKey:  maskedKey,
			Models:  provider.Models,
		}

		providers = append(providers, providerSettings)
	}

	settings := model.AgentAdminSettings{
		Enabled:             *config.FeatureFlags.Agents,
		Providers:           providers,
		MaxStepsPerReply:    *config.AgentSettings.MaxStepsPerReply,
		MaxTokensPerReply:   *config.AgentSettings.MaxTokensPerReply,
		ReplyTimeoutSeconds: *config.AgentSettings.ReplyTimeoutSeconds,
		EnvLocked:           a.ConfigStore.EnvLocked.Agents,
	}

	return &settings, nil
}

func (a *App) UpdateAgentSettings(user model.User, settings model.AgentAdminSettings) *model.AppError {
	if user.Role != model.SystemAdminRoleId {
		return model.NewAppError("session.not_authorized", http.StatusForbidden)
	}

	if a.ConfigStore.EnvLocked.Agents {
		return model.NewAppError("settings.env_locked", http.StatusForbidden)
	}

	appErr := validateAgentLimits(settings)
	if appErr != nil {
		return appErr
	}

	providers, appErr := a.agentProvidersFromSettings(settings.Providers)
	if appErr != nil {
		return appErr
	}

	storedProviders, err := encryptAgentProviders(*a.ConfigStore.Config.ServerSettings.AtRestEncryptKey, providers)
	if err != nil {
		tlog.Errorw("Failed to encrypt agent provider keys", "error", err)
		return model.NewAppError("settings.encrypt_failed", http.StatusInternalServerError)
	}

	batch := map[string]string{
		agentSettingEnabled:             strconv.FormatBool(settings.Enabled),
		agentSettingProviders:           storedProviders,
		agentSettingMaxStepsPerReply:    strconv.Itoa(settings.MaxStepsPerReply),
		agentSettingMaxTokensPerReply:   strconv.Itoa(settings.MaxTokensPerReply),
		agentSettingReplyTimeoutSeconds: strconv.Itoa(settings.ReplyTimeoutSeconds),
	}

	err = a.Store.SystemSettings.UpdateBatch(batch)
	if err != nil {
		tlog.Errorw("Failed to update agent settings", "error", err)
		return model.NewAppError("settings.update_failed", http.StatusInternalServerError)
	}

	config := a.ConfigStore.Config
	config.FeatureFlags.Agents = model.NewBool(settings.Enabled)
	config.AgentSettings.Providers = providers
	config.AgentSettings.MaxStepsPerReply = model.NewInt(settings.MaxStepsPerReply)
	config.AgentSettings.MaxTokensPerReply = model.NewInt(settings.MaxTokensPerReply)
	config.AgentSettings.ReplyTimeoutSeconds = model.NewInt(settings.ReplyTimeoutSeconds)

	return nil
}

const agentModelListTimeout = 20 * time.Second

// The lengths of the agents table columns that hold them.
const (
	agentProviderIDMaxLength = 64
	agentModelNameMaxLength  = 255
)

func (a *App) ListAgentProviderModels(ctx context.Context, user model.User, input model.AgentProviderSettings) ([]string, *model.AppError) {
	if user.Role != model.SystemAdminRoleId {
		return nil, model.NewAppError("session.not_authorized", http.StatusForbidden)
	}

	invalid := model.NewAppError("agents.invalid_provider", http.StatusBadRequest)

	kind := input.Kind
	baseURL := strings.TrimSpace(input.BaseURL)
	apiKey := strings.TrimSpace(input.APIKey)

	if !slices.Contains(agentProviderKinds, kind) {
		return nil, invalid
	}

	if kind == agents.ProviderKindOpenAICompatible && baseURL == "" {
		return nil, invalid
	}

	if baseURL != "" && !isHTTPURL(baseURL) {
		return nil, invalid
	}

	if apiKey == model.AgentAPIKeyUnchanged {
		storedKey, appErr := a.storedAgentProviderKey(input)
		if appErr != nil {
			return nil, appErr
		}

		apiKey = storedKey
	}

	ctx, cancel := context.WithTimeout(ctx, agentModelListTimeout)
	defer cancel()

	models, err := agents.ListModels(ctx, kind, baseURL, apiKey)
	if err != nil {
		tlog.Infow("Failed to list agent provider models", "kind", kind, "error", err)
		return nil, model.NewAppError("agents.models_failed", http.StatusBadGateway)
	}

	return models, nil
}

// A stored key is kept only for the address it was entered for, so changing
// the address cannot send the key somewhere new without typing it again.
func (a *App) storedAgentProviderKey(input model.AgentProviderSettings) (string, *model.AppError) {
	for _, provider := range a.ConfigStore.Config.AgentSettings.Providers {
		if provider.ID != strings.TrimSpace(input.ID) {
			continue
		}

		sameAddress := provider.Kind == input.Kind && provider.BaseURL == strings.TrimSpace(input.BaseURL)

		if !sameAddress && provider.APIKey != "" {
			return "", model.NewAppError("agents.api_key_needed", http.StatusBadRequest)
		}

		return provider.APIKey, nil
	}

	return "", nil
}

func validateAgentLimits(settings model.AgentAdminSettings) *model.AppError {
	if !agentStepsRange.contains(settings.MaxStepsPerReply) {
		return model.NewAppError("agents.invalid_limits", http.StatusBadRequest)
	}

	if !agentTokensRange.contains(settings.MaxTokensPerReply) {
		return model.NewAppError("agents.invalid_limits", http.StatusBadRequest)
	}

	if !agentTimeoutRange.contains(settings.ReplyTimeoutSeconds) {
		return model.NewAppError("agents.invalid_limits", http.StatusBadRequest)
	}

	return nil
}

// agentProvidersFromSettings checks each provider and fills in the stored key
// where the admin left the masked placeholder, so a key never has to be sent
// back to the browser to keep it.
func (a *App) agentProvidersFromSettings(input []model.AgentProviderSettings) ([]model.AIProvider, *model.AppError) {
	providers := []model.AIProvider{}
	seenIDs := map[string]bool{}

	for _, providerInput := range input {
		provider, appErr := cleanAgentProvider(providerInput)
		if appErr != nil {
			return nil, appErr
		}

		if seenIDs[provider.ID] {
			return nil, model.NewAppError("agents.invalid_provider", http.StatusBadRequest)
		}

		seenIDs[provider.ID] = true

		if providerInput.APIKey == model.AgentAPIKeyUnchanged {
			storedKey, appErr := a.storedAgentProviderKey(providerInput)
			if appErr != nil {
				return nil, appErr
			}

			provider.APIKey = storedKey
		}

		providers = append(providers, provider)
	}

	return providers, nil
}

// A provider set through environment variables is not checked when read, so
// a mistake there is reported at startup instead of failing every reply.
func (a *App) CheckAgentProviders() {
	for _, provider := range a.ConfigStore.Config.AgentSettings.Providers {
		input := model.AgentProviderSettings{
			ID:      provider.ID,
			Name:    provider.Name,
			Kind:    provider.Kind,
			BaseURL: provider.BaseURL,
			Models:  provider.Models,
		}

		_, appErr := cleanAgentProvider(input)
		if appErr != nil {
			tlog.Errorw("Agent provider cannot be used: check its kind, base URL and models", "provider_id", provider.ID, "kind", provider.Kind)
		}
	}
}

func cleanAgentProvider(input model.AgentProviderSettings) (model.AIProvider, *model.AppError) {
	invalid := model.NewAppError("agents.invalid_provider", http.StatusBadRequest)

	provider := model.AIProvider{
		ID:      strings.TrimSpace(input.ID),
		Name:    strings.TrimSpace(input.Name),
		Kind:    input.Kind,
		BaseURL: strings.TrimSpace(input.BaseURL),
		APIKey:  strings.TrimSpace(input.APIKey),
		Models:  []string{},
	}

	if provider.ID == "" {
		provider.ID = model.NewID()
	}

	if len(provider.ID) > agentProviderIDMaxLength {
		return model.AIProvider{}, invalid
	}

	if provider.Name == "" || !slices.Contains(agentProviderKinds, provider.Kind) {
		return model.AIProvider{}, invalid
	}

	if provider.Kind == agents.ProviderKindOpenAICompatible && provider.BaseURL == "" {
		return model.AIProvider{}, invalid
	}

	if provider.BaseURL != "" && !isHTTPURL(provider.BaseURL) {
		return model.AIProvider{}, invalid
	}

	for _, modelName := range input.Models {
		modelName = strings.TrimSpace(modelName)

		if len(modelName) > agentModelNameMaxLength {
			return model.AIProvider{}, invalid
		}

		if modelName != "" && !slices.Contains(provider.Models, modelName) {
			provider.Models = append(provider.Models, modelName)
		}
	}

	if len(provider.Models) == 0 {
		return model.AIProvider{}, invalid
	}

	return provider, nil
}

func isHTTPURL(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}

	return parsed.Host != ""
}

func encryptAgentProviders(encryptKey string, providers []model.AIProvider) (string, error) {
	stored := []model.AgentProviderSettings{}

	for _, provider := range providers {
		encryptedKey := ""

		if provider.APIKey != "" {
			encrypted, err := crypto.Encrypt(encryptKey, provider.APIKey)
			if err != nil {
				return "", err
			}

			encryptedKey = encrypted
		}

		storedProvider := model.AgentProviderSettings{
			ID:      provider.ID,
			Name:    provider.Name,
			Kind:    provider.Kind,
			BaseURL: provider.BaseURL,
			APIKey:  encryptedKey,
			Models:  provider.Models,
		}

		stored = append(stored, storedProvider)
	}

	encoded, err := json.Marshal(stored)
	if err != nil {
		return "", err
	}

	return string(encoded), nil
}

func decryptAgentProviders(encryptKey string, value string) ([]model.AIProvider, error) {
	stored := []model.AgentProviderSettings{}

	err := json.Unmarshal([]byte(value), &stored)
	if err != nil {
		return nil, err
	}

	providers := []model.AIProvider{}

	for _, storedProvider := range stored {
		apiKey := ""

		if storedProvider.APIKey != "" {
			decrypted, err := crypto.Decrypt(encryptKey, storedProvider.APIKey)
			if err != nil {
				return nil, err
			}

			apiKey = decrypted
		}

		provider := model.AIProvider{
			ID:      storedProvider.ID,
			Name:    storedProvider.Name,
			Kind:    storedProvider.Kind,
			BaseURL: storedProvider.BaseURL,
			APIKey:  apiKey,
			Models:  storedProvider.Models,
		}

		providers = append(providers, provider)
	}

	return providers, nil
}

func loadAgentSettings(all map[string]string, encryptKey string, config *model.ServerConfig) error {
	if value := all[agentSettingEnabled]; value != "" {
		enabled := parse.Bool(value, false)
		config.FeatureFlags.Agents = &enabled
	}

	if value := all[agentSettingProviders]; value != "" {
		providers, err := decryptAgentProviders(encryptKey, value)
		if err != nil {
			return fmt.Errorf("failed to read agent providers: %w", err)
		}

		config.AgentSettings.Providers = providers
	}

	if value := all[agentSettingMaxStepsPerReply]; value != "" {
		steps := parse.Int(value, *config.AgentSettings.MaxStepsPerReply)
		config.AgentSettings.MaxStepsPerReply = &steps
	}

	if value := all[agentSettingMaxTokensPerReply]; value != "" {
		tokens := parse.Int(value, *config.AgentSettings.MaxTokensPerReply)
		config.AgentSettings.MaxTokensPerReply = &tokens
	}

	if value := all[agentSettingReplyTimeoutSeconds]; value != "" {
		timeout := parse.Int(value, *config.AgentSettings.ReplyTimeoutSeconds)
		config.AgentSettings.ReplyTimeoutSeconds = &timeout
	}

	return nil
}
