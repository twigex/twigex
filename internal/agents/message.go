// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

type Role string

const (
	RoleUser       Role = "user"
	RoleAgent      Role = "agent"
	RoleToolResult Role = "tool_result"
)

type Message struct {
	Role       Role
	Text       string
	ToolCalls  []ToolCall
	ToolCallID string
	IsError    bool
	TokenUsage TokenUsage
}

type ToolCall struct {
	ID        string
	ToolName  string
	InputJSON string
}

type FinishReason string

const (
	FinishedAnswer     FinishReason = "answer"
	FinishedToolCalls  FinishReason = "tool_calls"
	FinishedTokenLimit FinishReason = "token_limit"
	FinishedRefused    FinishReason = "refused"
	FinishedOther      FinishReason = "other"
)

type TokenUsage struct {
	InputTokens  int64
	OutputTokens int64
}

func (u TokenUsage) Total() int64 {
	return u.InputTokens + u.OutputTokens
}
