// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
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
	if !toolResult.IsError || !strings.Contains(toolResult.Text, "Allowed fields: text") {
		t.Errorf("want an error result naming the allowed fields, got %+v", toolResult)
	}
}

func TestWriteReplyEndsWhenTheModelKeepsSendingARefusedCall(t *testing.T) {
	replies := []ProviderReply{}

	for number := range 6 {
		reply := echoCall(`{"text":"hi","request_id":"0"}`)
		reply.ToolCalls[0].ID = fmt.Sprintf("call-%d", number)

		replies = append(replies, reply)
	}

	provider := &TestProvider{Replies: replies}

	result, err := WriteReply(context.Background(), testRequest(provider, &echoTool{}), func(ReplyEvent) {})
	if !errors.Is(err, ErrRepeatedCall) {
		t.Fatalf("want the reply ended for repeating, got %v", err)
	}

	texts := []string{}

	for _, message := range result.NewMessages {
		if message.Role == RoleToolResult {
			texts = append(texts, message.Text)
		}
	}

	if len(texts) != 5 || !strings.Contains(texts[2], "already failed 2 times") {
		t.Errorf("want two refusals, then repeats refused until the reply ends, got %q", texts)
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

type postTool struct {
	echoTool
}

func (t *postTool) Definition() ToolDefinition {
	definition := t.echoTool.Definition()
	definition.Name = "post"

	return definition
}

func onlyPostNeedsApproval(toolName string) bool {
	return toolName == "post"
}

func TestWriteReplyWaitsForApprovalAfterRunningTheOtherTools(t *testing.T) {
	readCall := ToolCall{ID: "call-read", ToolName: "echo", InputJSON: `{"text":"read"}`}
	postCall := ToolCall{ID: "call-post", ToolName: "post", InputJSON: `{"text":"post"}`}

	provider := &TestProvider{Replies: []ProviderReply{
		{ToolCalls: []ToolCall{postCall, readCall}, FinishReason: FinishedToolCalls},
		answer("Should not be asked for"),
	}}

	readTool := &echoTool{}
	writeTool := &postTool{}

	request := testRequest(provider, readTool)
	request.Tools = append(request.Tools, writeTool)
	request.NeedsApproval = onlyPostNeedsApproval

	events := []ReplyEvent{}

	result, err := WriteReply(context.Background(), request, collectEvents(&events))
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	if len(provider.Requests) != 1 {
		t.Fatalf("want the model asked once, asked %d times", len(provider.Requests))
	}

	if len(readTool.usersSeen) != 1 {
		t.Errorf("want the read tool run once, ran %d times", len(readTool.usersSeen))
	}

	if len(writeTool.usersSeen) != 0 {
		t.Errorf("want the write tool not run, ran %d times", len(writeTool.usersSeen))
	}

	if len(result.WaitingToolCalls) != 1 || result.WaitingToolCalls[0].ID != "call-post" {
		t.Fatalf("want call-post waiting, got %+v", result.WaitingToolCalls)
	}

	if len(result.NewMessages) != 2 {
		t.Fatalf("want the agent message and one tool result, got %d messages", len(result.NewMessages))
	}

	if result.NewMessages[1].ToolCallID != "call-read" {
		t.Errorf("want the read call answered, got %q", result.NewMessages[1].ToolCallID)
	}

	waitingEvents := 0

	for _, event := range events {
		if event.Type == EventToolWaiting {
			waitingEvents++
		}

		if event.Type == EventReplyFinished || event.Type == EventReplyFailed {
			t.Errorf("want no finish event while waiting, got %s", event.Type)
		}
	}

	if waitingEvents != 1 {
		t.Errorf("want 1 waiting event, got %d", waitingEvents)
	}
}

func TestWriteReplyRunsEveryToolWhenNothingNeedsApproval(t *testing.T) {
	provider := &TestProvider{Replies: []ProviderReply{echoCall(`{"text":"hi"}`), answer("Done")}}
	tool := &echoTool{}

	request := testRequest(provider, tool)
	request.NeedsApproval = onlyPostNeedsApproval

	result, err := WriteReply(context.Background(), request, func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	if len(result.WaitingToolCalls) != 0 {
		t.Errorf("want nothing waiting, got %+v", result.WaitingToolCalls)
	}

	if len(tool.usersSeen) != 1 {
		t.Errorf("want the tool run once, ran %d times", len(tool.usersSeen))
	}
}

func TestRunToolCallChecksTheInput(t *testing.T) {
	tool := &echoTool{}
	call := ToolCall{ID: "call-1", ToolName: "echo", InputJSON: `{"other":"x"}`}

	result := RunToolCall(context.Background(), model.User{ID: "user-a"}, []Tool{tool}, call)

	if !result.IsError {
		t.Errorf("want an error result for an unknown input field, got %+v", result)
	}

	if len(tool.usersSeen) != 0 {
		t.Errorf("want the tool not run, ran %d times", len(tool.usersSeen))
	}
}

func TestWriteReplyKeepsNoEmptyAnswer(t *testing.T) {
	provider := &TestProvider{Replies: []ProviderReply{answer("")}}
	events := []ReplyEvent{}

	result, err := WriteReply(context.Background(), testRequest(provider, &echoTool{}), collectEvents(&events))
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	if len(result.NewMessages) != 0 {
		t.Errorf("want no new messages, got %d", len(result.NewMessages))
	}

	lastEvent := events[len(events)-1]
	if lastEvent.Type != EventReplyFinished {
		t.Errorf("want last event %s, got %s", EventReplyFinished, lastEvent.Type)
	}
}

func TestWriteReplyContinuesACutAnswer(t *testing.T) {
	cutAnswer := ProviderReply{Text: "The first half, ", FinishReason: FinishedTokenLimit}
	provider := &TestProvider{Replies: []ProviderReply{cutAnswer, answer("the second half.")}}

	result, err := WriteReply(context.Background(), testRequest(provider, &echoTool{}), func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	if len(result.NewMessages) != 1 || result.NewMessages[0].Text != "The first half, the second half." {
		t.Errorf("want one joined answer saved, got %+v", result.NewMessages)
	}

	sent := provider.Requests[1].Messages
	lastSent := sent[len(sent)-1]

	if lastSent.Role != RoleUser || lastSent.Text != continueCutAnswerText {
		t.Errorf("want the model asked to go on, got %+v", lastSent)
	}
}

func TestWriteReplyDoesNotJoinAnAnswerToAToolResult(t *testing.T) {
	emptyCut := ProviderReply{FinishReason: FinishedTokenLimit}
	provider := &TestProvider{Replies: []ProviderReply{echoCall(`{"text":"hi"}`), emptyCut, answer("Done")}}

	result, err := WriteReply(context.Background(), testRequest(provider, &echoTool{}), func(ReplyEvent) {})
	if !errors.Is(err, ErrAnswerCut) {
		t.Fatalf("want ErrAnswerCut for a step cut before any text, got %v", err)
	}

	for _, message := range result.NewMessages {
		if message.Role == RoleToolResult && len(message.ToolCalls) > 0 {
			t.Errorf("want no answer joined to a tool result, got %+v", message)
		}
	}
}

func TestWriteReplyFailsWhenTheAnswerIsCutAgainAndAgain(t *testing.T) {
	cutAnswer := ProviderReply{Text: "More ", FinishReason: FinishedTokenLimit}
	provider := &TestProvider{Replies: []ProviderReply{cutAnswer, cutAnswer, cutAnswer}}

	result, err := WriteReply(context.Background(), testRequest(provider, &echoTool{}), func(ReplyEvent) {})
	if !errors.Is(err, ErrAnswerCut) {
		t.Fatalf("want ErrAnswerCut, got %v", err)
	}

	if len(result.NewMessages) != 1 || result.NewMessages[0].Text != "More More More " {
		t.Errorf("want the cut text kept as one answer, got %+v", result.NewMessages)
	}
}

func TestWriteReplyAsksForTheModelsOwnOutputLimit(t *testing.T) {
	cases := []struct {
		name          string
		modelTokens   int
		contextTokens int
		want          int
	}{
		{"unknown", 0, 200_000, 0},
		{"small model", 8192, 200_000, 8192},
		{"large model", 128_000, 1_000_000, maxOutputTokens},
		{"small context", 64_000, 40_000, 8000},
	}

	for _, c := range cases {
		provider := &TestProvider{Replies: []ProviderReply{answer("Done")}}

		request := testRequest(provider, &echoTool{})
		request.ModelOutputTokens = c.modelTokens
		request.ContextTokens = c.contextTokens

		_, err := WriteReply(context.Background(), request, func(ReplyEvent) {})
		if err != nil {
			t.Fatalf("%s: WriteReply: %v", c.name, err)
		}

		if provider.Requests[0].MaxOutputTokens != c.want {
			t.Errorf("%s: want %d, got %d", c.name, c.want, provider.Requests[0].MaxOutputTokens)
		}
	}
}

func TestWriteReplyDoesNotRunACutToolCall(t *testing.T) {
	cutCall := echoCall(`{}`)
	cutCall.FinishReason = FinishedTokenLimit

	provider := &TestProvider{Replies: []ProviderReply{cutCall, answer("Done")}}
	tool := &echoTool{}

	result, err := WriteReply(context.Background(), testRequest(provider, tool), func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	if len(tool.usersSeen) != 0 {
		t.Errorf("want the cut call not run, ran %d times", len(tool.usersSeen))
	}

	toolResult := result.NewMessages[1]
	if !toolResult.IsError || toolResult.ToolCallID != "call-1" {
		t.Errorf("want an error result for the cut call, got %+v", toolResult)
	}
}

type panicTool struct{}

func (t *panicTool) Definition() ToolDefinition {
	return ToolDefinition{Name: "echo", InputSchema: map[string]any{"type": "object"}}
}

func (t *panicTool) Run(ctx context.Context, user model.User, inputJSON string) (string, error) {
	panic("broken tool")
}

func TestWriteReplyTurnsAToolPanicIntoAnError(t *testing.T) {
	provider := &TestProvider{Replies: []ProviderReply{echoCall(`{}`), answer("Done")}}

	result, err := WriteReply(context.Background(), testRequest(provider, &panicTool{}), func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	toolResult := result.NewMessages[1]
	if !toolResult.IsError {
		t.Errorf("want an error result, got %+v", toolResult)
	}
}

func TestWriteReplyNamesTheTokenLimitOnTheLastStep(t *testing.T) {
	expensiveCall := echoCall(`{"text":"hi"}`)
	expensiveCall.TokenUsage = TokenUsage{InputTokens: 20000}

	provider := &TestProvider{Replies: []ProviderReply{expensiveCall}}

	request := testRequest(provider, &echoTool{})
	request.Limits.MaxSteps = 1

	_, err := WriteReply(context.Background(), request, func(ReplyEvent) {})
	if !errors.Is(err, ErrTokenLimit) {
		t.Fatalf("want ErrTokenLimit, got %v", err)
	}
}

func TestAWaitingCallWithInputThatCannotRunIsAnsweredNotShown(t *testing.T) {
	badPost := ToolCall{ID: "call-post", ToolName: "post", InputJSON: `{"text":"hi","channel":"general"}`}

	provider := &TestProvider{Replies: []ProviderReply{
		{ToolCalls: []ToolCall{badPost}, FinishReason: FinishedToolCalls},
		answer("Done"),
	}}

	writeTool := &postTool{}

	request := testRequest(provider, writeTool)
	request.NeedsApproval = onlyPostNeedsApproval

	result, err := WriteReply(context.Background(), request, func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	if len(result.WaitingToolCalls) != 0 {
		t.Errorf("want no approval asked for a call that cannot run, got %+v", result.WaitingToolCalls)
	}

	if len(writeTool.usersSeen) != 0 {
		t.Errorf("want the tool not to run")
	}

	if !result.NewMessages[1].IsError {
		t.Errorf("want the call answered with an error, got %+v", result.NewMessages[1])
	}
}

func TestToolInputKeysMustMatchTheSchemaAtEveryLevel(t *testing.T) {
	filter := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"field":    map[string]any{"type": "string"},
			"operator": map[string]any{"type": "string"},
		},
	}
	definition := ToolDefinition{
		Name: "create_chart",
		InputSchema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"filters": map[string]any{"type": "array", "items": filter},
			},
		},
	}

	tests := []struct {
		name    string
		input   string
		refused bool
	}{
		{"exact keys", `{"filters":[{"field":"region","operator":"set"}]}`, false},
		{"a key in another case beside it", `{"filters":[{"field":"region","Field":"salary","operator":"set"}]}`, true},
		{"only a key in another case", `{"filters":[{"FIELD":"salary","operator":"set"}]}`, true},
		{"an unknown nested key", `{"filters":[{"field":"region","operator":"set","extra":1}]}`, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := checkToolInput(definition, test.input)

			if (err != nil) != test.refused {
				t.Errorf("want refused=%v, got %v", test.refused, err)
			}
		})
	}
}

func TestWriteReplyAddsUpCachedTokens(t *testing.T) {
	firstStep := echoCall(`{"text":"hi"}`)
	firstStep.TokenUsage = TokenUsage{InputTokens: 1000, OutputTokens: 10, CacheWriteTokens: 900}

	secondStep := answer("Done")
	secondStep.TokenUsage = TokenUsage{InputTokens: 1100, OutputTokens: 20, CacheReadTokens: 1000}

	provider := &TestProvider{Replies: []ProviderReply{firstStep, secondStep}}
	request := testRequest(provider, &echoTool{})
	request.ThreadID = "thread-1"

	result, err := WriteReply(context.Background(), request, func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	want := TokenUsage{InputTokens: 2100, OutputTokens: 30, CacheReadTokens: 1000, CacheWriteTokens: 900}
	if result.TokenUsage != want {
		t.Errorf("want token usage %+v, got %+v", want, result.TokenUsage)
	}

	for _, sent := range provider.Requests {
		if sent.CacheKey != "thread-1" {
			t.Errorf("want every step sent with the thread as cache key, got %q", sent.CacheKey)
		}
	}
}

func TestRequestSizeCountsToolResultsByTool(t *testing.T) {
	request := ProviderRequest{
		Instructions: strings.Repeat("i", 40),
		Messages: []Message{
			{Role: RoleUser, Text: strings.Repeat("u", 20)},
			{Role: RoleAgent, ToolCalls: []ToolCall{{ID: "call-1", ToolName: "echo", InputJSON: "{}"}}},
			{Role: RoleToolResult, ToolCallID: "call-1", Text: strings.Repeat("r", 400)},
		},
	}

	size := estimateRequestSize(request)

	if size.instructions != 10 {
		t.Errorf("want 10 instruction tokens, got %d", size.instructions)
	}

	if size.messages != 6 {
		t.Errorf("want 6 message tokens, got %d", size.messages)
	}

	if size.toolResults["echo"] != 100 {
		t.Errorf("want 100 tokens of echo results, got %v", size.toolResults)
	}
}

// Providers cache a request from its start up to the first change, so each
// step must start with exactly what the step before sent.
func TestEachStepStartsWithThePreviousRequestUnchanged(t *testing.T) {
	provider := &TestProvider{Replies: []ProviderReply{echoCall(`{"text":"hi"}`), answer("Done")}}
	request := testRequest(provider, &echoTool{})
	request.Instructions = "Be brief."

	_, err := WriteReply(context.Background(), request, func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	first := provider.Requests[0]
	second := provider.Requests[1]

	if second.Instructions != first.Instructions {
		t.Errorf("want the same instructions, got %q then %q", first.Instructions, second.Instructions)
	}

	if !reflect.DeepEqual(second.Tools, first.Tools) {
		t.Errorf("want the same tools in the same order")
	}

	if !reflect.DeepEqual(second.Messages[:len(first.Messages)], first.Messages) {
		t.Errorf("want the earlier messages resent unchanged, got %+v then %+v", first.Messages, second.Messages)
	}
}

type readTool struct {
	resultSize int
}

func (t *readTool) Definition() ToolDefinition {
	return ToolDefinition{
		Name:        "read_file",
		Description: "Returns a file's text.",
		InputSchema: map[string]any{"type": "object"},
	}
}

func (t *readTool) Run(ctx context.Context, user model.User, inputJSON string) (string, error) {
	return strings.Repeat("x", t.resultSize), nil
}

func readSteps(steps int, calls int) []ProviderReply {
	replies := []ProviderReply{}

	for step := range steps {
		toolCalls := []ToolCall{}

		for call := range calls {
			id := fmt.Sprintf("call-%d-%d", step, call)
			toolCalls = append(toolCalls, ToolCall{ID: id, ToolName: "read_file", InputJSON: "{}"})
		}

		replies = append(replies, ProviderReply{ToolCalls: toolCalls, FinishReason: FinishedToolCalls})
	}

	return append(replies, answer("Done"))
}

// fullHistory is about `tokens` tokens of earlier turns, each a question
// and an answer of 1,000 tokens together.
func fullHistory(tokens int) []Message {
	history := []Message{}
	turns := tokens / 1000

	for range turns {
		history = append(history, Message{Role: RoleUser, Text: strings.Repeat("u", 1000)})
		history = append(history, Message{Role: RoleAgent, Text: strings.Repeat("a", 3000)})
	}

	return append(history, Message{Role: RoleUser, Text: "Read every file"})
}

func largestRequest(requests []ProviderRequest) int64 {
	largest := int64(0)

	for _, request := range requests {
		largest = max(largest, estimateRequestTokens(request))
	}

	return largest
}

func readingReply(provider Provider, contextTokens int, resultSize int) ReplyRequest {
	return ReplyRequest{
		User:          model.User{ID: "user-a"},
		Provider:      provider,
		Model:         "test-model",
		History:       fullHistory(37_000),
		Tools:         []Tool{&readTool{resultSize: resultSize}},
		Limits:        Limits{MaxSteps: 25, MaxTokens: 10_000_000, Timeout: time.Minute},
		ContextTokens: contextTokens,
	}
}

// The example of an 80k model reading three 20,000-character files a step:
// without the check the fourth request is larger than the model can read.
func TestWriteReplyKeepsEveryRequestWithinTheContext(t *testing.T) {
	unchecked := &TestProvider{Replies: readSteps(8, 3)}

	_, err := WriteReply(context.Background(), readingReply(unchecked, 0, 20_000), func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("WriteReply unchecked: %v", err)
	}

	if largestRequest(unchecked.Requests) <= 80_000 {
		t.Fatalf("the example should overflow 80k without the check, largest %d", largestRequest(unchecked.Requests))
	}

	provider := &TestProvider{Replies: readSteps(8, 3)}

	result, err := WriteReply(context.Background(), readingReply(provider, 80_000, 20_000), func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	for step, request := range provider.Requests {
		tokens := estimateRequestTokens(request)
		if tokens > 80_000*requestContextShare {
			t.Errorf("step %d: request of %d tokens is over %.0f%% of the context", step+1, tokens, requestContextShare*100)
		}
	}

	for _, message := range result.NewMessages {
		if message.Role == RoleToolResult && len(message.Text) != 20_000 {
			t.Errorf("want every result saved whole, got %d characters", len(message.Text))
		}
	}
}

func TestWriteReplyKeepsTheLastStepsResultsWhole(t *testing.T) {
	provider := &TestProvider{Replies: readSteps(8, 3)}

	_, err := WriteReply(context.Background(), readingReply(provider, 80_000, 20_000), func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	for step, request := range provider.Requests {
		last := lastAgentMessage(request.Messages)

		for _, message := range request.Messages[last+1:] {
			if message.Role == RoleToolResult && len(message.Text) != 20_000 {
				t.Errorf("step %d: a result the model has not read yet was shortened", step+1)
			}
		}
	}
}

// countingProvider counts twice as many tokens as the estimate, as a
// provider does for text that takes more tokens than English.
type countingProvider struct {
	TestProvider
}

func (p *countingProvider) StreamReply(ctx context.Context, request ProviderRequest, onText func(text string)) (ProviderReply, error) {
	reply, err := p.TestProvider.StreamReply(ctx, request, onText)
	reply.TokenUsage.InputTokens = 2 * estimateRequestTokens(request)

	return reply, err
}

func TestWriteReplyCorrectsItsEstimateWithTheProvidersCount(t *testing.T) {
	provider := &countingProvider{TestProvider{Replies: readSteps(10, 1)}}
	request := readingReply(provider, 100_000, 30_000)
	request.History = []Message{{Role: RoleUser, Text: "Read every file"}}

	_, err := WriteReply(context.Background(), request, func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	for step, sent := range provider.Requests {
		counted := 2 * estimateRequestTokens(sent)
		if counted > 100_000 {
			t.Errorf("step %d: the provider counted %d tokens, more than the model can read", step+1, counted)
		}
	}
}

func TestWriteReplyStopsWhenAStepAloneIsTooLong(t *testing.T) {
	provider := &TestProvider{Replies: readSteps(2, 1)}
	request := readingReply(provider, 20_000, 100_000)
	request.History = []Message{{Role: RoleUser, Text: "Read the big file"}}

	_, err := WriteReply(context.Background(), request, func(ReplyEvent) {})
	if !errors.Is(err, ErrContextFull) {
		t.Fatalf("want ErrContextFull, got %v", err)
	}

	if len(provider.Requests) != 1 {
		t.Errorf("want the request that would not fit left unsent, got %d requests", len(provider.Requests))
	}
}

type failingTool struct {
	runs int
}

func (t *failingTool) Definition() ToolDefinition {
	return ToolDefinition{
		Name:        "fail",
		Description: "Always fails.",
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{"text": map[string]any{"type": "string"}},
		},
	}
}

func (t *failingTool) Run(ctx context.Context, user model.User, inputJSON string) (string, error) {
	t.runs++

	return "", errors.New("give at least one field to change")
}

func failCall(id string, inputJSON string) ProviderReply {
	return ProviderReply{
		ToolCalls:    []ToolCall{{ID: id, ToolName: "fail", InputJSON: inputJSON}},
		FinishReason: FinishedToolCalls,
	}
}

func TestWriteReplyStopsRunningACallThatKeepsFailing(t *testing.T) {
	provider := &TestProvider{Replies: []ProviderReply{
		failCall("call-1", `{"text":"a"}`),
		failCall("call-2", `{ "text": "a" }`),
		failCall("call-3", `{"text":"a"}`),
		answer("It failed."),
	}}
	tool := &failingTool{}

	result, err := WriteReply(context.Background(), testRequest(provider, tool), func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("want an answer, got %v", err)
	}

	if tool.runs != 2 {
		t.Errorf("want the call run twice, got %d", tool.runs)
	}

	lastResult := result.NewMessages[len(result.NewMessages)-2]
	if !strings.Contains(lastResult.Text, "already failed 2 times") {
		t.Errorf("want the third call refused as a repeat, got %q", lastResult.Text)
	}
}

func TestWriteReplyRunsAFailedCallAgainWithOtherInput(t *testing.T) {
	provider := &TestProvider{Replies: []ProviderReply{
		failCall("call-1", `{"text":"a"}`),
		failCall("call-2", `{"text":"a"}`),
		failCall("call-3", `{"text":"b"}`),
		answer("It failed."),
	}}
	tool := &failingTool{}

	_, err := WriteReply(context.Background(), testRequest(provider, tool), func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("want an answer, got %v", err)
	}

	if tool.runs != 3 {
		t.Errorf("want a call with other input run, got %d runs", tool.runs)
	}
}

func TestWriteReplyRunsAFailedCallAgainAfterANewUserMessage(t *testing.T) {
	provider := &TestProvider{Replies: []ProviderReply{
		failCall("call-3", `{"text":"a"}`),
		answer("It failed again."),
	}}
	tool := &failingTool{}

	request := testRequest(provider, tool)
	request.History = []Message{
		{Role: RoleUser, Text: "Do it."},
		{Role: RoleAgent, ToolCalls: []ToolCall{{ID: "call-1", ToolName: "fail", InputJSON: `{"text":"a"}`}}},
		{Role: RoleToolResult, ToolCallID: "call-1", IsError: true, Text: "failed"},
		{Role: RoleAgent, ToolCalls: []ToolCall{{ID: "call-2", ToolName: "fail", InputJSON: `{"text":"a"}`}}},
		{Role: RoleToolResult, ToolCallID: "call-2", IsError: true, Text: "failed"},
		{Role: RoleAgent, Text: "It failed."},
		{Role: RoleUser, Text: "I fixed it, try again."},
	}

	_, err := WriteReply(context.Background(), request, func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("want an answer, got %v", err)
	}

	if tool.runs != 1 {
		t.Errorf("want the call run again after the user's new message, got %d runs", tool.runs)
	}
}

func refusedEchoCall(number int) ProviderReply {
	reply := echoCall(`{"text":"hi","request_id":"0"}`)
	reply.ToolCalls[0].ID = fmt.Sprintf("call-%d", number)

	return reply
}

func TestWriteReplyAnswersAWaitingCallWhenItEndsForRepeating(t *testing.T) {
	replies := []ProviderReply{}

	for number := range 5 {
		replies = append(replies, refusedEchoCall(number))
	}

	postCall := ToolCall{ID: "call-post", ToolName: "post", InputJSON: `{"text":"post"}`}
	last := &replies[len(replies)-1]
	last.ToolCalls = append(last.ToolCalls, postCall)

	request := testRequest(&TestProvider{Replies: replies}, &echoTool{})
	request.Tools = append(request.Tools, &postTool{})
	request.NeedsApproval = onlyPostNeedsApproval

	result, err := WriteReply(context.Background(), request, func(ReplyEvent) {})
	if !errors.Is(err, ErrRepeatedCall) {
		t.Fatalf("want the reply ended for repeating, got %v", err)
	}

	if len(result.WaitingToolCalls) != 0 {
		t.Errorf("want no call left waiting, got %+v", result.WaitingToolCalls)
	}

	answered := false

	for _, message := range result.NewMessages {
		if message.ToolCallID == postCall.ID && message.Text == notRunAfterRepeatsText {
			answered = true
		}
	}

	if !answered {
		t.Errorf("want the waiting call answered as not run, got %+v", result.NewMessages)
	}
}

func TestWriteReplyCountsFailuresAcrossACutAnswer(t *testing.T) {
	cutAnswer := ProviderReply{Text: "Trying again, ", FinishReason: FinishedTokenLimit}

	provider := &TestProvider{Replies: []ProviderReply{
		refusedEchoCall(0),
		refusedEchoCall(1),
		cutAnswer,
		refusedEchoCall(2),
		answer("Done"),
	}}

	result, err := WriteReply(context.Background(), testRequest(provider, &echoTool{}), func(ReplyEvent) {})
	if err != nil {
		t.Fatalf("WriteReply: %v", err)
	}

	refusedAsRepeat := false

	for _, message := range result.NewMessages {
		if message.ToolCallID == "call-2" && strings.Contains(message.Text, "already failed 2 times") {
			refusedAsRepeat = true
		}
	}

	if !refusedAsRepeat {
		t.Errorf("want the third call refused as a repeat, got %+v", result.NewMessages)
	}
}
