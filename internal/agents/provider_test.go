// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type recordedRequest struct {
	path          string
	authorization string
	apiKey        string
	body          map[string]any
}

func streamingServer(t *testing.T, stream string, recorded *recordedRequest) *httptest.Server {
	handler := func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}

		recorded.path = r.URL.Path
		recorded.authorization = r.Header.Get("Authorization")
		recorded.apiKey = r.Header.Get("X-Api-Key")

		err = json.Unmarshal(bodyBytes, &recorded.body)
		if err != nil {
			t.Errorf("decode request body: %v", err)
		}

		w.Header().Set("Content-Type", "text/event-stream")
		fmt.Fprint(w, stream)
	}

	server := httptest.NewServer(http.HandlerFunc(handler))
	t.Cleanup(server.Close)

	return server
}

func collectText(texts *[]string) func(text string) {
	return func(text string) {
		*texts = append(*texts, text)
	}
}

const openAIStream = `data: {"id":"1","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"role":"assistant","content":"Let me check"},"finish_reason":null}]}

data: {"id":"1","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"echo","arguments":"{\"text\":"}}]},"finish_reason":null}]}

data: {"id":"1","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"hi\"}"}}]},"finish_reason":null}]}

data: {"id":"1","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}

data: {"id":"1","object":"chat.completion.chunk","created":1,"model":"m","choices":[],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}

data: [DONE]

`

func TestOpenAIProviderReadsTextAndToolCalls(t *testing.T) {
	recorded := &recordedRequest{}
	server := streamingServer(t, openAIStream, recorded)
	provider := NewOpenAIProvider(ProviderKindOpenAICompatible, server.URL, "test-key")
	texts := []string{}

	request := ProviderRequest{
		Model:        "test-model",
		Instructions: "Be brief.",
		Messages:     []Message{{Role: RoleUser, Text: "Hello"}},
		Tools:        []ToolDefinition{(&echoTool{}).Definition()},
	}

	reply, err := provider.StreamReply(context.Background(), request, collectText(&texts))
	if err != nil {
		t.Fatalf("StreamReply: %v", err)
	}

	if reply.Text != "Let me check" {
		t.Errorf("want text %q, got %q", "Let me check", reply.Text)
	}

	if len(reply.ToolCalls) != 1 {
		t.Fatalf("want 1 tool call, got %d", len(reply.ToolCalls))
	}

	toolCall := reply.ToolCalls[0]
	if toolCall.ID != "call_1" || toolCall.ToolName != "echo" || toolCall.InputJSON != `{"text":"hi"}` {
		t.Errorf("unexpected tool call: %+v", toolCall)
	}

	if reply.FinishReason != FinishedToolCalls {
		t.Errorf("want finish reason %s, got %s", FinishedToolCalls, reply.FinishReason)
	}

	if reply.TokenUsage.InputTokens != 10 || reply.TokenUsage.OutputTokens != 5 {
		t.Errorf("unexpected token usage: %+v", reply.TokenUsage)
	}

	if strings.Join(texts, "") != "Let me check" {
		t.Errorf("want streamed text %q, got %q", "Let me check", strings.Join(texts, ""))
	}

	if recorded.authorization != "Bearer test-key" {
		t.Errorf("want the API key sent, got %q", recorded.authorization)
	}
}

func TestOpenAIProviderEstimatesTokensTheServerDoesNotReport(t *testing.T) {
	withoutUsage := strings.Replace(openAIStream, `,"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}`, "", 1)

	server := streamingServer(t, withoutUsage, &recordedRequest{})
	provider := NewOpenAIProvider(ProviderKindOpenAICompatible, server.URL, "test-key")

	request := ProviderRequest{
		Model:        "test-model",
		Instructions: strings.Repeat("Be brief. ", 40),
		Messages:     []Message{{Role: RoleUser, Text: "Hello"}},
	}

	reply, err := provider.StreamReply(context.Background(), request, func(string) {})
	if err != nil {
		t.Fatalf("StreamReply: %v", err)
	}

	if reply.TokenUsage.InputTokens != 101 {
		t.Errorf("want 101 input tokens estimated, got %d", reply.TokenUsage.InputTokens)
	}

	if reply.TokenUsage.OutputTokens != 7 {
		t.Errorf("want 7 output tokens estimated, got %d", reply.TokenUsage.OutputTokens)
	}
}

func TestOpenAIMessagesKeepToolCallsAndResults(t *testing.T) {
	messages := []Message{
		{Role: RoleUser, Text: "Hello"},
		{Role: RoleAgent, ToolCalls: []ToolCall{{ID: "call_1", ToolName: "echo", InputJSON: `{}`}}},
		{Role: RoleToolResult, Text: "result", ToolCallID: "call_1"},
	}

	openAIMessages := openAIMessages("Be brief.", messages)

	if len(openAIMessages) != 4 {
		t.Fatalf("want 4 messages (instructions + 3), got %d", len(openAIMessages))
	}

	if openAIMessages[0].OfSystem == nil {
		t.Error("want the instructions as a system message")
	}

	agentMessage := openAIMessages[2].OfAssistant
	if agentMessage == nil || len(agentMessage.ToolCalls) != 1 {
		t.Fatalf("want an agent message with 1 tool call, got %+v", openAIMessages[2])
	}

	if openAIMessages[3].OfTool == nil {
		t.Error("want the tool result as a tool message")
	}
}

const anthropicStream = `event: message_start
data: {"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"m","content":[],"stop_reason":null,"usage":{"input_tokens":10,"output_tokens":1}}}

event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"Let me check"}}

event: content_block_stop
data: {"type":"content_block_stop","index":0}

event: content_block_start
data: {"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"toolu_1","name":"echo","input":{}}}

event: content_block_delta
data: {"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{\"text\":\"hi\"}"}}

event: content_block_stop
data: {"type":"content_block_stop","index":1}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":5}}

event: message_stop
data: {"type":"message_stop"}

`

func TestAnthropicProviderReadsTextAndToolCalls(t *testing.T) {
	recorded := &recordedRequest{}
	server := streamingServer(t, anthropicStream, recorded)
	provider := NewAnthropicProvider(server.URL+"/", "test-key")
	texts := []string{}

	request := ProviderRequest{
		Model:        "test-model",
		Instructions: "Be brief.",
		Messages:     []Message{{Role: RoleUser, Text: "Hello"}},
		Tools:        []ToolDefinition{(&echoTool{}).Definition()},
	}

	reply, err := provider.StreamReply(context.Background(), request, collectText(&texts))
	if err != nil {
		t.Fatalf("StreamReply: %v", err)
	}

	if reply.Text != "Let me check" {
		t.Errorf("want text %q, got %q", "Let me check", reply.Text)
	}

	if len(reply.ToolCalls) != 1 {
		t.Fatalf("want 1 tool call, got %d", len(reply.ToolCalls))
	}

	toolCall := reply.ToolCalls[0]
	if toolCall.ID != "toolu_1" || toolCall.ToolName != "echo" || toolCall.InputJSON != `{"text":"hi"}` {
		t.Errorf("unexpected tool call: %+v", toolCall)
	}

	if reply.FinishReason != FinishedToolCalls {
		t.Errorf("want finish reason %s, got %s", FinishedToolCalls, reply.FinishReason)
	}

	if reply.TokenUsage.InputTokens != 10 || reply.TokenUsage.OutputTokens != 5 {
		t.Errorf("unexpected token usage: %+v", reply.TokenUsage)
	}

	if strings.Join(texts, "") != "Let me check" {
		t.Errorf("want streamed text %q, got %q", "Let me check", strings.Join(texts, ""))
	}

	if recorded.apiKey != "test-key" {
		t.Errorf("want the API key sent, got %q", recorded.apiKey)
	}

	if recorded.body["system"] == nil {
		t.Error("want the instructions sent as the system prompt")
	}
}

func TestAnthropicMessagesGroupToolResults(t *testing.T) {
	messages := []Message{
		{Role: RoleUser, Text: "Hello"},
		{Role: RoleAgent, ToolCalls: []ToolCall{
			{ID: "toolu_1", ToolName: "echo", InputJSON: `{"text":"a"}`},
			{ID: "toolu_2", ToolName: "echo", InputJSON: `{"text":"b"}`},
		}},
		{Role: RoleToolResult, Text: "a", ToolCallID: "toolu_1"},
		{Role: RoleToolResult, Text: "b", ToolCallID: "toolu_2"},
	}

	anthropicMessages := anthropicMessages(messages)

	if len(anthropicMessages) != 3 {
		t.Fatalf("want 3 messages (user, agent, both results), got %d", len(anthropicMessages))
	}

	resultsMessage := anthropicMessages[2]
	if len(resultsMessage.Content) != 2 {
		t.Errorf("want both tool results in one message, got %d blocks", len(resultsMessage.Content))
	}
}

func TestNewProviderKinds(t *testing.T) {
	cases := []struct {
		name    string
		kind    string
		baseURL string
		wantErr bool
	}{
		{"openrouter", ProviderKindOpenRouter, "", false},
		{"openai", ProviderKindOpenAI, "", false},
		{"anthropic", ProviderKindAnthropic, "", false},
		{"compatible with url", ProviderKindOpenAICompatible, "http://localhost:11434/v1", false},
		{"compatible without url", ProviderKindOpenAICompatible, "", true},
		{"unknown kind", "something_else", "", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := NewProvider(tc.kind, tc.baseURL, "key")

			gotErr := err != nil
			if gotErr != tc.wantErr {
				t.Fatalf("want error %v, got %v", tc.wantErr, err)
			}
		})
	}
}

func TestAnthropicProviderAsksForCachingAndCountsCachedTokens(t *testing.T) {
	cachedUsage := `"usage":{"input_tokens":10,"cache_read_input_tokens":900,"cache_creation_input_tokens":90,"output_tokens":1}`
	stream := strings.Replace(anthropicStream, `"usage":{"input_tokens":10,"output_tokens":1}`, cachedUsage, 1)

	recorded := &recordedRequest{}
	server := streamingServer(t, stream, recorded)
	provider := NewAnthropicProvider(server.URL+"/", "test-key")

	request := ProviderRequest{
		Model:    "test-model",
		Messages: []Message{{Role: RoleUser, Text: "Hello"}},
	}

	reply, err := provider.StreamReply(context.Background(), request, func(string) {})
	if err != nil {
		t.Fatalf("StreamReply: %v", err)
	}

	cacheControl, _ := recorded.body["cache_control"].(map[string]any)
	if cacheControl["type"] != "ephemeral" {
		t.Errorf("want caching asked for, got cache_control %v", recorded.body["cache_control"])
	}

	want := TokenUsage{InputTokens: 1000, OutputTokens: 5, CacheReadTokens: 900, CacheWriteTokens: 90}
	if reply.TokenUsage != want {
		t.Errorf("want token usage %+v, got %+v", want, reply.TokenUsage)
	}
}

func openAICacheRequest(t *testing.T, kind string, model string) (recordedRequest, ProviderReply) {
	t.Helper()

	cachedUsage := `"usage":{"prompt_tokens":1000,"completion_tokens":5,"total_tokens":1005,"prompt_tokens_details":{"cached_tokens":900,"cache_write_tokens":90}}`
	stream := strings.Replace(openAIStream, `"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}`, cachedUsage, 1)

	recorded := recordedRequest{}
	server := streamingServer(t, stream, &recorded)
	provider := NewOpenAIProvider(kind, server.URL, "test-key")

	request := ProviderRequest{
		Model:    model,
		Messages: []Message{{Role: RoleUser, Text: "Hello"}},
		CacheKey: "thread-1",
	}

	reply, err := provider.StreamReply(context.Background(), request, func(string) {})
	if err != nil {
		t.Fatalf("StreamReply: %v", err)
	}

	return recorded, reply
}

func TestOpenRouterAsksClaudeModelsToCache(t *testing.T) {
	for _, model := range []string{"anthropic/claude-sonnet-4.5", "~anthropic/claude-sonnet-latest"} {
		recorded, _ := openAICacheRequest(t, ProviderKindOpenRouter, model)

		cacheControl, _ := recorded.body["cache_control"].(map[string]any)
		if cacheControl["type"] != "ephemeral" {
			t.Errorf("%s: want caching asked for, got cache_control %v", model, recorded.body["cache_control"])
		}

		if recorded.body["prompt_cache_key"] != "thread-1" {
			t.Errorf("%s: want the thread as cache key, got %v", model, recorded.body["prompt_cache_key"])
		}
	}
}

func TestOpenRouterLeavesOtherModelsToCacheByThemselves(t *testing.T) {
	recorded, _ := openAICacheRequest(t, ProviderKindOpenRouter, "openai/gpt-5")

	_, sent := recorded.body["cache_control"]
	if sent {
		t.Errorf("want no cache_control for a model that is not Claude, got %v", recorded.body["cache_control"])
	}
}

func TestOpenAISendsTheCacheKey(t *testing.T) {
	recorded, _ := openAICacheRequest(t, ProviderKindOpenAI, "gpt-5")

	if recorded.body["prompt_cache_key"] != "thread-1" {
		t.Errorf("want the thread as cache key, got %v", recorded.body["prompt_cache_key"])
	}

	_, sent := recorded.body["cache_control"]
	if sent {
		t.Error("want no cache_control sent to OpenAI")
	}
}

func TestOpenAICompatibleServersGetNoCacheFields(t *testing.T) {
	recorded, _ := openAICacheRequest(t, ProviderKindOpenAICompatible, "anthropic/claude-sonnet-4.5")

	for _, field := range []string{"prompt_cache_key", "cache_control"} {
		_, sent := recorded.body[field]
		if sent {
			t.Errorf("want no %s sent to an unknown server, got %v", field, recorded.body[field])
		}
	}
}

func TestOpenAIProviderReadsCachedTokens(t *testing.T) {
	_, reply := openAICacheRequest(t, ProviderKindOpenRouter, "anthropic/claude-sonnet-4.5")

	want := TokenUsage{InputTokens: 1000, OutputTokens: 5, CacheReadTokens: 900, CacheWriteTokens: 90}
	if reply.TokenUsage != want {
		t.Errorf("want token usage %+v, got %+v", want, reply.TokenUsage)
	}
}

func TestProvidersSendTheOutputLimitInTheirOwnField(t *testing.T) {
	cases := []struct {
		kind       string
		field      string
		otherField string
	}{
		{ProviderKindOpenRouter, "max_tokens", "max_completion_tokens"},
		{ProviderKindOpenAI, "max_completion_tokens", "max_tokens"},
	}

	for _, c := range cases {
		recorded := recordedRequest{}
		server := streamingServer(t, openAIStream, &recorded)
		provider := NewOpenAIProvider(c.kind, server.URL, "test-key")

		request := ProviderRequest{
			Model:           "test-model",
			Messages:        []Message{{Role: RoleUser, Text: "Hello"}},
			MaxOutputTokens: 32000,
		}

		_, err := provider.StreamReply(context.Background(), request, func(string) {})
		if err != nil {
			t.Fatalf("%s: StreamReply: %v", c.kind, err)
		}

		_, sentOther := recorded.body[c.otherField]
		if recorded.body[c.field] != float64(32000) || sentOther {
			t.Errorf("%s: want only %s sent, got %v", c.kind, c.field, recorded.body)
		}
	}

	for _, outputTokens := range []int{0, 64000} {
		recorded := &recordedRequest{}
		server := streamingServer(t, anthropicStream, recorded)
		provider := NewAnthropicProvider(server.URL+"/", "test-key")

		request := ProviderRequest{
			Model:           "test-model",
			Messages:        []Message{{Role: RoleUser, Text: "Hello"}},
			MaxOutputTokens: outputTokens,
		}

		_, err := provider.StreamReply(context.Background(), request, func(string) {})
		if err != nil {
			t.Fatalf("StreamReply: %v", err)
		}

		want := float64(max(outputTokens, anthropicDefaultOutputTokens))
		if recorded.body["max_tokens"] != want {
			t.Errorf("want max_tokens %v, got %v", want, recorded.body["max_tokens"])
		}
	}
}
