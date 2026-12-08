// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/twigex/twigex/internal/agents"
	"github.com/twigex/twigex/model"
)

func TestDeleteAgentThreadRemovesItsMessages(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")

	agentStore.messages[thread.ID] = []model.AgentMessage{{ID: "m1", ThreadID: thread.ID, Role: model.AgentRoleUser, Text: "Hello"}}

	appErr := a.DeleteAgentThread(context.Background(), agentTestUser(), thread.ID)
	if appErr != nil {
		t.Fatalf("DeleteAgentThread: %v", appErr)
	}

	_, found := agentStore.threads[thread.ID]
	if found {
		t.Errorf("want the thread deleted")
	}

	_, found = agentStore.messages[thread.ID]
	if found {
		t.Errorf("want the messages deleted")
	}

	if a.agentReplies.stop(thread.ID) {
		t.Errorf("want the thread released after deleting")
	}
}

func TestThreadWhoseReplyCannotStartIsNotKept(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)

	agent := seedAgent(agentStore, "admin", true)
	agent.Model = "removed-model"
	agentStore.agents[agent.ID] = agent

	input := model.AgentThreadInput{AgentID: agent.ID, Text: "Hello"}

	_, appErr := a.CreateAgentThread(context.Background(), agentTestUser(), input)
	if appErr == nil || appErr.Status != http.StatusConflict {
		t.Fatalf("want 409, got %v", appErr)
	}

	if len(agentStore.threads) != 0 {
		t.Errorf("want no thread kept, got %d", len(agentStore.threads))
	}
}

func TestDeleteSomeoneElsesThreadIsNotFound(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-b")

	appErr := a.DeleteAgentThread(context.Background(), agentTestUser(), thread.ID)
	if appErr == nil || appErr.Status != http.StatusNotFound {
		t.Fatalf("want 404, got %v", appErr)
	}

	_, found := agentStore.threads[thread.ID]
	if !found {
		t.Errorf("want the thread kept")
	}
}

func TestDeleteAgentThreadWhileReplyingIsRefused(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")

	a.agentReplies.start(thread.ID, func() {})

	appErr := a.DeleteAgentThread(context.Background(), agentTestUser(), thread.ID)
	if appErr == nil || appErr.Status != http.StatusConflict {
		t.Fatalf("want 409, got %v", appErr)
	}

	_, found := agentStore.threads[thread.ID]
	if !found {
		t.Errorf("want the thread kept")
	}
}

func TestLongHistoryIsSummarizedBeforeItIsSent(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	a.ConfigStore.Config.AgentSettings.MaxTokensPerReply = model.NewInt(400)

	provider := &agents.TestProvider{Replies: []agents.ProviderReply{answerReply("An old question was answered."), answerReply("Done")}}
	a.testAgentProvider = provider

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")

	agentStore.messages[thread.ID] = []model.AgentMessage{
		{ID: "m1", ThreadID: thread.ID, Role: model.AgentRoleUser, Text: "Old question"},
		{ID: "m2", ThreadID: thread.ID, Role: model.AgentRoleAgent, Text: strings.Repeat("x", 1000)},
	}

	_, appErr := a.SendAgentMessage(context.Background(), agentTestUser(), thread.ID, model.AgentMessageInput{Text: "New question"})
	if appErr != nil {
		t.Fatalf("SendAgentMessage: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyReady)

	sent := provider.Requests[1]

	if len(sent.Messages) != 1 || !strings.Contains(sent.Messages[0].Text, "New question") {
		t.Errorf("want only the new question sent, got %+v", sent.Messages)
	}

	if !strings.Contains(sent.Messages[0].Text, "An old question was answered.") {
		t.Errorf("want the summary of the older messages sent with the question, got %q", sent.Messages[0].Text)
	}
}

func TestShortHistoryIsSentWhole(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)

	provider := &agents.TestProvider{Replies: []agents.ProviderReply{answerReply("Done")}}
	a.testAgentProvider = provider

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")

	agentStore.messages[thread.ID] = []model.AgentMessage{
		{ID: "m1", ThreadID: thread.ID, Role: model.AgentRoleUser, Text: "Old question"},
		{ID: "m2", ThreadID: thread.ID, Role: model.AgentRoleAgent, Text: "Old answer"},
	}

	_, appErr := a.SendAgentMessage(context.Background(), agentTestUser(), thread.ID, model.AgentMessageInput{Text: "New question"})
	if appErr != nil {
		t.Fatalf("SendAgentMessage: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyReady)

	sent := provider.Requests[0]

	if len(sent.Messages) != 3 {
		t.Errorf("want all 3 messages sent, got %+v", sent.Messages)
	}

	if strings.Contains(sent.Instructions, agentHistoryTrimmedNote) {
		t.Errorf("want no note when nothing was left out")
	}
}

func TestTheCurrentTimeGoesOnTheNewestMessageOnly(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)

	provider := &agents.TestProvider{Replies: []agents.ProviderReply{answerReply("Done")}}
	a.testAgentProvider = provider

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")

	agentStore.messages[thread.ID] = []model.AgentMessage{
		{ID: "m1", ThreadID: thread.ID, Role: model.AgentRoleUser, Text: "Old question"},
		{ID: "m2", ThreadID: thread.ID, Role: model.AgentRoleAgent, Text: "Old answer"},
	}

	_, appErr := a.SendAgentMessage(context.Background(), agentTestUser(), thread.ID, model.AgentMessageInput{Text: "New question"})
	if appErr != nil {
		t.Fatalf("SendAgentMessage: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyReady)

	sent := provider.Requests[0]
	timeNoteStart := "The current date and time for the user is"

	if strings.Contains(sent.Instructions, timeNoteStart) {
		t.Errorf("want the time kept out of the instructions, got %q", sent.Instructions)
	}

	if sent.Messages[0].Text != "Old question" {
		t.Errorf("want older messages sent unchanged, got %q", sent.Messages[0].Text)
	}

	newest := sent.Messages[2].Text
	if !strings.HasPrefix(newest, "New question\n\n"+timeNoteStart) {
		t.Errorf("want the time on the newest message, got %q", newest)
	}

	for _, message := range agentStore.messages[thread.ID] {
		if strings.Contains(message.Text, timeNoteStart) {
			t.Errorf("want the time note never saved, got %q", message.Text)
		}
	}

	if sent.CacheKey != thread.ID {
		t.Errorf("want the thread as cache key, got %q", sent.CacheKey)
	}
}

func TestTheHistoryFitsInHalfOfWhatTheModelCanRead(t *testing.T) {
	limits := agents.Limits{MaxTokens: 500000}
	instructions := strings.Repeat("i", 4000)

	if agentHistoryTokens(limits, 8192, instructions, nil) != 4096-1000 {
		t.Errorf("want half of 8192 less the instructions, got %d", agentHistoryTokens(limits, 8192, instructions, nil))
	}

	longInstructions := strings.Repeat("i", 8000)
	if agentHistoryTokens(limits, 2048, longInstructions, nil) != 0 {
		t.Errorf("want no room for history, got %d", agentHistoryTokens(limits, 2048, longInstructions, nil))
	}

	smallReplyBudget := agents.Limits{MaxTokens: 40000}
	if agentHistoryTokens(smallReplyBudget, 128000, "", nil) != 10000 {
		t.Errorf("want a quarter of the reply's tokens, got %d", agentHistoryTokens(smallReplyBudget, 128000, "", nil))
	}
}

func TestTheContextSizeComesFromTheAdminThenTheProviderThenADefault(t *testing.T) {
	a := newAgentTestApp(true, newFakeAgentStore())
	a.testAgentProvider = &agents.TestProvider{}
	ctx := context.Background()

	set := model.AIProvider{Kind: agents.ProviderKindOpenAICompatible, ModelContextTokens: map[string]int{"llama": 65536}}
	a.testAgentContextTokens = 8192

	if a.agentContextTokens(ctx, set, "llama") != 65536 {
		t.Errorf("want the size the admin set for the model, got %d", a.agentContextTokens(ctx, set, "llama"))
	}

	// A size out of range, as the environment can give, is not used.
	tooSmall := model.AIProvider{Kind: agents.ProviderKindOpenAICompatible, ModelContextTokens: map[string]int{"llama": 100}}
	if a.agentContextTokens(ctx, tooSmall, "llama") != 8192 {
		t.Errorf("want the reported size instead of 100, got %d", a.agentContextTokens(ctx, tooSmall, "llama"))
	}

	// Another model of the same provider keeps its own size.
	if a.agentContextTokens(ctx, set, "qwen") != 8192 {
		t.Errorf("want the size the other model reports, got %d", a.agentContextTokens(ctx, set, "qwen"))
	}

	local := model.AIProvider{Kind: agents.ProviderKindOpenAICompatible}
	if a.agentContextTokens(ctx, local, "llama") != 8192 {
		t.Errorf("want the size the provider reports, got %d", a.agentContextTokens(ctx, local, "llama"))
	}

	a.testAgentContextTokens = 0

	if a.agentContextTokens(ctx, local, "llama") != agentLocalContextTokens {
		t.Errorf("want the local default, got %d", a.agentContextTokens(ctx, local, "llama"))
	}

	cloud := model.AIProvider{Kind: agents.ProviderKindOpenAI}
	if a.agentContextTokens(ctx, cloud, "gpt") != agentCloudContextTokens {
		t.Errorf("want the cloud default, got %d", a.agentContextTokens(ctx, cloud, "gpt"))
	}
}

func TestAReportedContextSizeIsRememberedBriefly(t *testing.T) {
	asked := 0

	handler := func(w http.ResponseWriter, r *http.Request) {
		asked++

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"object":"list","data":[{"id":"llama","object":"model","context_length":16384}]}`))
	}

	server := httptest.NewServer(http.HandlerFunc(handler))
	t.Cleanup(server.Close)

	a := newAgentTestApp(true, newFakeAgentStore())
	local := model.AIProvider{ID: "local", Kind: agents.ProviderKindOpenAICompatible, BaseURL: server.URL + "/v1"}

	for range 3 {
		tokens := a.agentContextTokens(context.Background(), local, "llama")
		if tokens != 16384 {
			t.Fatalf("want the size the server runs with, got %d", tokens)
		}
	}

	if asked != 1 {
		t.Errorf("want the server asked once while the answer is fresh, asked %d times", asked)
	}

	key := agentContextSizeKey(local, "llama")
	_, stillFresh := a.agentContextSizes.get(key, time.Now().Add(agentLocalContextKeep+time.Second))

	if stillFresh {
		t.Error("want a local server's answer forgotten after a short while")
	}
}

func TestAFailedContextSizeLookupIsNotRetriedSoon(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	serverURL := server.URL
	server.Close()

	a := newAgentTestApp(true, newFakeAgentStore())
	local := model.AIProvider{ID: "local", Kind: agents.ProviderKindOpenAICompatible, BaseURL: serverURL + "/v1"}

	tokens := a.agentContextTokens(context.Background(), local, "llama")
	if tokens != agentLocalContextTokens {
		t.Fatalf("want the local default, got %d", tokens)
	}

	key := agentContextSizeKey(local, "llama")
	_, stillKept := a.agentContextSizes.get(key, time.Now().Add(agentLocalContextKeep+time.Second))

	if !stillKept {
		t.Error("want a failed lookup kept longer than a local server's answer")
	}
}

func TestOldLongToolResultsAreSentAsANote(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)

	provider := &agents.TestProvider{Replies: []agents.ProviderReply{answerReply("Done")}}
	a.testAgentProvider = provider

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")

	agentStore.messages[thread.ID] = []model.AgentMessage{
		{ID: "m1", ThreadID: thread.ID, Role: model.AgentRoleUser, Text: "Old question"},
		{ID: "m2", ThreadID: thread.ID, Role: model.AgentRoleAgent, ToolCalls: []model.AgentToolCall{{ID: "call-1", ToolName: "query_dataset", InputJSON: "{}"}}},
		{ID: "m3", ThreadID: thread.ID, Role: model.AgentRoleToolResult, ToolCallID: "call-1", Text: strings.Repeat("r", 5000)},
		{ID: "m4", ThreadID: thread.ID, Role: model.AgentRoleAgent, Text: "Old answer"},
	}

	_, appErr := a.SendAgentMessage(context.Background(), agentTestUser(), thread.ID, model.AgentMessageInput{Text: "New question"})
	if appErr != nil {
		t.Fatalf("SendAgentMessage: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyReady)

	sentResult := provider.Requests[0].Messages[2].Text
	if !strings.HasPrefix(sentResult, "[The query_dataset result") {
		t.Errorf("want the old result sent as a note, got %d characters", len(sentResult))
	}

	if len(agentStore.messages[thread.ID][2].Text) != 5000 {
		t.Error("want the saved result kept whole")
	}
}

func TestReplyFailureNamesTheProviderProblem(t *testing.T) {
	err := &agents.ProviderError{Problem: agents.ProblemKey, Err: errors.New("401 Unauthorized")}

	status, reason := (&App{}).agentReplyFailure(context.Background(), err)

	if status != model.AgentReplyFailed || reason != "provider_key" {
		t.Errorf("want failed/provider_key, got %s/%s", status, reason)
	}
}

func TestReplyStoppedForAFullContextSaysTheConversationIsTooLong(t *testing.T) {
	status, reason := (&App{}).agentReplyFailure(context.Background(), agents.ErrContextFull)

	if status != model.AgentReplyFailed || reason != "provider_too_long" {
		t.Errorf("want failed/provider_too_long, got %s/%s", status, reason)
	}
}
