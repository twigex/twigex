// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package model

import "errors"

const (
	AgentRoleUser       = "user"
	AgentRoleAgent      = "agent"
	AgentRoleToolResult = "tool_result"
	AgentRoleSummary    = "summary"
)

const (
	AgentEventReplyText        = "agent_reply_text"
	AgentEventToolStarted      = "agent_tool_started"
	AgentEventToolFinished     = "agent_tool_finished"
	AgentEventReplyFinished    = "agent_reply_finished"
	AgentEventReplyFailed      = "agent_reply_failed"
	AgentEventApprovalNeeded   = "agent_approval_needed"
	AgentEventThreadDeleted    = "agent_thread_deleted"
	AgentEventThreadChanged    = "agent_thread_changed"
	AgentEventSummaryStarted   = "agent_summary_started"
	AgentEventSummaryEnded     = "agent_summary_ended"
	AgentEventMessagesReplaced = "agent_messages_replaced"
)

const (
	AgentReplyReady         = "ready"
	AgentReplyWriting       = "writing"
	AgentReplyFailed        = "failed"
	AgentReplyStopped       = "stopped"
	AgentReplyInterrupted   = "interrupted"
	AgentReplyNeedsApproval = "needs_approval"
)

const (
	AgentOutcomeDeclined = "declined"
	AgentOutcomeNotDone  = "not_done"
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

	// Available is false while the settings no longer offer the agent's
	// model, so it cannot reply. Both fields are worked out from the
	// settings, not stored.
	Available    bool   `json:"available"`
	ProviderName string `json:"provider_name"`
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
	// Why the last reply failed, such as timeout or token_limit; empty
	// unless the reply status says it ended early.
	FailureReason string `json:"failure_reason"`
	CreatedAt     int64  `json:"created_at"`
	UpdatedAt     int64  `json:"updated_at"`
	// Zero while the thread is in use. Archiving leaves the reply status as it
	// was, so a request waiting for approval is still there once unarchived.
	ArchivedAt int64 `json:"archived_at"`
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
	Outcome      string          `json:"outcome,omitempty"`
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
	Limits        AgentLimits     `json:"limits"`
}

var ErrAgentMessageGone = errors.New("the message is no longer in the thread")

type AgentThreadInput struct {
	AgentID string `json:"agent_id"`
	Text    string `json:"text"`
}

type AgentMessageInput struct {
	Text string `json:"text"`
}

type AgentThreadRenameInput struct {
	Title string `json:"title"`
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

const (
	AgentAccessAdmins   = "admins"
	AgentAccessSelected = "selected"
	AgentAccessEveryone = "everyone"
)

type AgentAdminSettings struct {
	Enabled             bool                    `json:"enabled"`
	Providers           []AgentProviderSettings `json:"providers"`
	MaxStepsPerReply    int                     `json:"max_steps_per_reply"`
	MaxTokensPerReply   int                     `json:"max_tokens_per_reply"`
	ReplyTimeoutSeconds int                     `json:"reply_timeout_seconds"`
	UseAccess           string                  `json:"use_access"`
	AllowedUserIDs      []string                `json:"allowed_user_ids"`
	AllowedUsers        []User                  `json:"allowed_users"`
	CreateAccess        string                  `json:"create_access"`
	SwitchEnvLocked     bool                    `json:"switch_env_locked"`
	ProvidersEnvLocked  bool                    `json:"providers_env_locked"`
	LimitsEnvLocked     bool                    `json:"limits_env_locked"`
	AccessEnvLocked     bool                    `json:"access_env_locked"`
}

type AgentAccess struct {
	CanUse    bool `json:"can_use"`
	CanCreate bool `json:"can_create"`
}

type AgentProviderSettings struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Kind    string   `json:"kind"`
	BaseURL string   `json:"base_url"`
	APIKey  string   `json:"api_key"`
	Models  []string `json:"models"`

	ModelContextTokens map[string]int `json:"model_context_tokens"`
}

// AgentProviderModel is a model a provider offers, with how many tokens it
// can read when the provider reports it.
type AgentProviderModel struct {
	Name          string `json:"name"`
	ContextTokens int    `json:"context_tokens,omitempty"`
}

type AgentToolChoice struct {
	Name        string `json:"name"`
	OnByDefault bool   `json:"on_by_default"`
	ChangesData bool   `json:"changes_data"`
}
