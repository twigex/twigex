// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { agentRoles } from "@/constants/agents";

function toolCallIdsWithResults(messages, onlyFailed) {
    const ids = new Set();

    for (const message of messages) {
        if (message.role !== agentRoles.ToolResult) {
            continue;
        }

        if (onlyFailed && !message.is_error) {
            continue;
        }

        ids.add(message.tool_call_id);
    }

    return ids;
}

// One reply can be saved as several agent messages: one per tool step, then
// the answer. Chat shows a reply as one message, so they are joined here.
export function conversationRows(messages) {
    const answeredIds = toolCallIdsWithResults(messages, false);
    const failedIds = toolCallIdsWithResults(messages, true);
    const rows = [];

    for (const message of messages) {
        if (message.role === agentRoles.ToolResult) {
            continue;
        }

        const toolCalls = [];

        for (const toolCall of message.tool_calls || []) {
            toolCalls.push({
                id: toolCall.id,
                toolName: toolCall.tool_name,
                isError: failedIds.has(toolCall.id),
                running: false,
                waiting: !answeredIds.has(toolCall.id),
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
        return {
            id: tool.id,
            toolName: tool.toolName,
            isError: tool.isError,
            running: !tool.finished,
            waiting: false,
        };
    });
}
