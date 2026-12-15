// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

const agentRoles = {
    User: "user",
    Agent: "agent",
    ToolResult: "tool_result",
    Summary: "summary",
};

const agentReplyStatus = {
    Ready: "ready",
    Writing: "writing",
    Failed: "failed",
    Stopped: "stopped",
    Interrupted: "interrupted",
    NeedsApproval: "needs_approval",
};

const agentEvents = {
    ReplyText: "agent_reply_text",
    ToolStarted: "agent_tool_started",
    ToolFinished: "agent_tool_finished",
    ReplyFinished: "agent_reply_finished",
    ReplyFailed: "agent_reply_failed",
    ApprovalNeeded: "agent_approval_needed",
    ThreadDeleted: "agent_thread_deleted",
    ThreadChanged: "agent_thread_changed",
    MessagesReplaced: "agent_messages_replaced",
    SummaryStarted: "agent_summary_started",
    SummaryEnded: "agent_summary_ended",
};

const agentToolCallStates = {
    Running: "running",
    Waiting: "waiting",
    Done: "done",
    Failed: "failed",
    Declined: "declined",
    NotDone: "not_done",
};

const agentProviderKinds = {
    OpenRouter: "openrouter",
    OpenAI: "openai",
    OpenAICompatible: "openai_compatible",
    Anthropic: "anthropic",
};

const agentAPIKeyUnchanged = "********";

const agentAccess = {
    Admins: "admins",
    Selected: "selected",
    Everyone: "everyone",
};

export {
    agentRoles,
    agentReplyStatus,
    agentEvents,
    agentToolCallStates,
    agentProviderKinds,
    agentAPIKeyUnchanged,
    agentAccess,
};
