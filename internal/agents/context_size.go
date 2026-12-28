// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
)

// The answers are small; this keeps a misbehaving server from sending more.
const contextAnswerMaxBytes = 1 << 20

// LookupContextTokens asks the provider how many tokens the model can read at
// once. It returns 0 when the provider does not say, as OpenAI does not.
//
// For a local server it asks for the size the server runs with, not the most
// the model was trained for, because a server often runs with less.
func LookupContextTokens(ctx context.Context, kind string, baseURL string, apiKey string, model string) (int, error) {
	provider, err := NewProvider(kind, baseURL, apiKey)
	if err != nil {
		return 0, err
	}

	switch typed := provider.(type) {
	case *AnthropicProvider:
		return typed.contextTokens(ctx, model)

	case *OpenAIProvider:
		if kind == ProviderKindOpenRouter {
			return typed.listedContextTokens(ctx, model)
		}

		if kind == ProviderKindOpenAICompatible {
			return compatibleServerContextTokens(ctx, typed, baseURL, apiKey, model)
		}
	}

	return 0, nil
}

// compatibleServerContextTokens reads the size from the server's model list,
// where llama.cpp, vLLM and others give it, and otherwise asks the server the
// way llama.cpp with one model and Ollama answer.
func compatibleServerContextTokens(ctx context.Context, provider *OpenAIProvider, baseURL string, apiKey string, model string) (int, error) {
	tokens, err := provider.listedContextTokens(ctx, model)
	if err == nil && tokens > 0 {
		return tokens, nil
	}

	return localServerContextTokens(ctx, baseURL, apiKey, model)
}

func (p *AnthropicProvider) contextTokens(ctx context.Context, model string) (int, error) {
	info, err := p.client.Models.Get(ctx, model, anthropic.ModelGetParams{})
	if err != nil {
		return 0, err
	}

	return int(info.MaxInputTokens), nil
}

// listedContextTokens finds the model in the provider's model list. There is
// no request for one model's size, but the list gives it for each model.
func (p *OpenAIProvider) listedContextTokens(ctx context.Context, model string) (int, error) {
	pages := p.client.Models.ListAutoPaging(ctx)
	listed := 0

	for pages.Next() && listed < maxListedModels {
		listed++

		listedModel := pages.Current()
		if listedModel.ID == model {
			return listedContextLength(listedModel), nil
		}
	}

	return 0, pages.Err()
}

// localServerContextTokens tries llama.cpp, then Ollama. Both answer at the
// server's root, not under the /v1 address the chat requests use.
func localServerContextTokens(ctx context.Context, baseURL string, apiKey string, model string) (int, error) {
	root := localServerRoot(baseURL)

	tokens, err := llamaCppContextTokens(ctx, root, apiKey)
	if err == nil && tokens > 0 {
		return tokens, nil
	}

	return ollamaContextTokens(ctx, root, apiKey, model)
}

func localServerRoot(baseURL string) string {
	return strings.TrimSuffix(strings.TrimRight(baseURL, "/"), "/v1")
}

func llamaCppContextTokens(ctx context.Context, root string, apiKey string) (int, error) {
	answer := struct {
		DefaultGenerationSettings struct {
			ContextTokens int `json:"n_ctx"`
		} `json:"default_generation_settings"`
	}{}

	err := askLocalServer(ctx, http.MethodGet, root+"/props", apiKey, nil, &answer)
	if err != nil {
		return 0, err
	}

	return answer.DefaultGenerationSettings.ContextTokens, nil
}

// Ollama reports num_ctx only when the model was created with it. A size set
// for the whole server with OLLAMA_CONTEXT_LENGTH is not reported anywhere,
// so the admin enters that one by hand.
func ollamaContextTokens(ctx context.Context, root string, apiKey string, model string) (int, error) {
	request := map[string]string{"model": model}

	answer := struct {
		Parameters string `json:"parameters"`
	}{}

	err := askLocalServer(ctx, http.MethodPost, root+"/api/show", apiKey, request, &answer)
	if err != nil {
		return 0, err
	}

	for _, line := range strings.Split(answer.Parameters, "\n") {
		fields := strings.Fields(line)

		if len(fields) == 2 && fields[0] == "num_ctx" {
			return strconv.Atoi(fields[1])
		}
	}

	return 0, nil
}

// LookupOutputTokens asks the provider how many tokens the model can write in
// one answer. It returns 0 when the provider does not say: OpenAI's model
// list leaves it out, and local servers have no such limit of their own.
func LookupOutputTokens(ctx context.Context, kind string, baseURL string, apiKey string, model string) (int, error) {
	provider, err := NewProvider(kind, baseURL, apiKey)
	if err != nil {
		return 0, err
	}

	switch typed := provider.(type) {
	case *AnthropicProvider:
		info, err := typed.client.Models.Get(ctx, model, anthropic.ModelGetParams{})
		if err != nil {
			return 0, err
		}

		return int(info.MaxTokens), nil

	case *OpenAIProvider:
		if kind == ProviderKindOpenRouter {
			return typed.listedOutputTokens(ctx, model)
		}
	}

	return 0, nil
}

// listedOutputTokens reads OpenRouter's top_provider.max_completion_tokens,
// which is null for some models.
func (p *OpenAIProvider) listedOutputTokens(ctx context.Context, model string) (int, error) {
	tokens, found, err := p.oneModelOutputTokens(ctx, model)
	if err == nil && found {
		return tokens, nil
	}

	// The lookup of one model is not documented to know every id the model
	// list holds, such as a :free variant.
	return p.outputTokensFromList(ctx, model)
}

func (p *OpenAIProvider) oneModelOutputTokens(ctx context.Context, model string) (int, bool, error) {
	answer := struct {
		Data struct {
			ID          string `json:"id"`
			TopProvider struct {
				MaxCompletionTokens int `json:"max_completion_tokens"`
			} `json:"top_provider"`
		} `json:"data"`
	}{}

	err := p.client.Get(ctx, "model/"+model, nil, &answer)
	if err != nil {
		return 0, false, err
	}

	found := answer.Data.ID != ""

	return answer.Data.TopProvider.MaxCompletionTokens, found, nil
}

func (p *OpenAIProvider) outputTokensFromList(ctx context.Context, model string) (int, error) {
	pages := p.client.Models.ListAutoPaging(ctx)
	listed := 0

	for pages.Next() && listed < maxListedModels {
		listed++

		listedModel := pages.Current()
		if listedModel.ID != model {
			continue
		}

		field, found := listedModel.JSON.ExtraFields["top_provider"]
		if !found {
			return 0, nil
		}

		topProvider := struct {
			MaxCompletionTokens int `json:"max_completion_tokens"`
		}{}

		err := json.Unmarshal([]byte(field.Raw()), &topProvider)
		if err != nil {
			return 0, nil
		}

		return topProvider.MaxCompletionTokens, nil
	}

	return 0, pages.Err()
}

func askLocalServer(ctx context.Context, method string, address string, apiKey string, body any, answer any) error {
	var requestBody io.Reader

	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}

		requestBody = bytes.NewReader(encoded)
	}

	request, err := http.NewRequestWithContext(ctx, method, address, requestBody)
	if err != nil {
		return err
	}

	if apiKey != "" {
		request.Header.Set("Authorization", "Bearer "+apiKey)
	}

	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}

	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %d", address, response.StatusCode)
	}

	limited := io.LimitReader(response.Body, contextAnswerMaxBytes)

	return json.NewDecoder(limited).Decode(answer)
}
