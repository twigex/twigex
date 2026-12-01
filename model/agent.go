// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package model

const (
	AgentRoleUser       = "user"
	AgentRoleAgent      = "agent"
	AgentRoleToolResult = "tool_result"
)

const (
	AgentEventReplyText      = "agent_reply_text"
	AgentEventToolStarted    = "agent_tool_started"
	AgentEventToolFinished   = "agent_tool_finished"
	AgentEventReplyFinished  = "agent_reply_finished"
	AgentEventReplyFailed    = "agent_reply_failed"
	AgentEventApprovalNeeded = "agent_approval_needed"
)

const (
	AgentReplyReady         = "ready"
	AgentReplyWriting       = "writing"
	AgentReplyFailed        = "failed"
	AgentReplyStopped       = "stopped"
	AgentReplyInterrupted   = "interrupted"
	AgentReplyNeedsApproval = "needs_approval"
)

type Agent struct {
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	Instructions  string          `json:"instructions"`
	ProviderID    string          `json:"provider_id"`
	Model         string          `json:"model"`
	ToolOverrides map[string]bool `json:"tool_overrides"`
	IsSystem      bool            `json:"is_system"`
	Limits        AgentLimits     `json:"limits"`
	CreatedBy     string          `json:"created_by"`
	CreatedAt     int64           `json:"created_at"`
	UpdatedAt     int64           `json:"updated_at"`
	DeletedAt     int64           `json:"deleted_at"`
}

// AgentLimits holds an agent's own reply limits. Zero means the limit the
// admin set for all agents.
type AgentLimits struct {
	MaxSteps       int `json:"max_steps"`
	MaxTokens      int `json:"max_tokens"`
	TimeoutSeconds int `json:"timeout_seconds"`
}

type AgentThread struct {
	ID          string `json:"id"`
	AgentID     string `json:"agent_id"`
	UserID      string `json:"user_id"`
	Title       string `json:"title"`
	ReplyStatus string `json:"reply_status"`
	CreatedAt   int64  `json:"created_at"`
	UpdatedAt   int64  `json:"updated_at"`
}

type AgentMessage struct {
	ID           string          `json:"id"`
	ThreadID     string          `json:"thread_id"`
	Position     int             `json:"position"`
	Role         string          `json:"role"`
	Text         string          `json:"text"`
	ToolCalls    []AgentToolCall `json:"tool_calls"`
	ToolCallID   string          `json:"tool_call_id"`
	IsError      bool            `json:"is_error"`
	InputTokens  int64           `json:"input_tokens"`
	OutputTokens int64           `json:"output_tokens"`
	CreatedAt    int64           `json:"created_at"`
}

type AgentToolCall struct {
	ID        string `json:"id"`
	ToolName  string `json:"tool_name"`
	InputJSON string `json:"input_json"`
}

type AgentInput struct {
	Name          string          `json:"name"`
	Instructions  string          `json:"instructions"`
	ProviderID    string          `json:"provider_id"`
	Model         string          `json:"model"`
	ToolOverrides map[string]bool `json:"tool_overrides"`
	IsSystem      bool            `json:"is_system"`
}

type AgentThreadInput struct {
	AgentID string `json:"agent_id"`
	Text    string `json:"text"`
}

type AgentMessageInput struct {
	Text string `json:"text"`
}

type AgentThreadMessages struct {
	Thread    AgentThread     `json:"thread"`
	Messages  []AgentMessage  `json:"messages"`
	HasOlder  bool            `json:"has_older"`
	Approvals []AgentApproval `json:"approvals"`
}

type AgentApproval struct {
	ToolCallID string                `json:"tool_call_id"`
	ToolName   string                `json:"tool_name"`
	Details    []AgentApprovalDetail `json:"details"`
}

type AgentApprovalDetail struct {
	Field    string `json:"field"`
	Value    string `json:"value"`
	NotFound bool   `json:"not_found"`
}

type AgentProviderChoice struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Models []string `json:"models"`
}

const AgentAPIKeyUnchanged = "********"

type AgentAdminSettings struct {
	Enabled             bool                    `json:"enabled"`
	Providers           []AgentProviderSettings `json:"providers"`
	MaxStepsPerReply    int                     `json:"max_steps_per_reply"`
	MaxTokensPerReply   int                     `json:"max_tokens_per_reply"`
	ReplyTimeoutSeconds int                     `json:"reply_timeout_seconds"`
	EnvLocked           bool                    `json:"env_locked"`
}

type AgentProviderSettings struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	BaseURL string   `json:"base_url"`
	APIKey  string   `json:"api_key"`
	Models  []string `json:"models"`
}

type AgentToolChoice struct {
	Name        string `json:"name"`
	OnByDefault bool   `json:"on_by_default"`
	ChangesData bool   `json:"changes_data"`
}
