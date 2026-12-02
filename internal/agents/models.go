// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/openai/openai-go/v3"
)

// OpenRouter lists several hundred models; this keeps a runaway list, such as
// from a misbehaving local server, from growing without end.
const maxListedModels = 2000

// An Ollama server is asked about each model in turn, so only this many are
// asked about.
const maxLocalSizeLookups = 50

// ModelInfo is a model a provider offers, with how many tokens it can read
// when the provider says so. For a local server that is the size the server
// runs with, not the most the model was trained for.
type ModelInfo struct {
	Name          string
	ContextTokens int
}

type modelLister interface {
	ListModels(ctx context.Context) ([]ModelInfo, error)
}

func ListModels(ctx context.Context, kind string, baseURL string, apiKey string) ([]ModelInfo, error) {
	provider, err := NewProvider(kind, baseURL, apiKey)
	if err != nil {
		return nil, err
	}

	lister, canList := provider.(modelLister)
	if !canList {
		return nil, errors.New("this provider cannot list its models")
	}

	models, err := lister.ListModels(ctx)
	if err != nil {
		return nil, err
	}

	// A local server's list may leave sizes out, so the server is asked for
	// those, as it is before a reply.
	if kind == ProviderKindOpenAICompatible {
		addLocalContextTokens(ctx, baseURL, apiKey, models)
	}

	slices.SortFunc(models, func(first ModelInfo, second ModelInfo) int {
		return cmp.Compare(first.Name, second.Name)
	})

	models = slices.CompactFunc(models, func(first ModelInfo, second ModelInfo) bool {
		return first.Name == second.Name
	})

	return models, nil
}

// addLocalContextTokens fills in the sizes the model list left out, by asking
// the server: llama.cpp with one model gives one size for the whole server;
// Ollama gives one per model, and only for a model made with num_ctx.
func addLocalContextTokens(ctx context.Context, baseURL string, apiKey string, models []ModelInfo) {
	missing := slices.ContainsFunc(models, func(model ModelInfo) bool {
		return model.ContextTokens == 0
	})

	if !missing {
		return
	}

	root := localServerRoot(baseURL)

	serverTokens, err := llamaCppContextTokens(ctx, root, apiKey)
	if err == nil && serverTokens > 0 {
		for index := range models {
			if models[index].ContextTokens == 0 {
				models[index].ContextTokens = serverTokens
			}
		}

		return
	}

	for index := range models {
		if index == maxLocalSizeLookups {
			return
		}

		if models[index].ContextTokens > 0 {
			continue
		}

		tokens, err := ollamaContextTokens(ctx, root, apiKey, models[index].Name)

		// A server that is not Ollama fails every request the same way.
		if err != nil {
			return
		}

		models[index].ContextTokens = tokens
	}
}

func (p *OpenAIProvider) ListModels(ctx context.Context) ([]ModelInfo, error) {
	models := []ModelInfo{}
	pages := p.client.Models.ListAutoPaging(ctx)

	for pages.Next() && len(models) < maxListedModels {
		listed := pages.Current()
		model := ModelInfo{Name: listed.ID, ContextTokens: listedContextLength(listed)}

		models = append(models, model)
	}

	err := pages.Err()
	if err != nil {
		return nil, err
	}

	return models, nil
}

// Fields in a model list that hold the size a model can read, the first
// found being used. None is in the OpenAI API, so the SDK keeps them as raw
// fields. The size a model was trained for, n_ctx_train, is left out on
// purpose: a server often runs a model with less.
var listedContextFields = []string{"context_length", "max_model_len", "context_window"}

// listedContextLength reads the size from a model list entry. llama.cpp gives
// the size the model runs with now in meta.n_ctx, so that comes first; then
// context_length (llama.cpp, OpenRouter), max_model_len (vLLM) and
// context_window. It is 0 when the entry has none of them.
func listedContextLength(listed openai.Model) int {
	meta, hasMeta := listed.JSON.ExtraFields["meta"]
	if hasMeta {
		running := struct {
			ContextTokens int `json:"n_ctx"`
		}{}

		err := json.Unmarshal([]byte(meta.Raw()), &running)
		if err == nil && running.ContextTokens > 0 {
			return running.ContextTokens
		}
	}

	for _, fieldName := range listedContextFields {
		field, found := listed.JSON.ExtraFields[fieldName]
		if !found {
			continue
		}

		tokens, err := strconv.Atoi(field.Raw())
		if err == nil && tokens > 0 {
			return tokens
		}
	}

	return 0
}

func (p *AnthropicProvider) ListModels(ctx context.Context) ([]ModelInfo, error) {
	models := []ModelInfo{}
	params := anthropic.ModelListParams{Limit: anthropic.Int(1000)}
	pages := p.client.Models.ListAutoPaging(ctx, params)

	for pages.Next() && len(models) < maxListedModels {
		listed := pages.Current()
		model := ModelInfo{Name: listed.ID, ContextTokens: int(listed.MaxInputTokens)}

		models = append(models, model)
	}

	err := pages.Err()
	if err != nil {
		return nil, err
	}

	return models, nil
}
