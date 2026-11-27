// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from "vitest";
import { conversationRows, liveToolCalls } from "@/utils/agents";

describe("conversationRows", () => {
    it("joins the tool steps and the answer of one reply into one row", () => {
        const messages = [
            { id: "m1", role: "user", text: "Find the budget", created_at: 10 },
            {
                id: "m2",
                role: "agent",
                text: "",
                tool_calls: [{ id: "c1", tool_name: "search_messages" }],
                created_at: 11,
            },
            { id: "m3", role: "tool_result", text: "nothing", tool_call_id: "c1", is_error: true },
            { id: "m4", role: "agent", text: "I found nothing.", created_at: 12 },
        ];

        const rows = conversationRows(messages);

        expect(rows).toHaveLength(2);
        expect(rows[1].text).toBe("I found nothing.");
        expect(rows[1].toolCalls).toEqual([
            {
                id: "c1",
                toolName: "search_messages",
                isError: true,
                running: false,
                waiting: false,
            },
        ]);
        expect(rows[1].createdAt).toBe(11);
    });

    it("marks a tool call without a result as waiting", () => {
        const messages = [
            { id: "m1", role: "user", text: "Post the summary" },
            {
                id: "m2",
                role: "agent",
                text: "",
                tool_calls: [
                    { id: "c1", tool_name: "read_channel_messages" },
                    { id: "c2", tool_name: "post_message" },
                ],
            },
            { id: "m3", role: "tool_result", text: "[]", tool_call_id: "c1" },
        ];

        const toolCalls = conversationRows(messages)[1].toolCalls;

        expect(toolCalls[0].waiting).toBe(false);
        expect(toolCalls[1].waiting).toBe(true);
    });

    it("keeps separate user messages as separate rows", () => {
        const messages = [
            { id: "m1", role: "user", text: "Hello" },
            { id: "m2", role: "user", text: "Are you there?" },
        ];

        expect(conversationRows(messages)).toHaveLength(2);
    });
});

describe("liveToolCalls", () => {
    it("marks unfinished tools as running", () => {
        const tools = [
            { id: "c1", toolName: "search_messages", finished: false, isError: false },
            { id: "c2", toolName: "read_channel_messages", finished: true, isError: false },
        ];

        const calls = liveToolCalls(tools);

        expect(calls[0].running).toBe(true);
        expect(calls[1].running).toBe(false);
    });
});
