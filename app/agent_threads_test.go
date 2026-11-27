// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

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

func TestLongHistoryIsTrimmedBeforeItIsSent(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	a.ConfigStore.Config.AgentSettings.MaxTokensPerReply = model.NewInt(400)

	provider := &agents.TestProvider{Replies: []agents.ProviderReply{answerReply("Done")}}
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

	sent := provider.Requests[0]

	if len(sent.Messages) != 1 || sent.Messages[0].Text != "New question" {
		t.Errorf("want only the new question sent, got %+v", sent.Messages)
	}

	if !strings.Contains(sent.Instructions, agentHistoryTrimmedNote) {
		t.Errorf("want the model told that older messages were left out, got %q", sent.Instructions)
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

func TestReplyFailureNamesTheProviderProblem(t *testing.T) {
	err := &agents.ProviderError{Problem: agents.ProblemKey, Err: errors.New("401 Unauthorized")}

	status, reason := (&App{}).agentReplyFailure(context.Background(), err)

	if status != model.AgentReplyFailed || reason != "provider_key" {
		t.Errorf("want failed/provider_key, got %s/%s", status, reason)
	}
}
