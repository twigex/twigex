// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func twoTurns() []Message {
	return []Message{
		{Role: RoleUser, Text: "How many open tasks?"},
		{Role: RoleAgent, ToolCalls: []ToolCall{{ID: "call-1", ToolName: "list_tasks", InputJSON: `{"status":"open"}`}}},
		{Role: RoleToolResult, ToolCallID: "call-1", Text: "12 tasks"},
		{Role: RoleAgent, Text: "There are 12 open tasks."},
		{Role: RoleUser, Text: "Who has the most?"},
		{Role: RoleAgent, Text: "Anna has 5."},
	}
}

func messageTexts(messages []Message) []string {
	texts := []string{}

	for _, message := range messages {
		texts = append(texts, message.Text)
	}

	return texts
}

func TestSummarizedHistoryWithoutASummaryKeepsEverything(t *testing.T) {
	summary, rest := SummarizedHistory(twoTurns())

	if summary != "" || len(rest) != len(twoTurns()) {
		t.Errorf("want no summary and every message, got %q and %d messages", summary, len(rest))
	}
}

func TestASummaryReplacesTheTurnsBeforeTheOneItWasMadeIn(t *testing.T) {
	messages := append(twoTurns(), Message{Role: RoleSummary, Text: "12 open tasks."})

	summary, rest := SummarizedHistory(messages)

	if summary != "12 open tasks." {
		t.Errorf("want the summary's text, got %q", summary)
	}

	want := []string{"Who has the most?", "Anna has 5."}
	if strings.Join(messageTexts(rest), "|") != strings.Join(want, "|") {
		t.Errorf("want only the last turn, got %q", messageTexts(rest))
	}
}

// A summary made as a reply starts sits between the question and the answer.
func TestASummaryInsideATurnKeepsTheWholeTurn(t *testing.T) {
	messages := twoTurns()[:5]
	messages = append(messages, Message{Role: RoleSummary, Text: "12 open tasks."})
	messages = append(messages, Message{Role: RoleAgent, Text: "Anna has 5."})

	_, rest := SummarizedHistory(messages)

	want := []string{"Who has the most?", "Anna has 5."}
	if strings.Join(messageTexts(rest), "|") != strings.Join(want, "|") {
		t.Errorf("want the question and its answer, got %q", messageTexts(rest))
	}
}

func TestTheNewestSummaryIsUsed(t *testing.T) {
	messages := twoTurns()[:4]
	messages = append(messages, Message{Role: RoleSummary, Text: "older"})
	messages = append(messages, twoTurns()[4:]...)
	messages = append(messages, Message{Role: RoleSummary, Text: "newer"})

	summary, _ := SummarizedHistory(messages)

	if summary != "newer" {
		t.Errorf("want the newest summary, got %q", summary)
	}
}

func TestCanSummarizeOnlyWhatTheLastSummaryDoesNotHold(t *testing.T) {
	if CanSummarize(twoTurns()[:4]) {
		t.Error("want a single turn left whole")
	}

	if !CanSummarize(twoTurns()) {
		t.Error("want the first of two turns summarized")
	}

	summarized := append(twoTurns(), Message{Role: RoleSummary, Text: "12 open tasks."})
	if CanSummarize(summarized) {
		t.Error("want nothing new to summarize right after a summary")
	}
}

func TestSummarizeSendsEverythingBeforeTheLastTurnWithoutTools(t *testing.T) {
	provider := &TestProvider{Replies: []ProviderReply{answer("  12 open tasks.  ")}}

	summary, _, err := Summarize(context.Background(), SummaryRequest{
		Provider:        provider,
		Model:           "test-model",
		PreviousSummary: "The user manages a marketing project.",
		Messages:        twoTurns(),
	})
	if err != nil {
		t.Fatalf("Summarize: %v", err)
	}

	if summary != "12 open tasks." {
		t.Errorf("want the summary trimmed, got %q", summary)
	}

	sent := provider.Requests[0]
	transcript := sent.Messages[0].Text

	if len(sent.Tools) != 0 || len(sent.Messages) != 1 {
		t.Errorf("want one message and no tools, got %d messages and %d tools", len(sent.Messages), len(sent.Tools))
	}

	for _, want := range []string{"marketing project", "How many open tasks?", "list_tasks", "12 tasks", "There are 12 open tasks."} {
		if !strings.Contains(transcript, want) {
			t.Errorf("want the transcript to hold %q", want)
		}
	}

	if strings.Contains(transcript, "Who has the most?") {
		t.Error("want the last turn left out of the summary")
	}
}

func TestSummarizeLeavesOutTheStartOfATooLongConversation(t *testing.T) {
	messages := []Message{
		{Role: RoleUser, Text: "first " + strings.Repeat("a", 5000)},
		{Role: RoleAgent, Text: "last answer"},
		{Role: RoleUser, Text: "Next"},
	}

	provider := &TestProvider{Replies: []ProviderReply{answer("Summary")}}

	_, _, err := Summarize(context.Background(), SummaryRequest{Provider: provider, Messages: messages, MaxCharacters: 1000})
	if err != nil {
		t.Fatalf("Summarize: %v", err)
	}

	transcript := provider.Requests[0].Messages[0].Text

	if strings.Contains(transcript, "first") || !strings.Contains(transcript, "last answer") || !strings.Contains(transcript, summaryCutNote) {
		t.Errorf("want the start left out with a note and the end kept, got %d characters", len(transcript))
	}
}

func TestSummarizeRefusesWhenThereIsNothingBeforeTheLastTurn(t *testing.T) {
	provider := &TestProvider{}

	_, _, err := Summarize(context.Background(), SummaryRequest{Provider: provider, Messages: twoTurns()[:4]})
	if !errors.Is(err, ErrNothingToSummarize) {
		t.Errorf("want ErrNothingToSummarize, got %v", err)
	}

	if len(provider.Requests) != 0 {
		t.Error("want the model not asked")
	}
}

func TestSummarizeRefusesAnEmptySummary(t *testing.T) {
	provider := &TestProvider{Replies: []ProviderReply{answer("   ")}}

	_, _, err := Summarize(context.Background(), SummaryRequest{Provider: provider, Messages: twoTurns()})
	if err == nil {
		t.Error("want an empty summary refused")
	}
}
