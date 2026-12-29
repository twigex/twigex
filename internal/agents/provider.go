// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"errors"
	"fmt"
)

const (
	ProviderKindOpenRouter       = "openrouter"
	ProviderKindOpenAI           = "openai"
	ProviderKindOpenAICompatible = "openai_compatible"
	ProviderKindAnthropic        = "anthropic"
)

const (
	openRouterBaseURL = "https://openrouter.ai/api/v1"
	openAIBaseURL     = "https://api.openai.com/v1"
	anthropicBaseURL  = "https://api.anthropic.com/"
)

type Provider interface {
	StreamReply(ctx context.Context, request ProviderRequest, onText func(text string)) (ProviderReply, error)
}

type ProviderRequest struct {
	Model        string
	Instructions string
	Messages     []Message
	Tools        []ToolDefinition
	CacheKey     string

	// MaxOutputTokens is the most the model may write in one answer. 0
	// leaves it to the provider.
	MaxOutputTokens int
}

type ProviderReply struct {
	Text         string
	ToolCalls    []ToolCall
	FinishReason FinishReason
	TokenUsage   TokenUsage
}

func NewProvider(kind string, baseURL string, apiKey string) (Provider, error) {
	switch kind {
	case ProviderKindOpenRouter:
		if baseURL == "" {
			baseURL = openRouterBaseURL
		}

		return NewOpenAIProvider(kind, baseURL, apiKey), nil

	case ProviderKindOpenAI:
		if baseURL == "" {
			baseURL = openAIBaseURL
		}

		return NewOpenAIProvider(kind, baseURL, apiKey), nil

	case ProviderKindOpenAICompatible:
		if baseURL == "" {
			return nil, errors.New("an OpenAI-compatible provider needs a base URL")
		}

		return NewOpenAIProvider(kind, baseURL, apiKey), nil

	case ProviderKindAnthropic:
		if baseURL == "" {
			baseURL = anthropicBaseURL
		}

		return NewAnthropicProvider(baseURL, apiKey), nil

	default:
		return nil, fmt.Errorf("unknown provider kind: %s", kind)
	}
}
