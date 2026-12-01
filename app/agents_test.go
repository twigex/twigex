// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"database/sql"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/twigex/twigex/config"
	"github.com/twigex/twigex/internal/agents"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/store"
)

type fakeAgentStore struct {
	store.AgentStore

	mu       sync.Mutex
	agents   map[string]model.Agent
	threads  map[string]model.AgentThread
	messages map[string][]model.AgentMessage
	statuses chan string
}

func newFakeAgentStore() *fakeAgentStore {
	return &fakeAgentStore{
		agents:   map[string]model.Agent{},
		threads:  map[string]model.AgentThread{},
		messages: map[string][]model.AgentMessage{},
		statuses: make(chan string, 20),
	}
}

func (f *fakeAgentStore) CreateAgent(_ context.Context, agent model.Agent) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.agents[agent.ID] = agent

	return nil
}

func (f *fakeAgentStore) UpdateAgent(_ context.Context, agent model.Agent) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.agents[agent.ID] = agent

	return nil
}

func (f *fakeAgentStore) GetAgent(_ context.Context, id string) (*model.Agent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	agent, found := f.agents[id]
	if !found {
		return nil, sql.ErrNoRows
	}

	return &agent, nil
}

func (f *fakeAgentStore) CreateThread(_ context.Context, thread model.AgentThread) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.threads[thread.ID] = thread

	return nil
}

func (f *fakeAgentStore) GetThread(_ context.Context, id string) (*model.AgentThread, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	thread, found := f.threads[id]
	if !found {
		return nil, sql.ErrNoRows
	}

	return &thread, nil
}

func (f *fakeAgentStore) SetThreadReplyStatus(_ context.Context, threadID string, status string, updatedAt int64) error {
	f.mu.Lock()
	thread := f.threads[threadID]
	thread.ReplyStatus = status
	thread.UpdatedAt = updatedAt
	f.threads[threadID] = thread
	f.mu.Unlock()

	f.statuses <- status

	return nil
}

func (f *fakeAgentStore) ChangeThreadReplyStatus(_ context.Context, threadID string, fromStatus string, toStatus string, updatedAt int64) (bool, error) {
	f.mu.Lock()
	thread := f.threads[threadID]
	if thread.ReplyStatus != fromStatus {
		f.mu.Unlock()
		return false, nil
	}

	thread.ReplyStatus = toStatus
	thread.UpdatedAt = updatedAt
	f.threads[threadID] = thread
	f.mu.Unlock()

	f.statuses <- toStatus

	return true, nil
}

func (f *fakeAgentStore) AddMessages(_ context.Context, messages []model.AgentMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, message := range messages {
		message.Position = len(f.messages[message.ThreadID])
		f.messages[message.ThreadID] = append(f.messages[message.ThreadID], message)
	}

	return nil
}

func (f *fakeAgentStore) GetMessages(_ context.Context, threadID string) ([]model.AgentMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	messages := append([]model.AgentMessage{}, f.messages[threadID]...)

	return messages, nil
}

func (f *fakeAgentStore) GetMessagePage(ctx context.Context, threadID string, _ int, _ int) ([]model.AgentMessage, error) {
	return f.GetMessages(ctx, threadID)
}

func (f *fakeAgentStore) waitForStatus(t *testing.T, want string) {
	t.Helper()

	timeout := time.After(5 * time.Second)

	for {
		select {
		case status := <-f.statuses:
			if status == want {
				return
			}

		case <-timeout:
			t.Fatalf("timed out waiting for reply status %s", want)
		}
	}
}

type blockingProvider struct{}

func (p blockingProvider) StreamReply(ctx context.Context, _ agents.ProviderRequest, _ func(text string)) (agents.ProviderReply, error) {
	<-ctx.Done()

	return agents.ProviderReply{}, ctx.Err()
}

func agentTestUser() model.User {
	return model.User{ID: "user-a", Role: model.SystemUserRoleId}
}

func agentTestAdmin() model.User {
	return model.User{ID: "admin", Role: model.SystemAdminRoleId}
}

func newAgentTestApp(enabled bool, agentStore *fakeAgentStore) *App {
	provider := model.AIProvider{
		ID:     "env",
		Name:   "OpenRouter",
		Kind:   "openrouter",
		APIKey: "secret",
		Models: []string{"allowed-model"},
	}

	agentSettings := model.AgentSettings{Providers: []model.AIProvider{provider}}
	agentSettings.SetDefaults()

	return &App{
		Store: store.Store{Agents: agentStore},
		ConfigStore: config.ConfigStore{
			Config: &model.ServerConfig{
				SqlSettings:   model.SqlSettings{QueryTimeout: model.NewInt(25)},
				FeatureFlags:  model.FeatureFlags{Agents: model.NewBool(enabled)},
				AgentSettings: agentSettings,
			},
		},
	}
}

func validAgentInput() model.AgentInput {
	return model.AgentInput{
		Name:       "Report writer",
		ProviderID: "env",
		Model:      "allowed-model",
	}
}

func seedAgent(agentStore *fakeAgentStore, createdBy string, isSystem bool) model.Agent {
	agent := model.Agent{
		ID:            model.NewID(),
		Name:          "Seeded agent",
		ProviderID:    "env",
		Model:         "allowed-model",
		ToolOverrides: map[string]bool{},
		IsSystem:      isSystem,
		CreatedBy:     createdBy,
	}

	agentStore.agents[agent.ID] = agent

	return agent
}

func seedThread(agentStore *fakeAgentStore, agentID string, userID string) model.AgentThread {
	thread := model.AgentThread{
		ID:          model.NewID(),
		AgentID:     agentID,
		UserID:      userID,
		Title:       "Seeded thread",
		ReplyStatus: model.AgentReplyReady,
	}

	agentStore.threads[thread.ID] = thread

	return thread
}

func TestAgentsDisabled(t *testing.T) {
	a := newAgentTestApp(false, newFakeAgentStore())

	_, appErr := a.CreateAgent(context.Background(), agentTestUser(), validAgentInput())
	if appErr == nil || appErr.Status != http.StatusNotFound {
		t.Fatalf("want 404, got %v", appErr)
	}
}

func TestCreateSystemAgentNeedsAdmin(t *testing.T) {
	a := newAgentTestApp(true, newFakeAgentStore())
	input := validAgentInput()
	input.IsSystem = true

	_, appErr := a.CreateAgent(context.Background(), agentTestUser(), input)
	if appErr == nil || appErr.Status != http.StatusForbidden {
		t.Fatalf("want 403, got %v", appErr)
	}

	_, appErr = a.CreateAgent(context.Background(), agentTestAdmin(), input)
	if appErr != nil {
		t.Fatalf("want an admin to create a system agent, got %v", appErr)
	}
}

func TestCreateAgentRejectsModelNotAllowed(t *testing.T) {
	cases := []struct {
		name       string
		providerID string
		modelName  string
	}{
		{"unknown provider", "other", "allowed-model"},
		{"model not on the list", "env", "expensive-model"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := newAgentTestApp(true, newFakeAgentStore())
			input := validAgentInput()
			input.ProviderID = tc.providerID
			input.Model = tc.modelName

			_, appErr := a.CreateAgent(context.Background(), agentTestUser(), input)
			if appErr == nil || appErr.Status != http.StatusBadRequest {
				t.Fatalf("want 400, got %v", appErr)
			}
		})
	}
}

func TestCreateAgentRejectsUnknownTool(t *testing.T) {
	a := newAgentTestApp(true, newFakeAgentStore())
	input := validAgentInput()
	input.ToolOverrides = map[string]bool{"delete_everything": true}

	_, appErr := a.CreateAgent(context.Background(), agentTestUser(), input)
	if appErr == nil || appErr.Status != http.StatusBadRequest {
		t.Fatalf("want 400, got %v", appErr)
	}
}

func TestUpdateSomeoneElsesAgentIsNotFound(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	agent := seedAgent(agentStore, "user-b", false)

	_, appErr := a.UpdateAgent(context.Background(), agentTestUser(), agent.ID, validAgentInput())
	if appErr == nil || appErr.Status != http.StatusNotFound {
		t.Fatalf("want 404, got %v", appErr)
	}
}

func TestUpdateSystemAgentNeedsAdmin(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	agent := seedAgent(agentStore, "admin", true)

	_, appErr := a.UpdateAgent(context.Background(), agentTestUser(), agent.ID, validAgentInput())
	if appErr == nil || appErr.Status != http.StatusForbidden {
		t.Fatalf("want 403, got %v", appErr)
	}
}

func TestReadSomeoneElsesThreadIsNotFound(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-b")

	_, appErr := a.GetAgentThreadMessages(context.Background(), agentTestUser(), thread.ID, 0)
	if appErr == nil || appErr.Status != http.StatusNotFound {
		t.Fatalf("want 404, got %v", appErr)
	}
}

func TestSendAgentMessageSavesTheReply(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	a.testAgentProvider = &agents.TestProvider{
		Replies: []agents.ProviderReply{
			{
				Text:         "Hello back",
				FinishReason: agents.FinishedAnswer,
				TokenUsage:   agents.TokenUsage{InputTokens: 12, OutputTokens: 3},
			},
		},
	}

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")

	_, appErr := a.SendAgentMessage(context.Background(), agentTestUser(), thread.ID, model.AgentMessageInput{Text: "Hello"})
	if appErr != nil {
		t.Fatalf("SendAgentMessage: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyReady)

	result, appErr := a.GetAgentThreadMessages(context.Background(), agentTestUser(), thread.ID, 0)
	if appErr != nil {
		t.Fatalf("GetAgentThreadMessages: %v", appErr)
	}

	if len(result.Messages) != 2 {
		t.Fatalf("want 2 messages, got %d", len(result.Messages))
	}

	reply := result.Messages[1]
	if reply.Role != model.AgentRoleAgent || reply.Text != "Hello back" {
		t.Errorf("unexpected reply: %+v", reply)
	}

	if reply.InputTokens != 12 || reply.OutputTokens != 3 {
		t.Errorf("want tokens 12/3, got %d/%d", reply.InputTokens, reply.OutputTokens)
	}
}

func TestSendAgentMessageWhileReplyingIsRefused(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")

	a.agentReplies.start(thread.ID, func() {})

	_, appErr := a.SendAgentMessage(context.Background(), agentTestUser(), thread.ID, model.AgentMessageInput{Text: "Hello"})
	if appErr == nil || appErr.Status != http.StatusConflict {
		t.Fatalf("want 409, got %v", appErr)
	}
}

func TestSendAgentMessageToDeletedAgentIsRefused(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	agent := seedAgent(agentStore, "user-a", false)
	agent.DeletedAt = 100
	agentStore.agents[agent.ID] = agent
	thread := seedThread(agentStore, agent.ID, "user-a")

	_, appErr := a.SendAgentMessage(context.Background(), agentTestUser(), thread.ID, model.AgentMessageInput{Text: "Hello"})
	if appErr == nil || appErr.Status != http.StatusConflict {
		t.Fatalf("want 409, got %v", appErr)
	}
}

func TestStopAgentReply(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	a.testAgentProvider = blockingProvider{}
	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")

	_, appErr := a.SendAgentMessage(context.Background(), agentTestUser(), thread.ID, model.AgentMessageInput{Text: "Hello"})
	if appErr != nil {
		t.Fatalf("SendAgentMessage: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyWriting)

	appErr = a.StopAgentReply(context.Background(), agentTestUser(), thread.ID)
	if appErr != nil {
		t.Fatalf("StopAgentReply: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyStopped)
}

func TestAgentProviderChoicesHideKeys(t *testing.T) {
	a := newAgentTestApp(true, newFakeAgentStore())

	choices, appErr := a.GetAgentProviderChoices(agentTestUser())
	if appErr != nil {
		t.Fatalf("GetAgentProviderChoices: %v", appErr)
	}

	if len(choices) != 1 || choices[0].ID != "env" || len(choices[0].Models) != 1 {
		t.Errorf("unexpected choices: %+v", choices)
	}
}
