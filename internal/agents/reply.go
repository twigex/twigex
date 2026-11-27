// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/twigex/twigex/model"
)

var (
	ErrStepLimit  = errors.New("the reply used too many steps")
	ErrTokenLimit = errors.New("the reply used too many tokens")
)

type Limits struct {
	MaxSteps  int
	MaxTokens int64
	Timeout   time.Duration
}

type ReplyRequest struct {
	User         model.User
	Provider     Provider
	Model        string
	Instructions string
	History      []Message
	Tools        []Tool
	Limits       Limits
}

type ReplyResult struct {
	NewMessages []Message
	TokenUsage  TokenUsage
}

type ReplyEventType string

const (
	EventText          ReplyEventType = "text"
	EventToolStarted   ReplyEventType = "tool_started"
	EventToolFinished  ReplyEventType = "tool_finished"
	EventReplyFinished ReplyEventType = "reply_finished"
	EventReplyFailed   ReplyEventType = "reply_failed"
)

type ReplyEvent struct {
	Type       ReplyEventType
	Text       string
	ToolCall   *ToolCall
	ToolResult *Message
	Err        error
}

// WriteReply asks the model for an answer to the last message in History.
// When the model asks for tools, it runs them as request.User and asks
// again, until the model answers or a limit is reached. The messages added
// along the way are returned even when the reply fails, so they can be saved.
func WriteReply(ctx context.Context, request ReplyRequest, onEvent func(event ReplyEvent)) (ReplyResult, error) {
	ctx, cancel := context.WithTimeout(ctx, request.Limits.Timeout)
	defer cancel()

	toolsByName := map[string]Tool{}
	toolDefinitions := []ToolDefinition{}

	for _, tool := range request.Tools {
		definition := tool.Definition()
		toolsByName[definition.Name] = tool
		toolDefinitions = append(toolDefinitions, definition)
	}

	messages := slices.Clone(request.History)
	result := ReplyResult{}

	onText := func(text string) {
		onEvent(ReplyEvent{Type: EventText, Text: text})
	}

	for step := 0; step < request.Limits.MaxSteps; step++ {
		providerRequest := ProviderRequest{
			Model:        request.Model,
			Instructions: request.Instructions,
			Messages:     messages,
			Tools:        toolDefinitions,
		}

		providerReply, err := request.Provider.StreamReply(ctx, providerRequest, onText)
		if err != nil {
			return failReply(result, err, onEvent)
		}

		result.TokenUsage.InputTokens += providerReply.TokenUsage.InputTokens
		result.TokenUsage.OutputTokens += providerReply.TokenUsage.OutputTokens

		agentMessage := Message{
			Role:       RoleAgent,
			Text:       providerReply.Text,
			ToolCalls:  providerReply.ToolCalls,
			TokenUsage: providerReply.TokenUsage,
		}

		messages = append(messages, agentMessage)
		result.NewMessages = append(result.NewMessages, agentMessage)

		if len(providerReply.ToolCalls) == 0 {
			onEvent(ReplyEvent{Type: EventReplyFinished})
			return result, nil
		}

		for _, toolCall := range providerReply.ToolCalls {
			onEvent(ReplyEvent{Type: EventToolStarted, ToolCall: &toolCall})

			toolResult := runTool(ctx, request.User, toolsByName, toolCall)

			onEvent(ReplyEvent{Type: EventToolFinished, ToolCall: &toolCall, ToolResult: &toolResult})

			messages = append(messages, toolResult)
			result.NewMessages = append(result.NewMessages, toolResult)
		}

		if result.TokenUsage.Total() > request.Limits.MaxTokens {
			return failReply(result, ErrTokenLimit, onEvent)
		}
	}

	return failReply(result, ErrStepLimit, onEvent)
}

func failReply(result ReplyResult, err error, onEvent func(event ReplyEvent)) (ReplyResult, error) {
	onEvent(ReplyEvent{Type: EventReplyFailed, Err: err})

	return result, err
}

func runTool(ctx context.Context, user model.User, toolsByName map[string]Tool, toolCall ToolCall) Message {
	tool, found := toolsByName[toolCall.ToolName]
	if !found {
		return toolError(toolCall, "unknown tool: "+toolCall.ToolName)
	}

	err := checkToolInput(tool.Definition(), toolCall.InputJSON)
	if err != nil {
		return toolError(toolCall, err.Error())
	}

	output, err := tool.Run(ctx, user, toolCall.InputJSON)
	if err != nil {
		return toolError(toolCall, err.Error())
	}

	return Message{
		Role:       RoleToolResult,
		Text:       output,
		ToolCallID: toolCall.ID,
	}
}

func toolError(toolCall ToolCall, text string) Message {
	return Message{
		Role:       RoleToolResult,
		Text:       text,
		ToolCallID: toolCall.ID,
		IsError:    true,
	}
}
