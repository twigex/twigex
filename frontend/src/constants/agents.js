// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

const agentRoles = {
    User: "user",
    Agent: "agent",
    ToolResult: "tool_result",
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
};

const agentsFeatureFlag = "Agents";

const agentProviderKinds = {
    OpenRouter: "openrouter",
    OpenAI: "openai",
    OpenAICompatible: "openai_compatible",
    Anthropic: "anthropic",
};

const agentAPIKeyUnchanged = "********";

export {
    agentRoles,
    agentReplyStatus,
    agentEvents,
    agentsFeatureFlag,
    agentProviderKinds,
    agentAPIKeyUnchanged,
};
