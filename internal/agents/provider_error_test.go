// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func errorServer(t *testing.T, statusCode int, body string) *httptest.Server {
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		fmt.Fprint(w, body)
	}

	server := httptest.NewServer(http.HandlerFunc(handler))
	t.Cleanup(server.Close)

	return server
}

func providerProblem(t *testing.T, err error) ProviderProblem {
	t.Helper()

	var providerErr *ProviderError
	if !errors.As(err, &providerErr) {
		t.Fatalf("want a ProviderError, got %v", err)
	}

	return providerErr.Problem
}

func helloRequest() ProviderRequest {
	return ProviderRequest{
		Model:    "test-model",
		Messages: []Message{{Role: RoleUser, Text: "Hello"}},
	}
}

func TestOpenAIProviderNamesAWrongKey(t *testing.T) {
	server := errorServer(t, http.StatusUnauthorized, `{"error":{"message":"Incorrect API key","type":"invalid_request_error","code":"invalid_api_key"}}`)
	provider := NewOpenAIProvider(ProviderKindOpenAICompatible, server.URL, "wrong-key")

	_, err := provider.StreamReply(context.Background(), helloRequest(), func(string) {})

	problem := providerProblem(t, err)
	if problem != ProblemKey {
		t.Errorf("want %s, got %s", ProblemKey, problem)
	}
}

func TestOpenAIProviderNamesATooLongConversation(t *testing.T) {
	server := errorServer(t, http.StatusBadRequest, `{"error":{"message":"maximum context length","type":"invalid_request_error","code":"context_length_exceeded"}}`)
	provider := NewOpenAIProvider(ProviderKindOpenAICompatible, server.URL, "test-key")

	_, err := provider.StreamReply(context.Background(), helloRequest(), func(string) {})

	problem := providerProblem(t, err)
	if problem != ProblemTooLong {
		t.Errorf("want %s, got %s", ProblemTooLong, problem)
	}
}

func TestAnthropicProviderNamesATooLongConversation(t *testing.T) {
	server := errorServer(t, http.StatusBadRequest, `{"type":"error","error":{"type":"invalid_request_error","message":"prompt is too long: 210000 tokens > 200000 maximum"}}`)
	provider := NewAnthropicProvider(server.URL, "test-key")

	_, err := provider.StreamReply(context.Background(), helloRequest(), func(string) {})

	problem := providerProblem(t, err)
	if problem != ProblemTooLong {
		t.Errorf("want %s, got %s", ProblemTooLong, problem)
	}
}

func TestAnthropicProviderNamesAMissingModel(t *testing.T) {
	server := errorServer(t, http.StatusNotFound, `{"type":"error","error":{"type":"not_found_error","message":"model: test-model"}}`)
	provider := NewAnthropicProvider(server.URL, "test-key")

	_, err := provider.StreamReply(context.Background(), helloRequest(), func(string) {})

	problem := providerProblem(t, err)
	if problem != ProblemModel {
		t.Errorf("want %s, got %s", ProblemModel, problem)
	}
}

func TestProviderUnreachableIsUnavailable(t *testing.T) {
	server := errorServer(t, http.StatusOK, "")
	server.Close()

	provider := NewOpenAIProvider(ProviderKindOpenAICompatible, server.URL, "test-key")

	_, err := provider.StreamReply(context.Background(), helloRequest(), func(string) {})

	problem := providerProblem(t, err)
	if problem != ProblemUnavailable {
		t.Errorf("want %s, got %s", ProblemUnavailable, problem)
	}
}

func TestStoppedReplyIsNotAProviderProblem(t *testing.T) {
	server := errorServer(t, http.StatusOK, "")
	provider := NewOpenAIProvider(ProviderKindOpenAICompatible, server.URL, "test-key")

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := provider.StreamReply(ctx, helloRequest(), func(string) {})

	var providerErr *ProviderError
	if errors.As(err, &providerErr) {
		t.Errorf("want the cancellation passed on, got %v", err)
	}
}

func TestStatusProblems(t *testing.T) {
	cases := map[int]ProviderProblem{
		http.StatusUnauthorized:        ProblemKey,
		http.StatusForbidden:           ProblemKey,
		http.StatusPaymentRequired:     ProblemLimit,
		http.StatusTooManyRequests:     ProblemLimit,
		http.StatusNotFound:            ProblemModel,
		http.StatusBadRequest:          ProblemRejected,
		http.StatusInternalServerError: ProblemUnavailable,
		529:                            ProblemUnavailable,
	}

	for statusCode, want := range cases {
		got := statusProblem(statusCode, false)
		if got != want {
			t.Errorf("status %d: want %s, got %s", statusCode, want, got)
		}
	}
}
