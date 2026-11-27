// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/store"
)

type fakeAgentUserStore struct {
	store.UserStore
	activeIDs []string
}

func (f *fakeAgentUserStore) GetActiveByIDs(_ context.Context, ids []string) ([]model.User, error) {
	users := []model.User{}

	for _, id := range ids {
		if slices.Contains(f.activeIDs, id) {
			users = append(users, model.User{ID: id, Name: "User " + id})
		}
	}

	return users, nil
}

func (f *fakeAgentStore) GetAgentsForUser(_ context.Context, userID string) ([]model.Agent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	agents := []model.Agent{}

	for _, agent := range f.agents {
		if agentVisibleTo(agent, model.User{ID: userID}) {
			agents = append(agents, agent)
		}
	}

	return agents, nil
}

func setAgentAccess(a *App, useAccess string, allowedUserIDs []string, createAccess string) {
	settings := &a.ConfigStore.Config.AgentSettings

	settings.UseAccess = model.NewString(useAccess)
	settings.AllowedUserIDs = allowedUserIDs
	settings.CreateAccess = model.NewString(createAccess)
}

func TestWhoCanUseAndCreateAgents(t *testing.T) {
	admin := agentTestAdmin()
	listed := model.User{ID: "listed"}
	other := model.User{ID: "other"}

	tests := []struct {
		name         string
		useAccess    string
		createAccess string
		user         model.User
		want         model.AgentAccess
	}{
		{"admins only lets an admin in", model.AgentAccessAdmins, model.AgentAccessAdmins, admin, model.AgentAccess{CanUse: true, CanCreate: true}},
		{"admins only keeps a user out", model.AgentAccessAdmins, model.AgentAccessEveryone, other, model.AgentAccess{}},
		{"selected lets a listed user in", model.AgentAccessSelected, model.AgentAccessAdmins, listed, model.AgentAccess{CanUse: true}},
		{"selected keeps others out", model.AgentAccessSelected, model.AgentAccessEveryone, other, model.AgentAccess{}},
		{"selected always lets an admin in", model.AgentAccessSelected, model.AgentAccessAdmins, admin, model.AgentAccess{CanUse: true, CanCreate: true}},
		{"everyone lets a user in", model.AgentAccessEveryone, model.AgentAccessAdmins, other, model.AgentAccess{CanUse: true}},
		{"everyone may create", model.AgentAccessEveryone, model.AgentAccessEveryone, other, model.AgentAccess{CanUse: true, CanCreate: true}},
		{"a listed user may create", model.AgentAccessSelected, model.AgentAccessEveryone, listed, model.AgentAccess{CanUse: true, CanCreate: true}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			a := newAgentTestApp(true, newFakeAgentStore())
			setAgentAccess(a, test.useAccess, []string{"listed"}, test.createAccess)

			got := a.GetAgentAccess(test.user)
			if got != test.want {
				t.Errorf("want %+v, got %+v", test.want, got)
			}
		})
	}
}

func TestNobodyUsesAgentsWhileTheyAreOff(t *testing.T) {
	a := newAgentTestApp(false, newFakeAgentStore())

	got := a.GetAgentAccess(agentTestAdmin())
	if got.CanUse || got.CanCreate {
		t.Errorf("want no access while agents are off, got %+v", got)
	}
}

func TestAUserWithoutAccessFindsNoAgents(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	setAgentAccess(a, model.AgentAccessAdmins, []string{}, model.AgentAccessAdmins)
	user := agentTestUser()
	agent := seedAgent(agentStore, user.ID, false)
	thread := seedThread(agentStore, agent.ID, user.ID)
	ctx := context.Background()

	_, appErr := a.GetAgents(ctx, user)
	if appErr == nil || appErr.Status != http.StatusNotFound {
		t.Errorf("GetAgents: want 404, got %v", appErr)
	}

	_, appErr = a.GetAgentThreadMessages(ctx, user, thread.ID, 0)
	if appErr == nil || appErr.Status != http.StatusNotFound {
		t.Errorf("GetAgentThreadMessages: want 404, got %v", appErr)
	}

	_, appErr = a.SendAgentMessage(ctx, user, thread.ID, model.AgentMessageInput{Text: "Hello"})
	if appErr == nil || appErr.Status != http.StatusNotFound {
		t.Errorf("SendAgentMessage: want 404, got %v", appErr)
	}

	appErr = a.ApproveAgentToolCall(ctx, user, thread.ID, "call-1")
	if appErr == nil || appErr.Status != http.StatusNotFound {
		t.Errorf("ApproveAgentToolCall: want 404, got %v", appErr)
	}
}

func TestAListedUserOpensTheirThread(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	user := agentTestUser()
	setAgentAccess(a, model.AgentAccessSelected, []string{user.ID}, model.AgentAccessAdmins)
	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, user.ID)

	_, appErr := a.GetAgentThreadMessages(context.Background(), user, thread.ID, 0)
	if appErr != nil {
		t.Fatalf("GetAgentThreadMessages: %v", appErr)
	}
}

func TestAUserWhoMayNotCreateCannotChangeAgents(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	setAgentAccess(a, model.AgentAccessEveryone, []string{}, model.AgentAccessAdmins)
	user := agentTestUser()
	agent := seedAgent(agentStore, user.ID, false)
	ctx := context.Background()

	_, appErr := a.CreateAgent(ctx, user, validAgentInput())
	if appErr == nil || appErr.Status != http.StatusForbidden {
		t.Errorf("CreateAgent: want 403, got %v", appErr)
	}

	_, appErr = a.UpdateAgent(ctx, user, agent.ID, validAgentInput())
	if appErr == nil || appErr.Status != http.StatusForbidden {
		t.Errorf("UpdateAgent: want 403, got %v", appErr)
	}

	appErr = a.DeleteAgent(ctx, user, agent.ID)
	if appErr == nil || appErr.Status != http.StatusForbidden {
		t.Errorf("DeleteAgent: want 403, got %v", appErr)
	}
}

func TestOwnAgentsStopAnsweringWithoutTheRightToCreate(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	setAgentAccess(a, model.AgentAccessEveryone, []string{}, model.AgentAccessAdmins)
	user := agentTestUser()
	ownAgent := seedAgent(agentStore, user.ID, false)
	systemAgent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, ownAgent.ID, user.ID)
	ctx := context.Background()

	agents, appErr := a.GetAgents(ctx, user)
	if appErr != nil {
		t.Fatalf("GetAgents: %v", appErr)
	}

	if len(agents) != 1 || agents[0].ID != systemAgent.ID {
		t.Errorf("want only the system agent, got %+v", agents)
	}

	_, appErr = a.SendAgentMessage(ctx, user, thread.ID, model.AgentMessageInput{Text: "Hello"})
	if appErr == nil || appErr.Status != http.StatusConflict {
		t.Errorf("SendAgentMessage: want 409, got %v", appErr)
	}
}

func TestAgentAccessSettingsSurviveARestart(t *testing.T) {
	settingsStore := &fakeAgentSettingsStore{}
	a := newAgentSettingsTestApp(settingsStore)
	a.Store.User = &fakeAgentUserStore{activeIDs: []string{"user-a", "user-b"}}
	settings := validAgentAdminSettings()
	settings.UseAccess = model.AgentAccessSelected
	settings.AllowedUserIDs = []string{"user-a", " user-b ", "user-a", "gone", ""}
	settings.CreateAccess = model.AgentAccessEveryone

	appErr := a.UpdateAgentSettings(agentTestAdmin(), settings)
	if appErr != nil {
		t.Fatalf("UpdateAgentSettings: %v", appErr)
	}

	restarted := newAgentSettingsTestApp(&fakeAgentSettingsStore{})
	restartedConfig := restarted.ConfigStore.Config

	err := loadAgentAccessSettings(settingsStore.saved, restartedConfig)
	if err != nil {
		t.Fatalf("loadAgentAccessSettings: %v", err)
	}

	agentSettings := restartedConfig.AgentSettings

	if *agentSettings.UseAccess != model.AgentAccessSelected {
		t.Errorf("want selected users, got %q", *agentSettings.UseAccess)
	}

	if !slices.Equal(agentSettings.AllowedUserIDs, []string{"user-a", "user-b"}) {
		t.Errorf("want only the users who exist, got %v", agentSettings.AllowedUserIDs)
	}

	if *agentSettings.CreateAccess != model.AgentAccessEveryone {
		t.Errorf("want everyone may create, got %q", *agentSettings.CreateAccess)
	}
}

func TestAccessIsSavedWhenOnlyTheProviderComesFromTheEnvironment(t *testing.T) {
	settingsStore := &fakeAgentSettingsStore{}
	a := newAgentSettingsTestApp(settingsStore)
	a.ConfigStore.EnvLocked.AgentSwitch = true
	a.ConfigStore.EnvLocked.AgentProviders = true
	settings := validAgentAdminSettings()
	settings.Enabled = true
	settings.Providers = nil
	settings.UseAccess = model.AgentAccessEveryone

	appErr := a.UpdateAgentSettings(agentTestAdmin(), settings)
	if appErr != nil {
		t.Fatalf("UpdateAgentSettings: %v", appErr)
	}

	if _, saved := settingsStore.saved[agentSettingProviders]; saved {
		t.Error("want the providers from the environment left alone")
	}

	if _, saved := settingsStore.saved[agentSettingEnabled]; saved {
		t.Error("want the switch from the environment left alone")
	}

	config := a.ConfigStore.Config

	if len(config.AgentSettings.Providers) != 1 || *config.FeatureFlags.Agents {
		t.Errorf("want the environment's providers and switch kept, got %+v", config.AgentSettings.Providers)
	}

	if *config.AgentSettings.UseAccess != model.AgentAccessEveryone {
		t.Errorf("want everyone, got %q", *config.AgentSettings.UseAccess)
	}
}

func TestAccessFromTheEnvironmentIsNotOverwritten(t *testing.T) {
	settingsStore := &fakeAgentSettingsStore{}
	a := newAgentSettingsTestApp(settingsStore)
	a.ConfigStore.EnvLocked.AgentAccess = true
	settings := validAgentAdminSettings()
	settings.UseAccess = model.AgentAccessEveryone

	appErr := a.UpdateAgentSettings(agentTestAdmin(), settings)
	if appErr != nil {
		t.Fatalf("UpdateAgentSettings: %v", appErr)
	}

	if _, saved := settingsStore.saved[agentSettingUseAccess]; saved {
		t.Error("want the access from the environment left alone")
	}

	if *a.ConfigStore.Config.AgentSettings.UseAccess != model.AgentAccessAdmins {
		t.Errorf("want admins only kept, got %q", *a.ConfigStore.Config.AgentSettings.UseAccess)
	}

	if _, saved := settingsStore.saved[agentSettingProviders]; !saved {
		t.Error("want the providers saved")
	}
}

func TestAgentSettingsShowTheAllowedUsers(t *testing.T) {
	a := newAgentSettingsTestApp(&fakeAgentSettingsStore{})
	a.Store.User = &fakeAgentUserStore{activeIDs: []string{"user-a"}}
	a.ConfigStore.Config.AgentSettings.AllowedUserIDs = []string{"user-a", "deactivated"}

	settings, appErr := a.GetAgentSettings(agentTestAdmin())
	if appErr != nil {
		t.Fatalf("GetAgentSettings: %v", appErr)
	}

	if !slices.Equal(settings.AllowedUserIDs, []string{"user-a"}) {
		t.Errorf("want only active users, got %v", settings.AllowedUserIDs)
	}

	if len(settings.AllowedUsers) != 1 || settings.AllowedUsers[0].Name != "User user-a" {
		t.Errorf("want the allowed user's name, got %+v", settings.AllowedUsers)
	}
}

func TestUnknownAgentAccessIsRefused(t *testing.T) {
	a := newAgentSettingsTestApp(&fakeAgentSettingsStore{})

	useSettings := validAgentAdminSettings()
	useSettings.UseAccess = "nobody"

	appErr := a.UpdateAgentSettings(agentTestAdmin(), useSettings)
	if appErr == nil || appErr.Status != http.StatusBadRequest {
		t.Errorf("unknown use access: want 400, got %v", appErr)
	}

	createSettings := validAgentAdminSettings()
	createSettings.CreateAccess = model.AgentAccessSelected

	appErr = a.UpdateAgentSettings(agentTestAdmin(), createSettings)
	if appErr == nil || appErr.Status != http.StatusBadRequest {
		t.Errorf("selected create access: want 400, got %v", appErr)
	}
}

func TestClientConfigSaysWhatTheUserMayDoWithAgents(t *testing.T) {
	a := clientConfigApp(false)
	a.ConfigStore.Config.FeatureFlags.Agents = model.NewBool(true)
	setAgentAccess(a, model.AgentAccessEveryone, []string{}, model.AgentAccessAdmins)
	user := agentTestUser()

	clientConfig := a.GetClientConfig(&user)

	access, ok := clientConfig["AgentAccess"].(model.AgentAccess)
	if !ok {
		t.Fatalf("want AgentAccess in the client config, got %v", clientConfig["AgentAccess"])
	}

	if !access.CanUse || access.CanCreate {
		t.Errorf("want use without create, got %+v", access)
	}
}

func TestAgentLimitsNeedAdmin(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	input := validAgentInput()
	input.Limits = model.AgentLimits{MaxSteps: 5}

	_, appErr := a.CreateAgent(context.Background(), agentTestUser(), input)
	if appErr == nil || appErr.Status != http.StatusForbidden {
		t.Fatalf("want 403 for a user, got %v", appErr)
	}

	_, appErr = a.CreateAgent(context.Background(), agentTestAdmin(), input)
	if appErr != nil {
		t.Fatalf("want an admin to set limits, got %v", appErr)
	}
}

func TestUserCanEditAnAgentWithoutChangingItsLimits(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)

	agent := seedAgent(agentStore, "user-a", false)
	agent.Limits = model.AgentLimits{MaxSteps: 5}
	agentStore.agents[agent.ID] = agent

	input := validAgentInput()
	input.Name = "Renamed"
	input.Limits = agent.Limits

	_, appErr := a.UpdateAgent(context.Background(), agentTestUser(), agent.ID, input)
	if appErr != nil {
		t.Fatalf("want the same limits accepted, got %v", appErr)
	}

	input.Limits = model.AgentLimits{}

	_, appErr = a.UpdateAgent(context.Background(), agentTestUser(), agent.ID, input)
	if appErr == nil || appErr.Status != http.StatusForbidden {
		t.Fatalf("want 403 for changed limits, got %v", appErr)
	}
}

func TestAgentLimitsCanOnlyBeLower(t *testing.T) {
	cases := []struct {
		name    string
		limits  model.AgentLimits
		allowed bool
	}{
		{"none", model.AgentLimits{}, true},
		{"lower", model.AgentLimits{MaxSteps: 5, MaxTokens: 20000, TimeoutSeconds: 60}, true},
		{"same as for all agents", model.AgentLimits{MaxSteps: 25, MaxTokens: 500000, TimeoutSeconds: 600}, true},
		{"more steps", model.AgentLimits{MaxSteps: 26}, false},
		{"more tokens", model.AgentLimits{MaxTokens: 500001}, false},
		{"more time", model.AgentLimits{TimeoutSeconds: 601}, false},
		{"below the smallest", model.AgentLimits{TimeoutSeconds: 5}, false},
		{"negative", model.AgentLimits{MaxSteps: -1}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newAgentTestApp(true, newFakeAgentStore())
			input := validAgentInput()
			input.Limits = tc.limits

			_, appErr := a.CreateAgent(context.Background(), agentTestAdmin(), input)

			if tc.allowed && appErr != nil {
				t.Fatalf("want allowed, got %v", appErr)
			}

			if !tc.allowed && (appErr == nil || appErr.ID != "agents.invalid_agent_limits") {
				t.Fatalf("want agents.invalid_agent_limits, got %v", appErr)
			}
		})
	}
}

func TestAgentReplyLimitsUseTheLowerOfAgentAndAdmin(t *testing.T) {
	settings := model.AgentSettings{
		MaxStepsPerReply:    model.NewInt(25),
		MaxTokensPerReply:   model.NewInt(500000),
		ReplyTimeoutSeconds: model.NewInt(600),
	}

	own := model.AgentLimits{MaxSteps: 5, MaxTokens: 900000}

	limits := agentReplyLimits(settings, own)

	if limits.MaxSteps != 5 {
		t.Errorf("want the agent's 5 steps, got %d", limits.MaxSteps)
	}

	if limits.MaxTokens != 500000 {
		t.Errorf("want the admin's 500000 tokens, got %d", limits.MaxTokens)
	}

	if limits.Timeout != 600*time.Second {
		t.Errorf("want the admin's 600 seconds, got %v", limits.Timeout)
	}
}

func TestAgentReplyLimitsStayWithinTheAllowedRanges(t *testing.T) {
	settings := model.AgentSettings{
		MaxStepsPerReply:    model.NewInt(0),
		MaxTokensPerReply:   model.NewInt(99000000),
		ReplyTimeoutSeconds: model.NewInt(0),
	}

	limits := agentReplyLimits(settings, model.AgentLimits{})

	if limits.MaxSteps != agentStepsRange.min {
		t.Errorf("want %d steps, got %d", agentStepsRange.min, limits.MaxSteps)
	}

	if limits.MaxTokens != int64(agentTokensRange.max) {
		t.Errorf("want %d tokens, got %d", agentTokensRange.max, limits.MaxTokens)
	}

	if limits.Timeout != time.Duration(agentTimeoutRange.min)*time.Second {
		t.Errorf("want %d seconds, got %v", agentTimeoutRange.min, limits.Timeout)
	}
}

func TestAgentKeepsLimitsAboveLoweredAdminLimits(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)

	agent := seedAgent(agentStore, "user-a", false)
	agent.Limits = model.AgentLimits{MaxSteps: 20}
	agentStore.agents[agent.ID] = agent

	a.ConfigStore.Config.AgentSettings.MaxStepsPerReply = model.NewInt(10)

	input := validAgentInput()
	input.Name = "Renamed"
	input.Limits = agent.Limits

	_, appErr := a.UpdateAgent(context.Background(), agentTestUser(), agent.ID, input)
	if appErr != nil {
		t.Fatalf("want the agent saved with its old limits, got %v", appErr)
	}
}
