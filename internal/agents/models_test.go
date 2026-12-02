// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func modelListServer(t *testing.T, path string, body string, recorded *recordedRequest) *httptest.Server {
	handler := func(w http.ResponseWriter, r *http.Request) {
		recorded.path = r.URL.Path
		recorded.authorization = r.Header.Get("Authorization")
		recorded.apiKey = r.Header.Get("X-Api-Key")

		if r.URL.Path != path {
			http.NotFound(w, r)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, body)
	}

	server := httptest.NewServer(http.HandlerFunc(handler))
	t.Cleanup(server.Close)

	return server
}

func TestOpenAICompatibleServerListsItsModels(t *testing.T) {
	recorded := &recordedRequest{}
	body := `{"object":"list","data":[{"id":"qwen3:8b","object":"model","created":1,"owned_by":"library"},{"id":"llama3.3","object":"model","created":1,"owned_by":"library"},{"id":"qwen3:8b","object":"model","created":1,"owned_by":"library"}]}`
	server := modelListServer(t, "/v1/models", body, recorded)

	models, err := ListModels(context.Background(), ProviderKindOpenAICompatible, server.URL+"/v1", "local-key")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}

	if !slices.Equal(modelNames(models), []string{"llama3.3", "qwen3:8b"}) {
		t.Errorf("want the models sorted once each, got %v", models)
	}

	if recorded.authorization != "Bearer local-key" {
		t.Errorf("want the API key sent, got %q", recorded.authorization)
	}
}

func TestAnthropicListsItsModels(t *testing.T) {
	recorded := &recordedRequest{}
	body := `{"data":[{"id":"claude-sonnet-5-5","type":"model","display_name":"Claude Sonnet 5.5","created_at":"2026-01-01T00:00:00Z","max_input_tokens":1000000},{"id":"claude-haiku-5-5","type":"model","display_name":"Claude Haiku 5.5","created_at":"2026-01-01T00:00:00Z","max_input_tokens":200000}],"has_more":false,"first_id":"claude-sonnet-5-5","last_id":"claude-haiku-5-5"}`
	server := modelListServer(t, "/v1/models", body, recorded)

	models, err := ListModels(context.Background(), ProviderKindAnthropic, server.URL, "anthropic-key")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}

	want := []ModelInfo{{Name: "claude-haiku-5-5", ContextTokens: 200000}, {Name: "claude-sonnet-5-5", ContextTokens: 1000000}}
	if !slices.Equal(models, want) {
		t.Errorf("want both models sorted with their sizes, got %v", models)
	}

	if recorded.apiKey != "anthropic-key" {
		t.Errorf("want the API key sent, got %q", recorded.apiKey)
	}
}

func TestListModelsReportsAProviderError(t *testing.T) {
	recorded := &recordedRequest{}
	server := modelListServer(t, "/elsewhere", `{}`, recorded)

	_, err := ListModels(context.Background(), ProviderKindOpenAICompatible, server.URL+"/v1", "")
	if err == nil {
		t.Fatal("want an error when the server has no model list")
	}
}

func modelNames(models []ModelInfo) []string {
	names := []string{}

	for _, model := range models {
		names = append(names, model.Name)
	}

	return names
}

const localModelList = `{"object":"list","data":[{"id":"qwen3:8b","object":"model"},{"id":"llama3.3","object":"model"}]}`

func TestOpenRouterListsEachModelsContextLength(t *testing.T) {
	routes := map[string]contextServerRoute{
		"/api/v1/models": {http.MethodGet, `{"data":[{"id":"small/model","context_length":8192},{"id":"anthropic/claude-sonnet-4.5","context_length":1000000},{"id":"no/size"}]}`},
	}
	server := contextServer(t, routes, nil)

	models, err := ListModels(context.Background(), ProviderKindOpenRouter, server.URL+"/api/v1", "key")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}

	want := []ModelInfo{{Name: "anthropic/claude-sonnet-4.5", ContextTokens: 1000000}, {Name: "no/size"}, {Name: "small/model", ContextTokens: 8192}}
	if !slices.Equal(models, want) {
		t.Errorf("want each model with its size, got %v", models)
	}
}

func TestALlamaCppServerGivesEveryModelTheSizeItRunsWith(t *testing.T) {
	routes := map[string]contextServerRoute{
		"/v1/models": {http.MethodGet, localModelList},
		"/props":     {http.MethodGet, `{"default_generation_settings":{"n_ctx":16384}}`},
	}
	server := contextServer(t, routes, nil)

	models, err := ListModels(context.Background(), ProviderKindOpenAICompatible, server.URL+"/v1", "")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}

	want := []ModelInfo{{Name: "llama3.3", ContextTokens: 16384}, {Name: "qwen3:8b", ContextTokens: 16384}}
	if !slices.Equal(models, want) {
		t.Errorf("want the server's size on every model, got %v", models)
	}
}

func TestAnOllamaServerGivesOnlyTheSizesItKnows(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")

		switch r.URL.Path {
		case "/v1/models":
			fmt.Fprint(w, localModelList)
		case "/api/show":
			body := map[string]string{}
			_ = json.NewDecoder(r.Body).Decode(&body)

			if body["model"] == "qwen3:8b" {
				fmt.Fprint(w, `{"parameters":"num_ctx 32768"}`)
				return
			}

			fmt.Fprint(w, `{"parameters":"stop \"<|eot_id|>\"","model_info":{"llama.context_length":131072}}`)
		default:
			http.NotFound(w, r)
		}
	}

	server := httptest.NewServer(http.HandlerFunc(handler))
	t.Cleanup(server.Close)

	models, err := ListModels(context.Background(), ProviderKindOpenAICompatible, server.URL+"/v1", "")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}

	want := []ModelInfo{{Name: "llama3.3"}, {Name: "qwen3:8b", ContextTokens: 32768}}
	if !slices.Equal(models, want) {
		t.Errorf("want only the size Ollama runs qwen3:8b with, not llama3.3's trained size, got %v", models)
	}
}

func TestALocalServerWithoutSizesStillListsItsModels(t *testing.T) {
	recorded := &recordedRequest{}
	server := modelListServer(t, "/v1/models", localModelList, recorded)

	models, err := ListModels(context.Background(), ProviderKindOpenAICompatible, server.URL+"/v1", "")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}

	want := []ModelInfo{{Name: "llama3.3"}, {Name: "qwen3:8b"}}
	if !slices.Equal(models, want) {
		t.Errorf("want the models without sizes, got %v", models)
	}
}

// llamaCppRouterModels is how llama.cpp serving several models lists them:
// each with its size, and the loaded one with what it runs with in meta.
const llamaCppRouterModels = `{"object":"list","data":[
	{"id":"lfm3-1.7b","object":"model","owned_by":"llamacpp","context_length":262144,"meta":{"n_ctx":262144,"n_ctx_train":262144},"max_model_len":262144},
	{"id":"qwen3.8-27b-iq3-s-mtp","object":"model","owned_by":"llamacpp","context_length":80128,"max_model_len":80128},
	{"id":"qwen3-8b-zerozero","object":"model","owned_by":"llamacpp","context_length":32768,"max_model_len":32768}]}`

func TestALlamaCppServerWithSeveralModelsListsEachSize(t *testing.T) {
	handler := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.Error(w, "", http.StatusMethodNotAllowed)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, llamaCppRouterModels)
	}

	server := httptest.NewServer(http.HandlerFunc(handler))
	t.Cleanup(server.Close)

	models, err := ListModels(context.Background(), ProviderKindOpenAICompatible, server.URL+"/v1", "")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}

	want := []ModelInfo{
		{Name: "lfm3-1.7b", ContextTokens: 262144},
		{Name: "qwen3-8b-zerozero", ContextTokens: 32768},
		{Name: "qwen3.8-27b-iq3-s-mtp", ContextTokens: 80128},
	}

	if !slices.Equal(models, want) {
		t.Errorf("want each model's own size from the list, got %v", models)
	}

	tokens, err := LookupContextTokens(context.Background(), ProviderKindOpenAICompatible, server.URL+"/v1", "", "qwen3.8-27b-iq3-s-mtp")
	if err != nil || tokens != 80128 {
		t.Errorf("want a reply to use the same 80128, got %d (%v)", tokens, err)
	}
}

func TestTheSizeAModelRunsWithComesBeforeTheSizeItCouldHave(t *testing.T) {
	routes := map[string]contextServerRoute{
		"/v1/models": {http.MethodGet, `{"data":[
			{"id":"loaded","context_length":131072,"meta":{"n_ctx":16384,"n_ctx_train":131072}},
			{"id":"trained-only","meta":{"n_ctx_train":131072}},
			{"id":"vllm","max_model_len":8192},
			{"id":"other","context_window":65536}]}`},
	}
	server := contextServer(t, routes, nil)

	models, err := ListModels(context.Background(), ProviderKindOpenAICompatible, server.URL+"/v1", "")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}

	want := []ModelInfo{
		{Name: "loaded", ContextTokens: 16384},
		{Name: "other", ContextTokens: 65536},
		{Name: "trained-only"},
		{Name: "vllm", ContextTokens: 8192},
	}

	if !slices.Equal(models, want) {
		t.Errorf("want the running size first and never the trained one, got %v", models)
	}
}
