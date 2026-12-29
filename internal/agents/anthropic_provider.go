// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"encoding/json"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
)

// Anthropic needs a limit with every request; this one is used when the
// model's own is not known.
const anthropicDefaultOutputTokens = 8192

type AnthropicProvider struct {
	client anthropic.Client
}

// NewAnthropicProvider always sets the base URL and key, even when empty, so
// the SDK never falls back to ANTHROPIC_API_KEY from the server's environment.
func NewAnthropicProvider(baseURL string, apiKey string) *AnthropicProvider {
	client := anthropic.NewClient(
		option.WithBaseURL(baseURL),
		option.WithAPIKey(apiKey),
	)

	return &AnthropicProvider{client: client}
}

func (p *AnthropicProvider) StreamReply(ctx context.Context, request ProviderRequest, onText func(text string)) (ProviderReply, error) {
	maxTokens := int64(anthropicDefaultOutputTokens)
	if request.MaxOutputTokens > 0 {
		maxTokens = int64(request.MaxOutputTokens)
	}

	params := anthropic.MessageNewParams{
		Model:     anthropic.Model(request.Model),
		MaxTokens: maxTokens,
		Messages:  anthropicMessages(request.Messages),
		Tools:     anthropicTools(request.Tools),

		// Caches the request up to its last message, so the next step of a
		// reply reads everything before its new part from the cache.
		CacheControl: anthropic.NewCacheControlEphemeralParam(),
	}

	if request.Instructions != "" {
		params.System = []anthropic.TextBlockParam{
			{Text: request.Instructions},
		}
	}

	stream := p.client.Messages.NewStreaming(ctx, params)
	defer stream.Close()

	answer := anthropic.Message{}

	for stream.Next() {
		event := stream.Current()

		err := answer.Accumulate(event)
		if err != nil {
			return ProviderReply{}, anthropicError(ctx, err)
		}

		isTextPart := event.Type == "content_block_delta" && event.Delta.Type == "text_delta"
		if isTextPart {
			onText(event.Delta.Text)
		}
	}

	err := stream.Err()
	if err != nil {
		return ProviderReply{}, anthropicError(ctx, err)
	}

	text := ""
	toolCalls := []ToolCall{}

	for _, block := range answer.Content {
		switch content := block.AsAny().(type) {
		case anthropic.TextBlock:
			text += content.Text

		case anthropic.ToolUseBlock:
			toolCall := ToolCall{
				ID:        content.ID,
				ToolName:  content.Name,
				InputJSON: string(content.Input),
			}

			toolCalls = append(toolCalls, toolCall)
		}
	}

	reply := ProviderReply{
		Text:         text,
		ToolCalls:    toolCalls,
		FinishReason: anthropicFinishReason(answer.StopReason),
		TokenUsage:   anthropicTokenUsage(answer.Usage),
	}

	return reply, nil
}

// Anthropic leaves the tokens read from or written to the cache out of
// input_tokens.
func anthropicTokenUsage(usage anthropic.Usage) TokenUsage {
	inputTokens := usage.InputTokens + usage.CacheReadInputTokens + usage.CacheCreationInputTokens

	return TokenUsage{
		InputTokens:      inputTokens,
		OutputTokens:     usage.OutputTokens,
		CacheReadTokens:  usage.CacheReadInputTokens,
		CacheWriteTokens: usage.CacheCreationInputTokens,
	}
}

// anthropicMessages puts tool results that follow each other into one user
// message, because Anthropic expects all results for one agent message
// together, right after it.
func anthropicMessages(messages []Message) []anthropic.MessageParam {
	anthropicMessages := []anthropic.MessageParam{}
	previousWasToolResult := false

	for _, message := range messages {
		switch message.Role {
		case RoleUser:
			textBlock := anthropic.NewTextBlock(message.Text)
			anthropicMessages = append(anthropicMessages, anthropic.NewUserMessage(textBlock))
			previousWasToolResult = false

		case RoleAgent:
			anthropicMessages = append(anthropicMessages, anthropicAgentMessage(message))
			previousWasToolResult = false

		case RoleToolResult:
			resultBlock := anthropic.NewToolResultBlock(message.ToolCallID, message.Text, message.IsError)

			if previousWasToolResult {
				lastIndex := len(anthropicMessages) - 1
				anthropicMessages[lastIndex].Content = append(anthropicMessages[lastIndex].Content, resultBlock)
			} else {
				anthropicMessages = append(anthropicMessages, anthropic.NewUserMessage(resultBlock))
			}

			previousWasToolResult = true
		}
	}

	return anthropicMessages
}

func anthropicAgentMessage(message Message) anthropic.MessageParam {
	blocks := []anthropic.ContentBlockParamUnion{}

	if message.Text != "" {
		blocks = append(blocks, anthropic.NewTextBlock(message.Text))
	}

	for _, toolCall := range message.ToolCalls {
		inputJSON := toolCall.InputJSON
		if inputJSON == "" {
			inputJSON = "{}"
		}

		input := json.RawMessage(inputJSON)
		blocks = append(blocks, anthropic.NewToolUseBlock(toolCall.ID, input, toolCall.ToolName))
	}

	return anthropic.NewAssistantMessage(blocks...)
}

func anthropicTools(definitions []ToolDefinition) []anthropic.ToolUnionParam {
	var tools []anthropic.ToolUnionParam

	for _, definition := range definitions {
		inputSchema := anthropic.ToolInputSchemaParam{
			Properties: definition.InputSchema["properties"],
		}

		required, ok := definition.InputSchema["required"].([]string)
		if ok {
			inputSchema.Required = required
		}

		tool := anthropic.ToolParam{
			Name:        definition.Name,
			Description: anthropic.String(definition.Description),
			InputSchema: inputSchema,
		}

		tools = append(tools, anthropic.ToolUnionParam{OfTool: &tool})
	}

	return tools
}

func anthropicFinishReason(reason anthropic.StopReason) FinishReason {
	switch reason {
	case anthropic.StopReasonEndTurn:
		return FinishedAnswer
	case anthropic.StopReasonToolUse:
		return FinishedToolCalls
	case anthropic.StopReasonMaxTokens:
		return FinishedTokenLimit
	case anthropic.StopReasonRefusal:
		return FinishedRefused
	default:
		return FinishedOther
	}
}
