// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"net/http"
	"testing"

	"github.com/twigex/twigex/internal/agents"
	"github.com/twigex/twigex/model"
)

func TestEditingAMessageReplacesItAndWhatCameAfter(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	a.testAgentProvider = &agents.TestProvider{
		Replies: []agents.ProviderReply{
			{Text: "First answer", FinishReason: agents.FinishedAnswer},
			{Text: "Second answer", FinishReason: agents.FinishedAnswer},
			{Text: "Answer to the edit", FinishReason: agents.FinishedAnswer},
		},
	}

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")
	ctx := context.Background()

	first, appErr := a.SendAgentMessage(ctx, agentTestUser(), thread.ID, model.AgentMessageInput{Text: "Hello"})
	if appErr != nil {
		t.Fatalf("SendAgentMessage: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyReady)

	_, appErr = a.SendAgentMessage(ctx, agentTestUser(), thread.ID, model.AgentMessageInput{Text: "Second question"})
	if appErr != nil {
		t.Fatalf("SendAgentMessage: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyReady)

	_, appErr = a.EditAgentMessage(ctx, agentTestUser(), thread.ID, first.ID, model.AgentMessageInput{Text: "Hi"})
	if appErr != nil {
		t.Fatalf("EditAgentMessage: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyReady)

	messages, _ := agentStore.GetMessages(ctx, thread.ID)

	if len(messages) != 2 {
		t.Fatalf("want the edit and its answer only, got %+v", messages)
	}

	if messages[0].Text != "Hi" || messages[1].Text != "Answer to the edit" {
		t.Errorf("want the edited question answered again, got %q and %q", messages[0].Text, messages[1].Text)
	}
}

func TestEditingAnAgentMessageIsNotFound(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	a.testAgentProvider = &agents.TestProvider{
		Replies: []agents.ProviderReply{
			{Text: "Hello back", FinishReason: agents.FinishedAnswer},
		},
	}

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")
	ctx := context.Background()

	_, appErr := a.SendAgentMessage(ctx, agentTestUser(), thread.ID, model.AgentMessageInput{Text: "Hello"})
	if appErr != nil {
		t.Fatalf("SendAgentMessage: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyReady)

	messages, _ := agentStore.GetMessages(ctx, thread.ID)
	reply := messages[1]

	_, appErr = a.EditAgentMessage(ctx, agentTestUser(), thread.ID, reply.ID, model.AgentMessageInput{Text: "Changed"})
	if appErr == nil || appErr.ID != "agents.message_not_found" {
		t.Fatalf("want the agent's message refused, got %v", appErr)
	}
}

func TestEditingWhileTheAgentRepliesIsRefused(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	a.testAgentProvider = &agents.TestProvider{
		Replies: []agents.ProviderReply{
			{Text: "Hello back", FinishReason: agents.FinishedAnswer},
		},
	}

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")
	ctx := context.Background()

	first, appErr := a.SendAgentMessage(ctx, agentTestUser(), thread.ID, model.AgentMessageInput{Text: "Hello"})
	if appErr != nil {
		t.Fatalf("SendAgentMessage: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyReady)

	a.agentReplies.start(thread.ID, func() {})
	defer a.agentReplies.finish(thread.ID)

	_, appErr = a.EditAgentMessage(ctx, agentTestUser(), thread.ID, first.ID, model.AgentMessageInput{Text: "Hi"})
	if appErr == nil || appErr.Status != http.StatusConflict {
		t.Fatalf("want an edit refused while a reply runs, got %v", appErr)
	}

	messages, _ := agentStore.GetMessages(ctx, thread.ID)
	if len(messages) != 2 || messages[0].Text != "Hello" {
		t.Errorf("want the thread left as it was, got %+v", messages)
	}
}
