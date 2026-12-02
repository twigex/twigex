// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/twigex/twigex/config"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/store"
)

type fakeAgentSettingsStore struct {
	store.SystemSettingsStore
	saved map[string]string
}

func (f *fakeAgentSettingsStore) UpdateBatch(settings map[string]string) error {
	f.saved = settings

	return nil
}

const agentSettingsTestKey = "0123456789abcdef0123456789abcdef"

func newAgentSettingsTestApp(settingsStore *fakeAgentSettingsStore) *App {
	agentSettings := model.AgentSettings{
		Providers: []model.AIProvider{
			{
				ID:     "existing",
				Name:   "OpenRouter",
				Kind:   "openrouter",
				APIKey: "old-secret",
				Models: []string{"model-a"},
			},
		},
	}
	agentSettings.SetDefaults()

	return &App{
		Store: store.Store{SystemSettings: settingsStore},
		ConfigStore: config.ConfigStore{
			Config: &model.ServerConfig{
				SqlSettings:    model.SqlSettings{QueryTimeout: model.NewInt(25)},
				ServerSettings: model.ServerSettings{AtRestEncryptKey: model.NewString(agentSettingsTestKey)},
				FeatureFlags:   model.FeatureFlags{Agents: model.NewBool(false)},
				AgentSettings:  agentSettings,
			},
		},
	}
}

func validAgentAdminSettings() model.AgentAdminSettings {
	return model.AgentAdminSettings{
		Enabled: true,
		Providers: []model.AgentProviderSettings{
			{
				ID:     "existing",
				Name:   "OpenRouter",
				Kind:   "openrouter",
				APIKey: model.AgentAPIKeyUnchanged,
				Models: []string{"model-a", " model-b ", ""},
			},
		},
		MaxStepsPerReply:    10,
		MaxTokensPerReply:   100000,
		ReplyTimeoutSeconds: 180,
		UseAccess:           model.AgentAccessAdmins,
		CreateAccess:        model.AgentAccessAdmins,
	}
}

func TestGetAgentSettingsHidesKeys(t *testing.T) {
	a := newAgentSettingsTestApp(&fakeAgentSettingsStore{})

	settings, appErr := a.GetAgentSettings(agentTestAdmin())
	if appErr != nil {
		t.Fatalf("GetAgentSettings: %v", appErr)
	}

	if settings.Providers[0].APIKey != model.AgentAPIKeyUnchanged {
		t.Errorf("want the key masked, got %q", settings.Providers[0].APIKey)
	}
}

func TestAgentSettingsNeedAdmin(t *testing.T) {
	a := newAgentSettingsTestApp(&fakeAgentSettingsStore{})

	_, appErr := a.GetAgentSettings(agentTestUser())
	if appErr == nil || appErr.Status != http.StatusForbidden {
		t.Fatalf("want 403 for reading, got %v", appErr)
	}

	appErr = a.UpdateAgentSettings(agentTestUser(), validAgentAdminSettings())
	if appErr == nil || appErr.Status != http.StatusForbidden {
		t.Fatalf("want 403 for saving, got %v", appErr)
	}
}

func TestUpdateAgentSettingsRefusedWhenSetByEnvironment(t *testing.T) {
	a := newAgentSettingsTestApp(&fakeAgentSettingsStore{})
	a.ConfigStore.EnvLocked.AgentSwitch = true
	a.ConfigStore.EnvLocked.AgentProviders = true
	a.ConfigStore.EnvLocked.AgentLimits = true
	a.ConfigStore.EnvLocked.AgentAccess = true

	appErr := a.UpdateAgentSettings(agentTestAdmin(), validAgentAdminSettings())
	if appErr == nil || appErr.Status != http.StatusForbidden {
		t.Fatalf("want 403, got %v", appErr)
	}
}

func TestUpdateAgentSettingsKeepsMaskedKey(t *testing.T) {
	settingsStore := &fakeAgentSettingsStore{}
	a := newAgentSettingsTestApp(settingsStore)

	appErr := a.UpdateAgentSettings(agentTestAdmin(), validAgentAdminSettings())
	if appErr != nil {
		t.Fatalf("UpdateAgentSettings: %v", appErr)
	}

	provider := a.ConfigStore.Config.AgentSettings.Providers[0]
	if provider.APIKey != "old-secret" {
		t.Errorf("want the old key kept, got %q", provider.APIKey)
	}

	if len(provider.Models) != 2 || provider.Models[1] != "model-b" {
		t.Errorf("want models trimmed and blanks dropped, got %v", provider.Models)
	}

	if !*a.ConfigStore.Config.FeatureFlags.Agents {
		t.Error("want agents switched on")
	}

	storedProviders := settingsStore.saved[agentSettingProviders]
	if strings.Contains(storedProviders, "old-secret") {
		t.Error("want the key encrypted in the database, found it in plain text")
	}
}

func TestUpdateAgentSettingsReplacesKey(t *testing.T) {
	a := newAgentSettingsTestApp(&fakeAgentSettingsStore{})
	settings := validAgentAdminSettings()
	settings.Providers[0].APIKey = "new-secret"

	appErr := a.UpdateAgentSettings(agentTestAdmin(), settings)
	if appErr != nil {
		t.Fatalf("UpdateAgentSettings: %v", appErr)
	}

	provider := a.ConfigStore.Config.AgentSettings.Providers[0]
	if provider.APIKey != "new-secret" {
		t.Errorf("want the new key, got %q", provider.APIKey)
	}
}

func TestUpdateAgentSettingsRejectsBadInput(t *testing.T) {
	cases := []struct {
		name   string
		change func(settings *model.AgentAdminSettings)
	}{
		{"no models", func(s *model.AgentAdminSettings) { s.Providers[0].Models = []string{" "} }},
		{"unknown kind", func(s *model.AgentAdminSettings) { s.Providers[0].Kind = "other" }},
		{"no name", func(s *model.AgentAdminSettings) { s.Providers[0].Name = "" }},
		{"compatible without address", func(s *model.AgentAdminSettings) { s.Providers[0].Kind = "openai_compatible" }},
		{"address that is not a web address", func(s *model.AgentAdminSettings) { s.Providers[0].BaseURL = "file:///etc/passwd" }},
		{"too many steps", func(s *model.AgentAdminSettings) { s.MaxStepsPerReply = 500 }},
		{"timeout too short", func(s *model.AgentAdminSettings) { s.ReplyTimeoutSeconds = 1 }},
		{"context size too small", func(s *model.AgentAdminSettings) { s.Providers[0].ModelContextTokens = map[string]int{"model-a": 100} }},
		{"context size below zero", func(s *model.AgentAdminSettings) { s.Providers[0].ModelContextTokens = map[string]int{"model-b": -1} }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newAgentSettingsTestApp(&fakeAgentSettingsStore{})
			settings := validAgentAdminSettings()
			tc.change(&settings)

			appErr := a.UpdateAgentSettings(agentTestAdmin(), settings)
			if appErr == nil || appErr.Status != http.StatusBadRequest {
				t.Fatalf("want 400, got %v", appErr)
			}
		})
	}
}

func TestAgentSettingsSurviveARestart(t *testing.T) {
	settingsStore := &fakeAgentSettingsStore{}
	a := newAgentSettingsTestApp(settingsStore)
	settings := validAgentAdminSettings()
	settings.Providers[0].APIKey = "new-secret"
	settings.Providers[0].ModelContextTokens = map[string]int{"model-a": 32768, "model-b": 0, "removed-model": 9000}

	appErr := a.UpdateAgentSettings(agentTestAdmin(), settings)
	if appErr != nil {
		t.Fatalf("UpdateAgentSettings: %v", appErr)
	}

	restarted := newAgentSettingsTestApp(&fakeAgentSettingsStore{})
	restartedConfig := restarted.ConfigStore.Config

	loadAgentSwitch(settingsStore.saved, restartedConfig)
	loadAgentLimits(settingsStore.saved, restartedConfig)

	err := loadAgentProviders(settingsStore.saved, agentSettingsTestKey, restartedConfig)
	if err != nil {
		t.Fatalf("loadAgentProviders: %v", err)
	}

	if !*restartedConfig.FeatureFlags.Agents {
		t.Error("want agents on after a restart")
	}

	provider := restartedConfig.AgentSettings.Providers[0]
	wantSizes := map[string]int{"model-a": 32768}

	if provider.APIKey != "new-secret" || len(provider.Models) != 2 || !maps.Equal(provider.ModelContextTokens, wantSizes) {
		t.Errorf("unexpected provider after a restart: %+v", provider)
	}
}

func modelListTestServer(t *testing.T, sentKey *string) *httptest.Server {
	handler := func(w http.ResponseWriter, r *http.Request) {
		*sentKey = r.Header.Get("Authorization")

		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"qwen3:8b","object":"model"},{"id":"llama3.3","object":"model"}]}`))
	}

	server := httptest.NewServer(http.HandlerFunc(handler))
	t.Cleanup(server.Close)

	return server
}

func TestListAgentProviderModelsUsesTheSavedKey(t *testing.T) {
	a := newAgentSettingsTestApp(&fakeAgentSettingsStore{})
	sentKey := ""
	server := modelListTestServer(t, &sentKey)

	stored := &a.ConfigStore.Config.AgentSettings.Providers[0]
	stored.Kind = "openai_compatible"
	stored.BaseURL = server.URL + "/v1"

	provider := model.AgentProviderSettings{
		ID:      "existing",
		Kind:    "openai_compatible",
		BaseURL: server.URL + "/v1",
		APIKey:  model.AgentAPIKeyUnchanged,
	}

	models, appErr := a.ListAgentProviderModels(context.Background(), agentTestAdmin(), provider)
	if appErr != nil {
		t.Fatalf("ListAgentProviderModels: %v", appErr)
	}

	want := []model.AgentProviderModel{{Name: "llama3.3"}, {Name: "qwen3:8b"}}
	if !slices.Equal(models, want) {
		t.Errorf("want the server's models, got %v", models)
	}

	if sentKey != "Bearer old-secret" {
		t.Errorf("want the saved key sent in place of the mask, got %q", sentKey)
	}
}

func TestTheSavedKeyIsNotSentToANewAddress(t *testing.T) {
	a := newAgentSettingsTestApp(&fakeAgentSettingsStore{})
	sentKey := ""
	server := modelListTestServer(t, &sentKey)

	provider := model.AgentProviderSettings{
		ID:      "existing",
		Kind:    "openai_compatible",
		BaseURL: server.URL + "/v1",
		APIKey:  model.AgentAPIKeyUnchanged,
	}

	_, appErr := a.ListAgentProviderModels(context.Background(), agentTestAdmin(), provider)
	if appErr == nil || appErr.ID != "agents.api_key_needed" {
		t.Fatalf("want agents.api_key_needed, got %v", appErr)
	}

	if sentKey != "" {
		t.Errorf("want nothing sent, got %q", sentKey)
	}

	settings := validAgentAdminSettings()
	settings.Providers[0].Kind = "openai_compatible"
	settings.Providers[0].BaseURL = server.URL + "/v1"

	appErr = a.UpdateAgentSettings(agentTestAdmin(), settings)
	if appErr == nil || appErr.ID != "agents.api_key_needed" {
		t.Fatalf("want agents.api_key_needed when saving, got %v", appErr)
	}
}

func TestListAgentProviderModelsIsForAdminsOnly(t *testing.T) {
	a := newAgentSettingsTestApp(&fakeAgentSettingsStore{})

	provider := model.AgentProviderSettings{ID: "existing", Kind: "openrouter", APIKey: model.AgentAPIKeyUnchanged}

	_, appErr := a.ListAgentProviderModels(context.Background(), model.User{ID: "user-a", Role: model.SystemUserRoleId}, provider)
	if appErr == nil || appErr.Status != http.StatusForbidden {
		t.Fatalf("want 403, got %v", appErr)
	}
}

func TestListAgentProviderModelsRefusesAnUnusableProvider(t *testing.T) {
	a := newAgentSettingsTestApp(&fakeAgentSettingsStore{})

	providers := []model.AgentProviderSettings{
		{Kind: "unknown"},
		{Kind: "openai_compatible"},
		{Kind: "openai", BaseURL: "ftp://example.com"},
	}

	for _, provider := range providers {
		_, appErr := a.ListAgentProviderModels(context.Background(), agentTestAdmin(), provider)
		if appErr == nil || appErr.Status != http.StatusBadRequest {
			t.Errorf("%+v: want 400, got %v", provider, appErr)
		}
	}
}

func TestListAgentProviderModelsSaysWhenTheProviderFails(t *testing.T) {
	a := newAgentSettingsTestApp(&fakeAgentSettingsStore{})
	sentKey := ""
	server := modelListTestServer(t, &sentKey)

	provider := model.AgentProviderSettings{Kind: "openai_compatible", BaseURL: server.URL + "/elsewhere"}

	_, appErr := a.ListAgentProviderModels(context.Background(), agentTestAdmin(), provider)
	if appErr == nil || appErr.ID != "agents.models_failed" {
		t.Fatalf("want agents.models_failed, got %v", appErr)
	}
}

func TestProvidersCanBeSavedWhenOnlyTheSwitchComesFromTheEnvironment(t *testing.T) {
	settingsStore := &fakeAgentSettingsStore{}
	a := newAgentSettingsTestApp(settingsStore)
	a.ConfigStore.EnvLocked.AgentSwitch = true
	settings := validAgentAdminSettings()
	settings.Enabled = true
	settings.Providers[0].APIKey = "new-secret"
	settings.MaxStepsPerReply = 20

	appErr := a.UpdateAgentSettings(agentTestAdmin(), settings)
	if appErr != nil {
		t.Fatalf("UpdateAgentSettings: %v", appErr)
	}

	if _, saved := settingsStore.saved[agentSettingEnabled]; saved {
		t.Error("want the switch from the environment left alone")
	}

	if _, saved := settingsStore.saved[agentSettingProviders]; !saved {
		t.Error("want the providers saved")
	}

	config := a.ConfigStore.Config

	if *config.FeatureFlags.Agents {
		t.Error("want the switch kept as the environment set it")
	}

	if config.AgentSettings.Providers[0].APIKey != "new-secret" || *config.AgentSettings.MaxStepsPerReply != 20 {
		t.Errorf("want the new provider key and limit in use, got %+v", config.AgentSettings)
	}
}

func TestAgentSettingsSayWhichPartsTheEnvironmentSets(t *testing.T) {
	a := newAgentSettingsTestApp(&fakeAgentSettingsStore{})
	a.ConfigStore.EnvLocked.AgentSwitch = true
	a.ConfigStore.EnvLocked.AgentLimits = true

	settings, appErr := a.GetAgentSettings(agentTestAdmin())
	if appErr != nil {
		t.Fatalf("GetAgentSettings: %v", appErr)
	}

	if !settings.SwitchEnvLocked || settings.ProvidersEnvLocked || !settings.LimitsEnvLocked || settings.AccessEnvLocked {
		t.Errorf("want only the switch and limits locked, got %+v", settings)
	}
}
