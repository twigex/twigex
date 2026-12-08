// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from "vitest";
import { agentModelLabel, conversationRows, liveToolCalls } from "@/utils/agents";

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
            { id: "c1", toolName: "search_messages", state: "failed" },
        ]);
        expect(rows[1].createdAt).toBe(11);
    });

    function postStep() {
        return [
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
    }

    it("marks a call as waiting while its approval card is shown", () => {
        const toolCalls = conversationRows(postStep(), { waitingIds: ["c2"] })[1].toolCalls;

        expect(toolCalls[0].state).toBe("done");
        expect(toolCalls[1].state).toBe("waiting");
    });

    it("marks a call without a result as running while the reply goes on", () => {
        const toolCalls = conversationRows(postStep(), { replying: true })[1].toolCalls;

        expect(toolCalls[1].state).toBe("running");
    });

    it("marks a call without a result as not done once nothing will answer it", () => {
        const toolCalls = conversationRows(postStep())[1].toolCalls;

        expect(toolCalls[1].state).toBe("not_done");
    });

    it("tells declined and cut-off actions apart from failed ones", () => {
        const messages = [
            ...postStep(),
            {
                id: "m4",
                role: "tool_result",
                text: "declined",
                tool_call_id: "c2",
                is_error: true,
                outcome: "declined",
            },
        ];

        expect(conversationRows(messages)[1].toolCalls[1].state).toBe("declined");

        messages[3].outcome = "not_done";

        expect(conversationRows(messages)[1].toolCalls[1].state).toBe("not_done");
    });

    it("shows a summary above the question of the turn it was made in", () => {
        const messages = [
            { id: "m1", role: "user", text: "Old question" },
            { id: "m2", role: "agent", text: "Old answer" },
            { id: "m3", role: "user", text: "New question" },
            { id: "m4", role: "summary", text: "They asked an old question." },
            { id: "m5", role: "agent", text: "New answer" },
        ];

        const rows = conversationRows(messages);

        expect(rows.map((row) => row.id)).toEqual(["m1", "m2", "m4", "m3", "m5"]);
        expect(rows[2].text).toBe("They asked an old question.");
    });

    it("keeps the answer after a summary as its own row", () => {
        const messages = [
            { id: "m1", role: "user", text: "Question" },
            {
                id: "m2",
                role: "agent",
                text: "",
                tool_calls: [{ id: "c1", tool_name: "list_tasks" }],
            },
            { id: "m3", role: "summary", text: "Summary" },
            { id: "m4", role: "agent", text: "Answer" },
        ];

        const rows = conversationRows(messages);

        expect(rows.map((row) => row.role)).toEqual(["summary", "user", "agent"]);
        expect(rows[2].text).toBe("Answer");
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

        expect(calls[0].state).toBe("running");
        expect(calls[1].state).toBe("done");
    });
});

describe("agentModelLabel", () => {
    it("names the provider before the model", () => {
        const agent = { provider_name: "OpenRouter", model: "gpt-5-mini" };

        expect(agentModelLabel(agent)).toBe("OpenRouter · gpt-5-mini");
    });

    it("shows only the model when the provider is no longer set up", () => {
        const agent = { provider_name: "", model: "gpt-5-mini" };

        expect(agentModelLabel(agent)).toBe("gpt-5-mini");
    });
});
