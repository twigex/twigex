// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

type contextServerRoute struct {
	method string
	body   string
}

func contextServer(t *testing.T, routes map[string]contextServerRoute, sentBodies map[string]string) *httptest.Server {
	handler := func(w http.ResponseWriter, r *http.Request) {
		route, found := routes[r.URL.Path]
		if !found || route.method != r.Method {
			http.NotFound(w, r)
			return
		}

		if sentBodies != nil {
			body, _ := io.ReadAll(r.Body)
			sentBodies[r.URL.Path] = string(body)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(route.body))
	}

	server := httptest.NewServer(http.HandlerFunc(handler))
	t.Cleanup(server.Close)

	return server
}

func TestLlamaCppReportsTheSizeItRunsWith(t *testing.T) {
	routes := map[string]contextServerRoute{
		"/props": {http.MethodGet, `{"default_generation_settings":{"n_ctx":16384}}`},
	}
	server := contextServer(t, routes, nil)

	tokens, err := LookupContextTokens(context.Background(), ProviderKindOpenAICompatible, server.URL+"/v1", "", "llama")
	if err != nil {
		t.Fatalf("LookupContextTokens: %v", err)
	}

	if tokens != 16384 {
		t.Errorf("want 16384, got %d", tokens)
	}
}

func TestOllamaReportsTheModelsNumCtx(t *testing.T) {
	sentBodies := map[string]string{}
	routes := map[string]contextServerRoute{
		"/api/show": {http.MethodPost, `{"parameters":"stop                           \"<|eot_id|>\"\nnum_ctx                        32768"}`},
	}
	server := contextServer(t, routes, sentBodies)

	tokens, err := LookupContextTokens(context.Background(), ProviderKindOpenAICompatible, server.URL+"/v1/", "", "llama3.3")
	if err != nil {
		t.Fatalf("LookupContextTokens: %v", err)
	}

	if tokens != 32768 {
		t.Errorf("want 32768, got %d", tokens)
	}

	sent := map[string]string{}
	_ = json.Unmarshal([]byte(sentBodies["/api/show"]), &sent)

	if sent["model"] != "llama3.3" {
		t.Errorf("want the model asked about, sent %q", sentBodies["/api/show"])
	}
}

func TestOllamaWithoutNumCtxReportsNothing(t *testing.T) {
	routes := map[string]contextServerRoute{
		"/api/show": {http.MethodPost, `{"parameters":"stop \"<|eot_id|>\"","model_info":{"llama.context_length":131072}}`},
	}
	server := contextServer(t, routes, nil)

	tokens, err := LookupContextTokens(context.Background(), ProviderKindOpenAICompatible, server.URL+"/v1", "", "llama3.3")
	if err != nil {
		t.Fatalf("LookupContextTokens: %v", err)
	}

	if tokens != 0 {
		t.Errorf("want nothing reported rather than the trained size, got %d", tokens)
	}
}

func TestOpenRouterReportsEachModelsContextLength(t *testing.T) {
	routes := map[string]contextServerRoute{
		"/api/v1/models": {http.MethodGet, `{"data":[{"id":"small/model","context_length":8192},{"id":"anthropic/claude-sonnet-4.5","context_length":1000000}]}`},
	}
	server := contextServer(t, routes, nil)

	tokens, err := LookupContextTokens(context.Background(), ProviderKindOpenRouter, server.URL+"/api/v1", "key", "anthropic/claude-sonnet-4.5")
	if err != nil {
		t.Fatalf("LookupContextTokens: %v", err)
	}

	if tokens != 1000000 {
		t.Errorf("want 1000000, got %d", tokens)
	}

	unknown, err := LookupContextTokens(context.Background(), ProviderKindOpenRouter, server.URL+"/api/v1", "key", "missing/model")
	if err != nil || unknown != 0 {
		t.Errorf("want nothing for a model not listed, got %d (%v)", unknown, err)
	}
}

func TestAnthropicReportsMaxInputTokens(t *testing.T) {
	routes := map[string]contextServerRoute{
		"/v1/models/claude-sonnet-5-5": {http.MethodGet, `{"id":"claude-sonnet-5-5","type":"model","max_input_tokens":1000000,"max_tokens":128000}`},
	}
	server := contextServer(t, routes, nil)

	tokens, err := LookupContextTokens(context.Background(), ProviderKindAnthropic, server.URL+"/", "key", "claude-sonnet-5-5")
	if err != nil {
		t.Fatalf("LookupContextTokens: %v", err)
	}

	if tokens != 1000000 {
		t.Errorf("want 1000000, got %d", tokens)
	}
}

func TestOpenRouterReadsOneModelAndFallsBackToTheList(t *testing.T) {
	routes := map[string]contextServerRoute{
		"/api/v1/model/anthropic/claude-sonnet-5.5": {http.MethodGet, `{"data":{"id":"anthropic/claude-sonnet-5.5","top_provider":{"max_completion_tokens":64000}}}`},
		"/api/v1/models": {http.MethodGet, `{"data":[{"id":"anthropic/claude-sonnet-5.5","top_provider":{"max_completion_tokens":1}},{"id":"open/model:free","top_provider":{"max_completion_tokens":4096}}]}`},
	}
	server := contextServer(t, routes, nil)

	cases := []struct {
		model string
		want  int
	}{
		{"anthropic/claude-sonnet-5.5", 64000},
		{"open/model:free", 4096},
		{"missing/model", 0},
	}

	for _, c := range cases {
		tokens, err := LookupOutputTokens(context.Background(), ProviderKindOpenRouter, server.URL+"/api/v1", "key", c.model)
		if err != nil || tokens != c.want {
			t.Errorf("%s: want %d, got %d (%v)", c.model, c.want, tokens, err)
		}
	}
}

func TestProvidersReportTheMostAModelCanWrite(t *testing.T) {
	routes := map[string]contextServerRoute{
		"/v1/models/claude-sonnet-5-5": {http.MethodGet, `{"id":"claude-sonnet-5-5","type":"model","max_input_tokens":1000000,"max_tokens":128000}`},
		"/api/v1/models":               {http.MethodGet, `{"data":[{"id":"open/model","top_provider":{"max_completion_tokens":null}},{"id":"anthropic/claude-sonnet-5.5","top_provider":{"max_completion_tokens":64000}}]}`},
	}
	server := contextServer(t, routes, nil)

	cases := []struct {
		kind    string
		baseURL string
		model   string
		want    int
	}{
		{ProviderKindAnthropic, server.URL + "/", "claude-sonnet-5-5", 128000},
		{ProviderKindOpenRouter, server.URL + "/api/v1", "anthropic/claude-sonnet-5.5", 64000},
		{ProviderKindOpenRouter, server.URL + "/api/v1", "open/model", 0},
		{ProviderKindOpenAI, "http://127.0.0.1:1", "gpt-5", 0},
	}

	for _, c := range cases {
		tokens, err := LookupOutputTokens(context.Background(), c.kind, c.baseURL, "key", c.model)
		if err != nil || tokens != c.want {
			t.Errorf("%s %s: want %d, got %d (%v)", c.kind, c.model, c.want, tokens, err)
		}
	}
}

func TestOpenAIReportsNoContextSize(t *testing.T) {
	tokens, err := LookupContextTokens(context.Background(), ProviderKindOpenAI, "http://127.0.0.1:1", "key", "gpt-5")
	if err != nil || tokens != 0 {
		t.Errorf("want nothing and no request, got %d (%v)", tokens, err)
	}
}
