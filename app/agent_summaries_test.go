// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/twigex/twigex/internal/agents"
	"github.com/twigex/twigex/model"
)

func longThread(threadID string, turns int) []model.AgentMessage {
	messages := []model.AgentMessage{}

	for turn := range turns {
		question := model.AgentMessage{
			ID:       model.NewID(),
			ThreadID: threadID,
			Role:     model.AgentRoleUser,
			Text:     fmt.Sprintf("Question %d %s", turn, strings.Repeat("q", 500)),
		}

		reply := model.AgentMessage{
			ID:       model.NewID(),
			ThreadID: threadID,
			Role:     model.AgentRoleAgent,
			Text:     fmt.Sprintf("Answer %d %s", turn, strings.Repeat("a", 1500)),
		}

		messages = append(messages, question, reply)
	}

	for position := range messages {
		messages[position].Position = position
	}

	return messages
}

func savedRoles(agentStore *fakeAgentStore, threadID string) []string {
	roles := []string{}

	for _, message := range agentStore.messages[threadID] {
		roles = append(roles, message.Role)
	}

	return roles
}

func TestAReplySummarizesTheOlderTurnsWhenTheyNoLongerFit(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	a.testAgentContextTokens = 8000

	provider := &agents.TestProvider{Replies: []agents.ProviderReply{answerReply("They asked about tasks."), answerReply("Done")}}
	a.testAgentProvider = provider

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")
	agentStore.messages[thread.ID] = longThread(thread.ID, 10)

	_, appErr := a.SendAgentMessage(context.Background(), agentTestUser(), thread.ID, model.AgentMessageInput{Text: "New question"})
	if appErr != nil {
		t.Fatalf("SendAgentMessage: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyReady)

	if len(provider.Requests) != 2 {
		t.Fatalf("want a summary and then the reply, got %d requests", len(provider.Requests))
	}

	summaryRequest := provider.Requests[0]
	if len(summaryRequest.Tools) != 0 || !strings.Contains(summaryRequest.Messages[0].Text, "Question 9") {
		t.Errorf("want the older turns sent to be summarized without tools")
	}

	reply := provider.Requests[1]
	if strings.Contains(reply.Instructions, "They asked about tasks.") {
		t.Error("want the summary kept out of the instructions, as it was written from messages anyone could have written")
	}

	if strings.Contains(reply.Instructions, agentHistoryTrimmedNote) {
		t.Error("want nothing left out once the older turns are summarized")
	}

	if len(reply.Messages) != 1 || !strings.Contains(reply.Messages[0].Text, "New question") {
		t.Fatalf("want only the new question sent, got %d messages", len(reply.Messages))
	}

	firstMessage := reply.Messages[0].Text
	if !strings.HasPrefix(firstMessage, agentSummaryHeading) || !strings.Contains(firstMessage, "They asked about tasks.") {
		t.Errorf("want the summary before the question, got %q", firstMessage)
	}

	roles := savedRoles(agentStore, thread.ID)
	want := []string{model.AgentRoleUser, model.AgentRoleSummary, model.AgentRoleAgent}

	if strings.Join(roles[len(roles)-3:], " ") != strings.Join(want, " ") {
		t.Errorf("want the summary saved between the question and its answer, got %v", roles[len(roles)-3:])
	}
}

// failingFirstProvider fails its first request, as a summary can.
type failingFirstProvider struct {
	agents.TestProvider
}

func (p *failingFirstProvider) StreamReply(ctx context.Context, request agents.ProviderRequest, onText func(text string)) (agents.ProviderReply, error) {
	if len(p.Requests) == 0 {
		p.Requests = append(p.Requests, request)

		return agents.ProviderReply{}, errors.New("the summary failed")
	}

	return p.TestProvider.StreamReply(ctx, request, onText)
}

func TestAReplyCarriesOnWhenTheSummaryFails(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	a.testAgentContextTokens = 8000

	provider := &failingFirstProvider{agents.TestProvider{Replies: []agents.ProviderReply{{}, answerReply("Done")}}}
	a.testAgentProvider = provider

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")
	agentStore.messages[thread.ID] = longThread(thread.ID, 10)

	_, appErr := a.SendAgentMessage(context.Background(), agentTestUser(), thread.ID, model.AgentMessageInput{Text: "New question"})
	if appErr != nil {
		t.Fatalf("SendAgentMessage: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyReady)

	reply := provider.Requests[1]
	if !strings.Contains(reply.Instructions, agentHistoryTrimmedNote) {
		t.Error("want the older turns left out as before when they could not be summarized")
	}

	for _, role := range savedRoles(agentStore, thread.ID) {
		if role == model.AgentRoleSummary {
			t.Error("want no summary saved")
		}
	}
}

func TestSummarizingAThreadSavesASummaryOfAllButTheLastTurn(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)

	provider := &agents.TestProvider{Replies: []agents.ProviderReply{answerReply("They asked about tasks.")}}
	a.testAgentProvider = provider

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")
	agentStore.messages[thread.ID] = longThread(thread.ID, 3)

	appErr := a.SummarizeAgentThread(context.Background(), agentTestUser(), thread.ID)
	if appErr != nil {
		t.Fatalf("SummarizeAgentThread: %v", appErr)
	}

	agentStore.waitForStatus(t, model.AgentReplyWriting)
	agentStore.waitForStatus(t, model.AgentReplyReady)

	transcript := provider.Requests[0].Messages[0].Text
	if !strings.Contains(transcript, "Question 1") || strings.Contains(transcript, "Question 2") {
		t.Error("want every turn but the last summarized")
	}

	saved := agentStore.messages[thread.ID]
	summary := saved[len(saved)-1]

	if summary.Role != model.AgentRoleSummary || summary.Text != "They asked about tasks." {
		t.Errorf("want the summary saved last, got %s %q", summary.Role, summary.Text)
	}
}

func TestSummarizingRefusesAThreadWithOnlyOneTurn(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	a.testAgentProvider = &agents.TestProvider{}

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")
	agentStore.messages[thread.ID] = longThread(thread.ID, 1)

	appErr := a.SummarizeAgentThread(context.Background(), agentTestUser(), thread.ID)
	if appErr == nil || appErr.ID != "agents.nothing_to_summarize" {
		t.Fatalf("want nothing to summarize, got %v", appErr)
	}

	started := a.agentReplies.start(thread.ID, func() {})
	if !started {
		t.Error("want the thread free again after the refusal")
	}
}

func TestSummarizingWaitsForAnActionToBeDecided(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	a.testAgentProvider = &agents.TestProvider{}

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")
	agentStore.messages[thread.ID] = longThread(thread.ID, 3)

	thread.ReplyStatus = model.AgentReplyNeedsApproval
	agentStore.threads[thread.ID] = thread

	appErr := a.SummarizeAgentThread(context.Background(), agentTestUser(), thread.ID)
	if appErr == nil || appErr.Status != http.StatusConflict {
		t.Fatalf("want a conflict, got %v", appErr)
	}
}

func TestOnlyTheOwnerCanSummarizeAThread(t *testing.T) {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)
	a.testAgentProvider = &agents.TestProvider{}

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "someone-else")
	agentStore.messages[thread.ID] = longThread(thread.ID, 3)

	appErr := a.SummarizeAgentThread(context.Background(), agentTestUser(), thread.ID)
	if appErr == nil || appErr.Status != http.StatusNotFound {
		t.Fatalf("want not found, got %v", appErr)
	}
}
