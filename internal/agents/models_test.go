// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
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

	if !slices.Equal(models, []string{"llama3.3", "qwen3:8b"}) {
		t.Errorf("want the models sorted once each, got %v", models)
	}

	if recorded.authorization != "Bearer local-key" {
		t.Errorf("want the API key sent, got %q", recorded.authorization)
	}
}

func TestAnthropicListsItsModels(t *testing.T) {
	recorded := &recordedRequest{}
	body := `{"data":[{"id":"claude-sonnet-5-5","type":"model","display_name":"Claude Sonnet 5.5","created_at":"2026-01-01T00:00:00Z"},{"id":"claude-haiku-5-5","type":"model","display_name":"Claude Haiku 5.5","created_at":"2026-01-01T00:00:00Z"}],"has_more":false,"first_id":"claude-sonnet-5-5","last_id":"claude-haiku-5-5"}`
	server := modelListServer(t, "/v1/models", body, recorded)

	models, err := ListModels(context.Background(), ProviderKindAnthropic, server.URL, "anthropic-key")
	if err != nil {
		t.Fatalf("ListModels: %v", err)
	}

	if !slices.Equal(models, []string{"claude-haiku-5-5", "claude-sonnet-5-5"}) {
		t.Errorf("want both models sorted, got %v", models)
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
