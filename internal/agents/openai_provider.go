// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"errors"
	"strings"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
)

// OpenAIProvider talks to any server with the OpenAI chat completions API:
// OpenAI itself, OpenRouter, and local servers such as Ollama.
type OpenAIProvider struct {
	kind   string
	client openai.Client
}

// NewOpenAIProvider always sets the base URL and key, even when empty, so the
// SDK never falls back to OPENAI_API_KEY or OPENAI_BASE_URL from the server's
// environment and sends that key to a provider the admin did not choose.
func NewOpenAIProvider(kind string, baseURL string, apiKey string) *OpenAIProvider {
	client := openai.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey(apiKey),
	)

	return &OpenAIProvider{kind: kind, client: client}
}

func (p *OpenAIProvider) StreamReply(ctx context.Context, request ProviderRequest, onText func(text string)) (ProviderReply, error) {
	params := openai.ChatCompletionNewParams{
		Model:    openai.ChatModel(request.Model),
		Messages: openAIMessages(request.Instructions, request.Messages),
		Tools:    openAITools(request.Tools),
		StreamOptions: openai.ChatCompletionStreamOptionsParam{
			IncludeUsage: openai.Bool(true),
		},
	}

	// OpenAI and OpenRouter route requests with the same key to the same
	// cache. Other OpenAI-compatible servers may refuse fields they do not know.
	sendsCacheKey := p.kind == ProviderKindOpenAI || p.kind == ProviderKindOpenRouter
	if sendsCacheKey && request.CacheKey != "" {
		params.PromptCacheKey = openai.String(request.CacheKey)
	}

	requestOptions := []option.RequestOption{}

	// OpenRouter documents max_tokens; OpenAI replaced it with
	// max_completion_tokens, which its reasoning models require.
	if request.MaxOutputTokens > 0 && p.kind == ProviderKindOpenRouter {
		requestOptions = append(requestOptions, option.WithJSONSet("max_tokens", request.MaxOutputTokens))
	}

	if request.MaxOutputTokens > 0 && p.kind != ProviderKindOpenRouter {
		params.MaxCompletionTokens = openai.Int(int64(request.MaxOutputTokens))
	}

	// OpenRouter caches most models by itself, but Claude models only with
	// this field, which is not part of the OpenAI API.
	if p.kind == ProviderKindOpenRouter && isOpenRouterClaudeModel(request.Model) {
		cacheControl := map[string]string{"type": "ephemeral"}
		requestOptions = append(requestOptions, option.WithJSONSet("cache_control", cacheControl))
	}

	stream := p.client.Chat.Completions.NewStreaming(ctx, params, requestOptions...)
	defer stream.Close()

	accumulator := openai.ChatCompletionAccumulator{}

	// The accumulator does not add up cache writes, so they are counted here.
	cacheWriteTokens := int64(0)

	for stream.Next() {
		chunk := stream.Current()
		accumulator.AddChunk(chunk)

		cacheWriteTokens += chunk.Usage.PromptTokensDetails.CacheWriteTokens

		if len(chunk.Choices) == 0 {
			continue
		}

		text := chunk.Choices[0].Delta.Content
		if text != "" {
			onText(text)
		}
	}

	err := stream.Err()
	if err != nil {
		return ProviderReply{}, openAIError(ctx, err)
	}

	if len(accumulator.Choices) == 0 {
		return ProviderReply{}, errors.New("the model returned no answer")
	}

	choice := accumulator.Choices[0]

	toolCalls := []ToolCall{}

	for _, openAIToolCall := range choice.Message.ToolCalls {
		toolCall := ToolCall{
			ID:        openAIToolCall.ID,
			ToolName:  openAIToolCall.Function.Name,
			InputJSON: openAIToolCall.Function.Arguments,
		}

		toolCalls = append(toolCalls, toolCall)
	}

	usage := TokenUsage{
		InputTokens:      accumulator.Usage.PromptTokens,
		OutputTokens:     accumulator.Usage.CompletionTokens,
		CacheReadTokens:  accumulator.Usage.PromptTokensDetails.CachedTokens,
		CacheWriteTokens: cacheWriteTokens,
	}

	if usage.Total() == 0 {
		usage.InputTokens = estimateRequestTokens(request)
		usage.OutputTokens = estimateReplyTokens(choice.Message.Content, toolCalls)
	}

	reply := ProviderReply{
		Text:         choice.Message.Content,
		ToolCalls:    toolCalls,
		FinishReason: openAIFinishReason(choice.FinishReason),
		TokenUsage:   usage,
	}

	return reply, nil
}

func isOpenRouterClaudeModel(model string) bool {
	modelWithoutAlias := strings.TrimPrefix(model, "~")

	return strings.HasPrefix(modelWithoutAlias, "anthropic/")
}

func openAIMessages(instructions string, messages []Message) []openai.ChatCompletionMessageParamUnion {
	openAIMessages := []openai.ChatCompletionMessageParamUnion{}

	if instructions != "" {
		openAIMessages = append(openAIMessages, openai.SystemMessage(instructions))
	}

	for _, message := range messages {
		switch message.Role {
		case RoleUser:
			openAIMessages = append(openAIMessages, openai.UserMessage(message.Text))

		case RoleAgent:
			openAIMessages = append(openAIMessages, openAIAgentMessage(message))

		case RoleToolResult:
			openAIMessages = append(openAIMessages, openai.ToolMessage(message.Text, message.ToolCallID))
		}
	}

	return openAIMessages
}

func openAIAgentMessage(message Message) openai.ChatCompletionMessageParamUnion {
	agentMessage := openai.ChatCompletionAssistantMessageParam{}

	if message.Text != "" {
		agentMessage.Content.OfString = openai.String(message.Text)
	}

	for _, toolCall := range message.ToolCalls {
		openAIToolCall := openai.ChatCompletionMessageFunctionToolCallParam{
			ID: toolCall.ID,
			Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{
				Name:      toolCall.ToolName,
				Arguments: toolCall.InputJSON,
			},
		}

		toolCallParam := openai.ChatCompletionMessageToolCallUnionParam{
			OfFunction: &openAIToolCall,
		}

		agentMessage.ToolCalls = append(agentMessage.ToolCalls, toolCallParam)
	}

	return openai.ChatCompletionMessageParamUnion{OfAssistant: &agentMessage}
}

func openAITools(definitions []ToolDefinition) []openai.ChatCompletionToolUnionParam {
	var tools []openai.ChatCompletionToolUnionParam

	for _, definition := range definitions {
		function := openai.FunctionDefinitionParam{
			Name:        definition.Name,
			Description: openai.String(definition.Description),
			Parameters:  openai.FunctionParameters(definition.InputSchema),
		}

		tools = append(tools, openai.ChatCompletionFunctionTool(function))
	}

	return tools
}

func openAIFinishReason(reason string) FinishReason {
	switch reason {
	case "stop":
		return FinishedAnswer
	case "tool_calls":
		return FinishedToolCalls
	case "length":
		return FinishedTokenLimit
	case "content_filter":
		return FinishedRefused
	default:
		return FinishedOther
	}
}
