// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { agentRoles, agentToolCallStates } from "@/constants/agents";

function toolResultsById(messages) {
    const results = new Map();

    for (const message of messages) {
        if (message.role === agentRoles.ToolResult) {
            results.set(message.tool_call_id, message);
        }
    }

    return results;
}

// A call without a result is waiting while its approval card is shown, and
// running while the reply goes on or the user's decision on it is being
// carried out; otherwise it was never done, for example because the server
// restarted.
function toolCallState(toolCallId, results, unanswered) {
    const result = results.get(toolCallId);

    if (!result) {
        if (unanswered.waitingIds.has(toolCallId)) {
            return agentToolCallStates.Waiting;
        }

        if (unanswered.replying) {
            return agentToolCallStates.Running;
        }

        return agentToolCallStates.NotDone;
    }

    if (result.outcome === agentToolCallStates.Declined) {
        return agentToolCallStates.Declined;
    }

    if (result.outcome === agentToolCallStates.NotDone) {
        return agentToolCallStates.NotDone;
    }

    if (result.is_error) {
        return agentToolCallStates.Failed;
    }

    return agentToolCallStates.Done;
}

// A summary holds the turns before the one it was made in, so it is shown
// above that turn's question.
function addSummaryRow(rows, message) {
    const summaryRow = {
        id: message.id,
        role: message.role,
        text: message.text || "",
        toolCalls: [],
        createdAt: message.created_at || 0,
    };

    const questionIndex = rows.findLastIndex((row) => row.role === agentRoles.User);

    if (questionIndex === -1) {
        rows.push(summaryRow);

        return;
    }

    rows.splice(questionIndex, 0, summaryRow);
}

// One reply can be saved as several agent messages: one per tool step, then
// the answer. Chat shows a reply as one message, so they are joined here.
export function conversationRows(messages, unanswered = {}) {
    const results = toolResultsById(messages);
    const unansweredCalls = {
        waitingIds: new Set(unanswered.waitingIds || []),
        replying: Boolean(unanswered.replying),
    };
    const rows = [];

    for (const message of messages) {
        if (message.role === agentRoles.ToolResult) {
            continue;
        }

        if (message.role === agentRoles.Summary) {
            addSummaryRow(rows, message);

            continue;
        }

        const toolCalls = [];

        for (const toolCall of message.tool_calls || []) {
            toolCalls.push({
                id: toolCall.id,
                toolName: toolCall.tool_name,
                state: toolCallState(toolCall.id, results, unansweredCalls),
            });
        }

        const previousRow = rows.at(-1);
        const joinsPrevious =
            message.role === agentRoles.Agent && previousRow?.role === agentRoles.Agent;

        if (joinsPrevious) {
            previousRow.toolCalls.push(...toolCalls);

            if (message.text) {
                previousRow.text = [previousRow.text, message.text].filter(Boolean).join("\n\n");
            }

            continue;
        }

        rows.push({
            id: message.id,
            role: message.role,
            text: message.text || "",
            toolCalls,
            createdAt: message.created_at || 0,
        });
    }

    return rows;
}

export function liveToolCalls(liveTools) {
    return liveTools.map((tool) => {
        let state = agentToolCallStates.Done;

        if (!tool.finished) {
            state = agentToolCallStates.Running;
        } else if (tool.isError) {
            state = agentToolCallStates.Failed;
        }

        return {
            id: tool.id,
            toolName: tool.toolName,
            state,
        };
    });
}

export function agentModelLabel(agent) {
    if (!agent?.model) {
        return "";
    }

    if (!agent.provider_name) {
        return agent.model;
    }

    return `${agent.provider_name} · ${agent.model}`;
}
