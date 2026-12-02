// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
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
	agentSettingUseAccess           = "agents.use_access"
	agentSettingAllowedUserIDs      = "agents.allowed_user_ids"
	agentSettingCreateAccess        = "agents.create_access"
)

var agentUseAccessValues = []string{
	model.AgentAccessAdmins,
	model.AgentAccessSelected,
	model.AgentAccessEveryone,
}

var agentCreateAccessValues = []string{
	model.AgentAccessAdmins,
	model.AgentAccessEveryone,
}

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

func (r agentLimitRange) clamp(value int) int {
	return min(max(value, r.min), r.max)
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

			ModelContextTokens: provider.ModelContextTokens,
		}

		providers = append(providers, providerSettings)
	}

	allowedUsers, appErr := a.agentAllowedUsers(config.AgentSettings.AllowedUserIDs)
	if appErr != nil {
		return nil, appErr
	}

	allowedUserIDs := []string{}

	for _, allowedUser := range allowedUsers {
		allowedUserIDs = append(allowedUserIDs, allowedUser.ID)
	}

	settings := model.AgentAdminSettings{
		Enabled:             *config.FeatureFlags.Agents,
		Providers:           providers,
		MaxStepsPerReply:    *config.AgentSettings.MaxStepsPerReply,
		MaxTokensPerReply:   *config.AgentSettings.MaxTokensPerReply,
		ReplyTimeoutSeconds: *config.AgentSettings.ReplyTimeoutSeconds,
		UseAccess:           *config.AgentSettings.UseAccess,
		AllowedUserIDs:      allowedUserIDs,
		AllowedUsers:        allowedUsers,
		CreateAccess:        *config.AgentSettings.CreateAccess,
		SwitchEnvLocked:     a.ConfigStore.EnvLocked.AgentSwitch,
		ProvidersEnvLocked:  a.ConfigStore.EnvLocked.AgentProviders,
		LimitsEnvLocked:     a.ConfigStore.EnvLocked.AgentLimits,
		AccessEnvLocked:     a.ConfigStore.EnvLocked.AgentAccess,
	}

	return &settings, nil
}

func (a *App) UpdateAgentSettings(user model.User, settings model.AgentAdminSettings) *model.AppError {
	if user.Role != model.SystemAdminRoleId {
		return model.NewAppError("session.not_authorized", http.StatusForbidden)
	}

	envLocked := a.ConfigStore.EnvLocked

	if envLocked.AgentSwitch && envLocked.AgentProviders && envLocked.AgentLimits && envLocked.AgentAccess {
		return model.NewAppError("settings.env_locked", http.StatusForbidden)
	}

	batch := map[string]string{}

	if !envLocked.AgentSwitch {
		batch[agentSettingEnabled] = strconv.FormatBool(settings.Enabled)
	}

	var providers []model.AIProvider

	if !envLocked.AgentProviders {
		checkedProviders, storedProviders, appErr := a.agentProvidersToSave(settings)
		if appErr != nil {
			return appErr
		}

		batch[agentSettingProviders] = storedProviders
		providers = checkedProviders
	}

	if !envLocked.AgentLimits {
		appErr := validateAgentLimits(settings)
		if appErr != nil {
			return appErr
		}

		batch[agentSettingMaxStepsPerReply] = strconv.Itoa(settings.MaxStepsPerReply)
		batch[agentSettingMaxTokensPerReply] = strconv.Itoa(settings.MaxTokensPerReply)
		batch[agentSettingReplyTimeoutSeconds] = strconv.Itoa(settings.ReplyTimeoutSeconds)
	}

	var allowedUserIDs []string

	if !envLocked.AgentAccess {
		accessBatch, checkedUserIDs, appErr := a.agentAccessSettingsBatch(settings)
		if appErr != nil {
			return appErr
		}

		maps.Copy(batch, accessBatch)
		allowedUserIDs = checkedUserIDs
	}

	err := a.Store.SystemSettings.UpdateBatch(batch)
	if err != nil {
		tlog.Errorw("Failed to update agent settings", "error", err)
		return model.NewAppError("settings.update_failed", http.StatusInternalServerError)
	}

	config := a.ConfigStore.Config

	if !envLocked.AgentSwitch {
		config.FeatureFlags.Agents = model.NewBool(settings.Enabled)
	}

	if !envLocked.AgentProviders {
		config.AgentSettings.Providers = providers
	}

	if !envLocked.AgentLimits {
		config.AgentSettings.MaxStepsPerReply = model.NewInt(settings.MaxStepsPerReply)
		config.AgentSettings.MaxTokensPerReply = model.NewInt(settings.MaxTokensPerReply)
		config.AgentSettings.ReplyTimeoutSeconds = model.NewInt(settings.ReplyTimeoutSeconds)
	}

	if !envLocked.AgentAccess {
		config.AgentSettings.UseAccess = model.NewString(settings.UseAccess)
		config.AgentSettings.AllowedUserIDs = allowedUserIDs
		config.AgentSettings.CreateAccess = model.NewString(settings.CreateAccess)
	}

	return nil
}

func (a *App) agentProvidersToSave(settings model.AgentAdminSettings) ([]model.AIProvider, string, *model.AppError) {
	providers, appErr := a.agentProvidersFromSettings(settings.Providers)
	if appErr != nil {
		return nil, "", appErr
	}

	storedProviders, err := encryptAgentProviders(*a.ConfigStore.Config.ServerSettings.AtRestEncryptKey, providers)
	if err != nil {
		tlog.Errorw("Failed to encrypt agent provider keys", "error", err)
		return nil, "", model.NewAppError("settings.encrypt_failed", http.StatusInternalServerError)
	}

	return providers, storedProviders, nil
}

func (a *App) agentAccessSettingsBatch(settings model.AgentAdminSettings) (map[string]string, []string, *model.AppError) {
	appErr := validateAgentAccess(settings)
	if appErr != nil {
		return nil, nil, appErr
	}

	allowedUsers, appErr := a.agentAllowedUsers(settings.AllowedUserIDs)
	if appErr != nil {
		return nil, nil, appErr
	}

	allowedUserIDs := []string{}

	for _, allowedUser := range allowedUsers {
		allowedUserIDs = append(allowedUserIDs, allowedUser.ID)
	}

	storedUserIDs, err := json.Marshal(allowedUserIDs)
	if err != nil {
		tlog.Errorw("Failed to encode agent users", "error", err)
		return nil, nil, model.NewAppError("settings.update_failed", http.StatusInternalServerError)
	}

	batch := map[string]string{
		agentSettingUseAccess:      settings.UseAccess,
		agentSettingAllowedUserIDs: string(storedUserIDs),
		agentSettingCreateAccess:   settings.CreateAccess,
	}

	return batch, allowedUserIDs, nil
}

func validateAgentAccess(settings model.AgentAdminSettings) *model.AppError {
	if !slices.Contains(agentUseAccessValues, settings.UseAccess) {
		return model.NewAppError("agents.invalid_access", http.StatusBadRequest)
	}

	if !slices.Contains(agentCreateAccessValues, settings.CreateAccess) {
		return model.NewAppError("agents.invalid_access", http.StatusBadRequest)
	}

	return nil
}

// Users who were deleted or deactivated are left out, so the list only ever
// names people who can still sign in.
func (a *App) agentAllowedUsers(userIDs []string) ([]model.User, *model.AppError) {
	ids := []string{}

	for _, id := range userIDs {
		id = strings.TrimSpace(id)

		if id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}

	if len(ids) == 0 {
		return []model.User{}, nil
	}

	ctx, cancel := a.dbCtx(context.Background())
	defer cancel()

	users, err := a.Store.User.GetActiveByIDs(ctx, ids)
	if err != nil {
		tlog.Errorw("Failed to get agent users", "error", err)
		return nil, model.NewAppError("agents.get_failed", http.StatusInternalServerError)
	}

	return users, nil
}

const agentModelListTimeout = 20 * time.Second

const (
	agentContextTokensMin = 2048
	agentContextTokensMax = 10_000_000
)

// The lengths of the agents table columns that hold them.
const (
	agentProviderIDMaxLength = 64
	agentModelNameMaxLength  = 255
)

func (a *App) ListAgentProviderModels(ctx context.Context, user model.User, input model.AgentProviderSettings) ([]model.AgentProviderModel, *model.AppError) {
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

	listed, err := agents.ListModels(ctx, kind, baseURL, apiKey)
	if err != nil {
		tlog.Infow("Failed to list agent provider models", "kind", kind, "error", err)
		return nil, model.NewAppError("agents.models_failed", http.StatusBadGateway)
	}

	models := []model.AgentProviderModel{}

	for _, listedModel := range listed {
		providerModel := model.AgentProviderModel{
			Name:          listedModel.Name,
			ContextTokens: listedModel.ContextTokens,
		}

		models = append(models, providerModel)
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

			ModelContextTokens: provider.ModelContextTokens,
		}

		_, appErr := cleanAgentProvider(input)
		if appErr != nil {
			tlog.Errorw("Agent provider settings are not valid: check its kind, base URL, models and context sizes", "provider_id", provider.ID, "kind", provider.Kind)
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

		ModelContextTokens: map[string]int{},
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

	// A size is kept only for a model the provider lists, so removing a
	// model also removes its size.
	for modelName, tokens := range input.ModelContextTokens {
		modelName = strings.TrimSpace(modelName)

		if tokens == 0 || !slices.Contains(provider.Models, modelName) {
			continue
		}

		if tokens < agentContextTokensMin || tokens > agentContextTokensMax {
			return model.AIProvider{}, invalid
		}

		provider.ModelContextTokens[modelName] = tokens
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

			ModelContextTokens: provider.ModelContextTokens,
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

			ModelContextTokens: storedProvider.ModelContextTokens,
		}

		providers = append(providers, provider)
	}

	return providers, nil
}

func loadAgentSwitch(all map[string]string, config *model.ServerConfig) {
	if value := all[agentSettingEnabled]; value != "" {
		enabled := parse.Bool(value, false)
		config.FeatureFlags.Agents = &enabled
	}
}

func loadAgentProviders(all map[string]string, encryptKey string, config *model.ServerConfig) error {
	if value := all[agentSettingProviders]; value != "" {
		providers, err := decryptAgentProviders(encryptKey, value)
		if err != nil {
			return fmt.Errorf("failed to read agent providers: %w", err)
		}

		config.AgentSettings.Providers = providers
	}

	return nil
}

func loadAgentLimits(all map[string]string, config *model.ServerConfig) {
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
}

func loadAgentAccessSettings(all map[string]string, config *model.ServerConfig) error {
	if value := all[agentSettingUseAccess]; value != "" {
		config.AgentSettings.UseAccess = model.NewString(value)
	}

	if value := all[agentSettingAllowedUserIDs]; value != "" {
		userIDs := []string{}

		err := json.Unmarshal([]byte(value), &userIDs)
		if err != nil {
			return fmt.Errorf("failed to read agent users: %w", err)
		}

		config.AgentSettings.AllowedUserIDs = userIDs
	}

	if value := all[agentSettingCreateAccess]; value != "" {
		config.AgentSettings.CreateAccess = model.NewString(value)
	}

	return nil
}
