// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/twigex/twigex/model"
)

type echoTool struct {
	usersSeen []model.User
}

func (t *echoTool) Definition() ToolDefinition {
	return ToolDefinition{
		Name:        "echo",
		Description: "Returns the text it was given.",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"text": map[string]any{"type": "string"},
			},
			"required": []string{"text"},
		},
	}
}

func (t *echoTool) Run(ctx context.Context, user model.User, inputJSON string) (string, error) {
	t.usersSeen = append(t.usersSeen, user)

	return inputJSON, nil
}

func testLimits() Limits {
	return Limits{
		MaxSteps:  5,
		MaxTokens: 10000,
		Timeout:   time.Minute,
	}
}

func testRequest(provider Provider, tool Tool) ReplyRequest {
	return ReplyRequest{
		User:     model.User{ID: "user-a"},
		Provider: provider,
		Model:    "test-model",
		History: []Message{
			{Role: RoleUser, Text: "Hello"},
		},
		Tools:  []Tool{tool},
		Limits: testLimits(),
	}
}

func echoCall(inputJSON string) ProviderReply {
	return ProviderReply{
		ToolCalls: []ToolCall{
			{ID: "call-1", ToolName: "echo", InputJSON: inputJSON},
		},
		FinishReason: FinishedToolCalls,
	}
}

func answer(text string) ProviderReply {
	return ProviderReply{
		Text:         text,
		FinishReason: FinishedAnswer,
	}
}

func collectEvents(events *[]ReplyEvent) func(event ReplyEvent) {
	return func(event ReplyEvent) {
		*events = append(*events, event)
	}
}

func TestWriteReplyAnswerWithoutTools(t *testing.T) {
	provider := &TestProvider{Replies: []ProviderReply{answer("Hi there")}}
	events := []ReplyEvent{}

	result, err := WriteReply(context.Background(), testRequest(provider, &echoTool{}), collectEvents(&events))
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	if len(result.NewMessages) != 1 {
		t.Fatalf("want 1 new message, got %d", len(result.NewMessages))
	}

	if result.NewMessages[0].Text != "Hi there" {
		t.Errorf("want text %q, got %q", "Hi there", result.NewMessages[0].Text)
	}

	lastEvent := events[len(events)-1]
	if lastEvent.Type != EventReplyFinished {
		t.Errorf("want last event %s, got %s", EventReplyFinished, lastEvent.Type)
	}
}

func TestWriteReplyRunsToolAsRequestUser(t *testing.T) {
	provider := &TestProvider{Replies: []ProviderReply{echoCall(`{"text":"hi"}`), answer("Done")}}
	tool := &echoTool{}

	result, err := WriteReply(context.Background(), testRequest(provider, tool), func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	if len(tool.usersSeen) != 1 {
		t.Fatalf("want the tool to run once, ran %d times", len(tool.usersSeen))
	}

	if tool.usersSeen[0].ID != "user-a" {
		t.Errorf("want the tool to run as user-a, got %q", tool.usersSeen[0].ID)
	}

	if len(result.NewMessages) != 3 {
		t.Fatalf("want 3 new messages (call, result, answer), got %d", len(result.NewMessages))
	}

	toolResult := result.NewMessages[1]
	if toolResult.Role != RoleToolResult || toolResult.ToolCallID != "call-1" || toolResult.IsError {
		t.Errorf("unexpected tool result: %+v", toolResult)
	}

	secondRequest := provider.Requests[1]
	lastSentMessage := secondRequest.Messages[len(secondRequest.Messages)-1]
	if lastSentMessage.Role != RoleToolResult {
		t.Errorf("want the tool result sent back to the model, got role %s", lastSentMessage.Role)
	}
}

func TestWriteReplyRejectsUnknownToolInputField(t *testing.T) {
	provider := &TestProvider{Replies: []ProviderReply{echoCall(`{"text":"hi","user_id":"user-b"}`), answer("Done")}}
	tool := &echoTool{}

	result, err := WriteReply(context.Background(), testRequest(provider, tool), func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	if len(tool.usersSeen) != 0 {
		t.Fatalf("want the tool not to run, ran %d times", len(tool.usersSeen))
	}

	toolResult := result.NewMessages[1]
	if !toolResult.IsError {
		t.Errorf("want an error result, got %+v", toolResult)
	}
}

func TestWriteReplyUnknownTool(t *testing.T) {
	unknownCall := ProviderReply{
		ToolCalls: []ToolCall{
			{ID: "call-1", ToolName: "delete_everything", InputJSON: `{}`},
		},
	}
	provider := &TestProvider{Replies: []ProviderReply{unknownCall, answer("Done")}}

	result, err := WriteReply(context.Background(), testRequest(provider, &echoTool{}), func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	toolResult := result.NewMessages[1]
	if !toolResult.IsError {
		t.Errorf("want an error result, got %+v", toolResult)
	}
}

func TestWriteReplyStepLimit(t *testing.T) {
	replies := []ProviderReply{}
	for range 10 {
		replies = append(replies, echoCall(`{"text":"again"}`))
	}

	provider := &TestProvider{Replies: replies}
	request := testRequest(provider, &echoTool{})
	request.Limits.MaxSteps = 3
	events := []ReplyEvent{}

	result, err := WriteReply(context.Background(), request, collectEvents(&events))
	if !errors.Is(err, ErrStepLimit) {
		t.Fatalf("want ErrStepLimit, got %v", err)
	}

	if len(provider.Requests) != 3 {
		t.Errorf("want 3 model requests, got %d", len(provider.Requests))
	}

	if len(result.NewMessages) != 6 {
		t.Errorf("want the 6 messages written so far, got %d", len(result.NewMessages))
	}

	lastEvent := events[len(events)-1]
	if lastEvent.Type != EventReplyFailed {
		t.Errorf("want last event %s, got %s", EventReplyFailed, lastEvent.Type)
	}
}

func TestWriteReplyTokenLimit(t *testing.T) {
	expensiveCall := echoCall(`{"text":"hi"}`)
	expensiveCall.TokenUsage = TokenUsage{InputTokens: 900, OutputTokens: 200}

	provider := &TestProvider{Replies: []ProviderReply{expensiveCall, answer("Done")}}
	request := testRequest(provider, &echoTool{})
	request.Limits.MaxTokens = 1000

	_, err := WriteReply(context.Background(), request, func(ReplyEvent) {})
	if !errors.Is(err, ErrTokenLimit) {
		t.Fatalf("want ErrTokenLimit, got %v", err)
	}
}

func TestWriteReplyProviderError(t *testing.T) {
	provider := &TestProvider{}

	_, err := WriteReply(context.Background(), testRequest(provider, &echoTool{}), func(ReplyEvent) {})
	if err == nil {
		t.Fatal("want an error when the provider fails")
	}
}
