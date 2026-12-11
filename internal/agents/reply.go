// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"runtime/debug"
	"slices"
	"time"

	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/tlog"
)

var (
	ErrStepLimit   = errors.New("the reply used too many steps")
	ErrTokenLimit  = errors.New("the reply used too many tokens")
	ErrAnswerCut   = errors.New("the answer was longer than the model may write at once")
	ErrContextFull = errors.New("the conversation is longer than the model can read")
)

// A request may fill this share of the model's context; the rest is left for
// the answer.
const requestContextShare = 0.8

const cutToolCallText = "Your answer was cut off before this call was complete, so it was not run. Make the call again with shorter input."

type Limits struct {
	MaxSteps  int
	MaxTokens int64
	Timeout   time.Duration
}

type ReplyRequest struct {
	ThreadID     string
	User         model.User
	Provider     Provider
	Model        string
	Instructions string
	History      []Message
	Tools        []Tool
	Limits       Limits

	// ContextTokens is how many tokens the model can read at once. 0 leaves
	// the requests unchecked.
	ContextTokens int

	NeedsApproval func(toolName string) bool
}

type ReplyResult struct {
	NewMessages      []Message
	TokenUsage       TokenUsage
	WaitingToolCalls []ToolCall
}

type ReplyEventType string

const (
	EventText          ReplyEventType = "text"
	EventToolStarted   ReplyEventType = "tool_started"
	EventToolFinished  ReplyEventType = "tool_finished"
	EventToolWaiting   ReplyEventType = "tool_waiting"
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
//
// A tool that needs approval is not run. The reply stops after the other
// tools of that step and returns the waiting calls; once each has a result,
// calling WriteReply again with the full history carries on.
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

	// Our estimate of a request's size, corrected after every step by what
	// the provider counted, since JSON and languages other than English take
	// more tokens than the estimate assumes.
	sizeCorrection := 1.0

	onText := func(text string) {
		onEvent(ReplyEvent{Type: EventText, Text: text})
	}

	for step := 0; step < request.Limits.MaxSteps; step++ {
		if result.TokenUsage.Total() >= request.Limits.MaxTokens {
			return failReply(result, ErrTokenLimit, onEvent)
		}

		providerRequest := ProviderRequest{
			Model:        request.Model,
			Instructions: request.Instructions,
			Messages:     messages,
			Tools:        toolDefinitions,
			CacheKey:     request.ThreadID,
		}

		providerRequest, fits := fitRequest(request.ThreadID, providerRequest, request.ContextTokens, sizeCorrection)
		if !fits {
			return failReply(result, ErrContextFull, onEvent)
		}

		// Kept shortened, so later steps resend the same start and the
		// provider's cache still applies.
		messages = providerRequest.Messages

		providerReply, err := request.Provider.StreamReply(ctx, providerRequest, onText)
		if err != nil {
			return failReply(result, err, onEvent)
		}

		logReplyStep(request.ThreadID, step+1, providerRequest, providerReply.TokenUsage)

		sizeCorrection = correctedSize(providerRequest, providerReply.TokenUsage, sizeCorrection)

		result.TokenUsage = result.TokenUsage.add(providerReply.TokenUsage)

		hasToolCalls := len(providerReply.ToolCalls) > 0
		answerCut := providerReply.FinishReason == FinishedTokenLimit

		// Providers refuse a history that holds an empty agent message.
		if providerReply.Text != "" || hasToolCalls {
			agentMessage := Message{
				Role:       RoleAgent,
				Text:       providerReply.Text,
				ToolCalls:  providerReply.ToolCalls,
				TokenUsage: providerReply.TokenUsage,
			}

			messages = append(messages, agentMessage)
			result.NewMessages = append(result.NewMessages, agentMessage)
		}

		if answerCut && !hasToolCalls {
			return failReply(result, ErrAnswerCut, onEvent)
		}

		if !hasToolCalls {
			onEvent(ReplyEvent{Type: EventReplyFinished})
			return result, nil
		}

		for _, toolCall := range providerReply.ToolCalls {
			// The input of a call in a cut-off answer may be incomplete.
			if answerCut {
				cutResult := toolError(toolCall, cutToolCallText)

				messages = append(messages, cutResult)
				result.NewMessages = append(result.NewMessages, cutResult)

				continue
			}

			// A call that could not run is answered at once, so nobody is
			// asked to approve it.
			refusal, refused := refuseToolCall(toolsByName, toolCall)
			if refused {
				messages = append(messages, refusal)
				result.NewMessages = append(result.NewMessages, refusal)

				continue
			}

			repeat, isRepeat := refuseRepeatedFailure(messages, toolCall)
			if isRepeat {
				messages = append(messages, repeat)
				result.NewMessages = append(result.NewMessages, repeat)

				continue
			}

			if request.needsApproval(toolCall.ToolName) {
				result.WaitingToolCalls = append(result.WaitingToolCalls, toolCall)
				onEvent(ReplyEvent{Type: EventToolWaiting, ToolCall: &toolCall})

				continue
			}

			onEvent(ReplyEvent{Type: EventToolStarted, ToolCall: &toolCall})

			toolResult := runTool(ctx, request.User, toolsByName, toolCall)

			onEvent(ReplyEvent{Type: EventToolFinished, ToolCall: &toolCall, ToolResult: &toolResult})

			messages = append(messages, toolResult)
			result.NewMessages = append(result.NewMessages, toolResult)
		}

		if len(result.WaitingToolCalls) > 0 {
			return result, nil
		}
	}

	if result.TokenUsage.Total() >= request.Limits.MaxTokens {
		return failReply(result, ErrTokenLimit, onEvent)
	}

	return failReply(result, ErrStepLimit, onEvent)
}

// logReplyStep shows where a step's tokens went: our own estimate of each
// part of the request, next to what the provider counted and cached.
func logReplyStep(threadID string, step int, request ProviderRequest, usage TokenUsage) {
	size := estimateRequestSize(request)

	tlog.Infow("Agent reply step",
		"thread_id", threadID,
		"step", step,
		"model", request.Model,
		"estimated_tools", size.tools,
		"estimated_instructions", size.instructions,
		"estimated_messages", size.messages,
		"estimated_tool_results", size.toolResults,
		"input_tokens", usage.InputTokens,
		"cache_read_tokens", usage.CacheReadTokens,
		"cache_write_tokens", usage.CacheWriteTokens,
		"output_tokens", usage.OutputTokens,
	)
}

// fitRequest shortens the tool results the model has already read when the
// request would fill too much of the model's context, and reports whether it
// then fits at all.
func fitRequest(threadID string, request ProviderRequest, contextTokens int, sizeCorrection float64) (ProviderRequest, bool) {
	if contextTokens <= 0 {
		return request, true
	}

	allowedTokens := float64(contextTokens) * requestContextShare

	tokens := float64(estimateRequestTokens(request)) * sizeCorrection
	if tokens <= allowedTokens {
		return request, true
	}

	request.Messages = shortenReplyToolResults(request.Messages)

	shortenedTokens := float64(estimateRequestTokens(request)) * sizeCorrection

	if shortenedTokens < tokens {
		tlog.Infow("Agent reply shortened tool results",
			"thread_id", threadID,
			"context_tokens", contextTokens,
			"estimated_tokens", int64(tokens),
			"estimated_tokens_after", int64(shortenedTokens),
		)
	}

	return request, shortenedTokens <= float64(contextTokens)
}

// correctedSize is how far the provider's count of a request was from our
// estimate. A provider that counts nothing leaves it as it was.
func correctedSize(request ProviderRequest, usage TokenUsage, previous float64) float64 {
	estimated := estimateRequestTokens(request)

	if usage.InputTokens <= 0 || estimated <= 0 {
		return previous
	}

	return float64(usage.InputTokens) / float64(estimated)
}

func (r ReplyRequest) needsApproval(toolName string) bool {
	if r.NeedsApproval == nil {
		return false
	}

	return r.NeedsApproval(toolName)
}

// RunToolCall runs one call the model made, with the same input checks as
// during a reply. It is used for a call the user has just approved.
// refuseToolCall answers a call for a tool the agent does not have, or with
// input the tool's schema does not allow.
func refuseToolCall(toolsByName map[string]Tool, toolCall ToolCall) (Message, bool) {
	tool, found := toolsByName[toolCall.ToolName]
	if !found {
		return toolError(toolCall, "unknown tool: "+toolCall.ToolName), true
	}

	err := checkToolInput(tool.Definition(), toolCall.InputJSON)
	if err != nil {
		return toolError(toolCall, err.Error()), true
	}

	return Message{}, false
}

// A model sometimes sends a call that failed again and again, unchanged,
// until the step limit ends the reply; one test run sent the same empty
// update 43 times, each waiting for approval.
const (
	maxFailuresOfOneCall = 2
	repeatedFailureText  = "This exact call already failed %d times, so it was not run again. Do not send it again: tell the user what failed and why, and ask how to go on."
)

func refuseRepeatedFailure(messages []Message, toolCall ToolCall) (Message, bool) {
	failures := countFailures(messages, toolCall)
	if failures < maxFailuresOfOneCall {
		return Message{}, false
	}

	return toolError(toolCall, fmt.Sprintf(repeatedFailureText, failures)), true
}

// countFailures counts the earlier calls to the same tool with the same
// input, ignoring key order and spacing, whose result was an error. Only
// calls since the user's last message count: by then the user may have fixed
// what made them fail, such as adding someone to a project.
func countFailures(messages []Message, toolCall ToolCall) int {
	sinceUser := messagesSinceUser(messages)
	sameCallIDs := map[string]bool{}

	for _, message := range sinceUser {
		for _, earlier := range message.ToolCalls {
			isSameTool := earlier.ToolName == toolCall.ToolName
			isSameInput := sameJSON(earlier.InputJSON, toolCall.InputJSON)

			if isSameTool && isSameInput && earlier.ID != toolCall.ID {
				sameCallIDs[earlier.ID] = true
			}
		}
	}

	failures := 0

	for _, message := range sinceUser {
		if message.IsError && sameCallIDs[message.ToolCallID] {
			failures++
		}
	}

	return failures
}

func messagesSinceUser(messages []Message) []Message {
	for position := len(messages) - 1; position >= 0; position-- {
		if messages[position].Role == RoleUser {
			return messages[position:]
		}
	}

	return messages
}

func sameJSON(first string, second string) bool {
	var firstValue any
	var secondValue any

	firstErr := json.Unmarshal([]byte(first), &firstValue)
	secondErr := json.Unmarshal([]byte(second), &secondValue)

	if firstErr != nil || secondErr != nil {
		return first == second
	}

	return reflect.DeepEqual(firstValue, secondValue)
}

func RunToolCall(ctx context.Context, user model.User, tools []Tool, toolCall ToolCall) Message {
	toolsByName := map[string]Tool{}

	for _, tool := range tools {
		toolsByName[tool.Definition().Name] = tool
	}

	return runTool(ctx, user, toolsByName, toolCall)
}

func ToolErrorResult(toolCall ToolCall, text string) Message {
	return toolError(toolCall, text)
}

func failReply(result ReplyResult, err error, onEvent func(event ReplyEvent)) (ReplyResult, error) {
	onEvent(ReplyEvent{Type: EventReplyFailed, Err: err})

	return result, err
}

// A tool that panics fails its call instead of stopping the server.
func runTool(ctx context.Context, user model.User, toolsByName map[string]Tool, toolCall ToolCall) (result Message) {
	defer func() {
		recovered := recover()
		if recovered != nil {
			tlog.Errorw("Agent tool panicked", "tool_name", toolCall.ToolName, "panic", recovered, "stack", string(debug.Stack()))

			result = toolError(toolCall, "the tool failed unexpectedly")
		}
	}()

	refusal, refused := refuseToolCall(toolsByName, toolCall)
	if refused {
		return refusal
	}

	tool := toolsByName[toolCall.ToolName]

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
