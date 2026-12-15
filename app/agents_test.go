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

	failAgentMessages bool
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

func (f *fakeAgentStore) DeleteAgent(_ context.Context, id string, deletedAt int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	agent := f.agents[id]
	agent.DeletedAt = deletedAt
	f.agents[id] = agent

	return nil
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
	thread.FailureReason = ""
	thread.UpdatedAt = updatedAt
	f.threads[threadID] = thread
	f.mu.Unlock()

	f.statuses <- status

	return nil
}

func (f *fakeAgentStore) EndThreadReply(_ context.Context, threadID string, status string, reason string, updatedAt int64) error {
	f.mu.Lock()
	thread := f.threads[threadID]
	thread.ReplyStatus = status
	thread.FailureReason = reason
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
	thread.FailureReason = ""
	thread.UpdatedAt = updatedAt
	f.threads[threadID] = thread
	f.mu.Unlock()

	f.statuses <- toStatus

	return true, nil
}

func (f *fakeAgentStore) SetThreadArchivedAt(_ context.Context, threadID string, archivedAt int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	thread := f.threads[threadID]
	thread.ArchivedAt = archivedAt
	f.threads[threadID] = thread

	return nil
}

func (f *fakeAgentStore) RenameThread(_ context.Context, threadID string, title string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	thread := f.threads[threadID]
	thread.Title = title
	f.threads[threadID] = thread

	return nil
}

func (f *fakeAgentStore) DeleteThread(_ context.Context, threadID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	delete(f.threads, threadID)
	delete(f.messages, threadID)

	return nil
}

func (f *fakeAgentStore) AddMessages(_ context.Context, messages []model.AgentMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	for _, message := range messages {
		if f.failAgentMessages && message.Role == model.AgentRoleAgent {
			return errors.New("the test store refuses agent messages")
		}
	}

	for _, message := range messages {
		message.Position = len(f.messages[message.ThreadID])
		f.messages[message.ThreadID] = append(f.messages[message.ThreadID], message)
	}

	return nil
}

func (f *fakeAgentStore) ReplaceMessagesFrom(_ context.Context, threadID string, fromMessageID string, messages []model.AgentMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	fromPosition := slices.IndexFunc(f.messages[threadID], func(message model.AgentMessage) bool {
		return message.ID == fromMessageID && message.Role == model.AgentRoleUser
	})
	if fromPosition == -1 {
		return model.ErrAgentMessageGone
	}

	kept := append([]model.AgentMessage{}, f.messages[threadID][:fromPosition]...)

	for _, message := range messages {
		message.Position = len(kept)
		kept = append(kept, message)
	}

	f.messages[threadID] = kept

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

func (f *fakeAgentStore) GetMessagesAfter(ctx context.Context, threadID string, afterPosition int) ([]model.AgentMessage, error) {
	messages, _ := f.GetMessages(ctx, threadID)

	after := []model.AgentMessage{}
	for _, message := range messages {
		if message.Position > afterPosition {
			after = append(after, message)
		}
	}

	return after, nil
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

	agentSettings := model.AgentSettings{
		Providers:    []model.AIProvider{provider},
		UseAccess:    model.NewString(model.AgentAccessEveryone),
		CreateAccess: model.NewString(model.AgentAccessEveryone),
	}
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

func TestAgentReplyThatCannotBeSavedFails(t *testing.T) {
	agentStore := newFakeAgentStore()
	agentStore.failAgentMessages = true

	a := newAgentTestApp(true, agentStore)
	a.testAgentProvider = &agents.TestProvider{
		Replies: []agents.ProviderReply{
			{Text: "Hello back", FinishReason: agents.FinishedAnswer},
		},
	}

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")

	_, appErr := a.SendAgentMessage(context.Background(), agentTestUser(), thread.ID, model.AgentMessageInput{Text: "Hello"})
	if appErr != nil {
		t.Fatalf("SendAgentMessage: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyFailed)

	agentStore.mu.Lock()
	reason := agentStore.threads[thread.ID].FailureReason
	agentStore.mu.Unlock()

	if reason != "error" {
		t.Errorf("want the failure reason kept, got %q", reason)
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

func TestAgentWhoseModelWasRemovedIsListedAsUnavailable(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)

	working := seedAgent(agentStore, "admin", true)

	removed := seedAgent(agentStore, "admin", true)
	removed.Model = "removed-model"
	agentStore.agents[removed.ID] = removed

	listed, appErr := a.GetAgents(context.Background(), agentTestUser())
	if appErr != nil {
		t.Fatalf("GetAgents: %v", appErr)
	}

	available := map[string]bool{}
	providerNames := map[string]string{}

	for _, agent := range listed {
		available[agent.ID] = agent.Available
		providerNames[agent.ID] = agent.ProviderName
	}

	if providerNames[working.ID] != "OpenRouter" {
		t.Errorf("want the provider name OpenRouter, got %q", providerNames[working.ID])
	}

	if !available[working.ID] {
		t.Error("want the working agent available")
	}

	if available[removed.ID] {
		t.Error("want the agent with a removed model unavailable")
	}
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

func TestRenamingAThreadSavesTheTrimmedTitle(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, agentTestUser().ID)

	renamed, appErr := a.RenameAgentThread(context.Background(), agentTestUser(), thread.ID, "  Weekly report  ")
	if appErr != nil {
		t.Fatalf("RenameAgentThread: %v", appErr)
	}

	if renamed.Title != "Weekly report" || agentStore.threads[thread.ID].Title != "Weekly report" {
		t.Errorf("want the trimmed title saved and returned, got %q and %q", renamed.Title, agentStore.threads[thread.ID].Title)
	}
}

func TestAThreadTitleMustNotBeEmptyOrTooLong(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, agentTestUser().ID)

	for _, title := range []string{"   ", strings.Repeat("a", 256)} {
		_, appErr := a.RenameAgentThread(context.Background(), agentTestUser(), thread.ID, title)
		if appErr == nil || appErr.ID != "agents.invalid_thread_title" {
			t.Errorf("want a title of %d characters refused, got %v", len(title), appErr)
		}
	}

	if agentStore.threads[thread.ID].Title != "Seeded thread" {
		t.Errorf("want the title unchanged, got %q", agentStore.threads[thread.ID].Title)
	}
}

func TestOnlyTheOwnerCanRenameAThread(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "someone-else")

	_, appErr := a.RenameAgentThread(context.Background(), agentTestUser(), thread.ID, "Mine now")
	if appErr == nil || appErr.ID != "agents.thread_not_found" {
		t.Errorf("want another user's thread not found, got %v", appErr)
	}
}

func TestArchivingAThreadCanBeUndone(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, agentTestUser().ID)

	archived, appErr := a.ArchiveAgentThread(context.Background(), agentTestUser(), thread.ID)
	if appErr != nil {
		t.Fatalf("ArchiveAgentThread: %v", appErr)
	}

	if archived.ArchivedAt == 0 || agentStore.threads[thread.ID].ArchivedAt == 0 {
		t.Errorf("want the thread archived, got %d", agentStore.threads[thread.ID].ArchivedAt)
	}

	unarchived, appErr := a.UnarchiveAgentThread(context.Background(), agentTestUser(), thread.ID)
	if appErr != nil {
		t.Fatalf("UnarchiveAgentThread: %v", appErr)
	}

	if unarchived.ArchivedAt != 0 || agentStore.threads[thread.ID].ArchivedAt != 0 {
		t.Errorf("want the thread back in use, got %d", agentStore.threads[thread.ID].ArchivedAt)
	}
}

func TestAnArchivedThreadTakesNoMessagesOrDecisions(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, agentTestUser().ID)
	thread.ReplyStatus = model.AgentReplyNeedsApproval
	thread.ArchivedAt = 100
	agentStore.threads[thread.ID] = thread

	_, appErr := a.SendAgentMessage(context.Background(), agentTestUser(), thread.ID, model.AgentMessageInput{Text: "Hello"})
	if appErr == nil || appErr.ID != "agents.thread_archived" {
		t.Errorf("want a message to an archived thread refused, got %v", appErr)
	}

	appErr = a.ApproveAgentToolCall(context.Background(), agentTestUser(), thread.ID, "call-1")
	if appErr == nil || appErr.ID != "agents.thread_archived" {
		t.Errorf("want a decision in an archived thread refused, got %v", appErr)
	}
}

func TestAThreadIsNotArchivedWhileTheAgentWrites(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, agentTestUser().ID)

	a.agentReplies.start(thread.ID, func() {})
	defer a.agentReplies.finish(thread.ID)

	_, appErr := a.ArchiveAgentThread(context.Background(), agentTestUser(), thread.ID)
	if appErr == nil || appErr.ID != "agents.reply_in_progress" {
		t.Errorf("want archiving refused while a reply runs, got %v", appErr)
	}

	if agentStore.threads[thread.ID].ArchivedAt != 0 {
		t.Errorf("want the thread left in use")
	}
}

func TestInstructionsAreLimitedByBytesToo(t *testing.T) {
	a := newAgentTestApp(true, newFakeAgentStore())

	input := validAgentInput()
	input.Instructions = strings.Repeat("😀", 17000)

	appErr := a.validateAgentInput(input)
	if appErr == nil || appErr.ID != "agents.instructions_too_long" {
		t.Errorf("want instructions over the column's bytes refused, got %v", appErr)
	}
}

func TestAShutdownIsRecordedAsInterrupted(t *testing.T) {
	lifetime, shutDown := context.WithCancel(context.Background())
	a := &App{ctx: lifetime}

	replyCtx, stop := context.WithCancel(lifetime)
	defer stop()

	shutDown()

	status, _ := a.agentReplyFailure(replyCtx, replyCtx.Err())
	if status != model.AgentReplyInterrupted {
		t.Errorf("want a shutdown recorded as interrupted, got %s", status)
	}

	stopped := &App{ctx: context.Background()}
	userCtx, userStop := context.WithCancel(context.Background())
	userStop()

	status, reason := stopped.agentReplyFailure(userCtx, userCtx.Err())
	if status != model.AgentReplyStopped || reason != "stopped" {
		t.Errorf("want the user's Stop recorded as stopped, got %s/%s", status, reason)
	}
}
