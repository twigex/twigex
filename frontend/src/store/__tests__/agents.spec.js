// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";

vi.mock("@/services/agentService", () => ({
    default: {
        getThreadMessages: vi.fn(),
        sendMessage: vi.fn(),
    },
}));

import agentService from "@/services/agentService";
import { useAgentsStore } from "@/store/agents";
import { agentEvents, agentReplyStatus } from "@/constants/agents";

function writingThread(id) {
    return { id, title: "Report", reply_status: agentReplyStatus.Writing };
}

describe("agents store", () => {
    beforeEach(() => {
        setActivePinia(createPinia());
        vi.clearAllMocks();
    });

    it("adds streamed text only for the open thread", () => {
        const store = useAgentsStore();

        store.currentThread = writingThread("thread-a");

        store.handleReplyEvent(agentEvents.ReplyText, { thread_id: "thread-a", text: "Hel" });
        store.handleReplyEvent(agentEvents.ReplyText, { thread_id: "thread-a", text: "lo" });
        store.handleReplyEvent(agentEvents.ReplyText, { thread_id: "thread-b", text: "other" });

        expect(store.liveText).toBe("Hello");
    });

    it("marks a tool as failed when it finishes with an error", () => {
        const store = useAgentsStore();

        store.currentThread = writingThread("thread-a");

        store.handleReplyEvent(agentEvents.ToolStarted, {
            thread_id: "thread-a",
            tool_call_id: "call-1",
            tool_name: "search_messages",
        });
        store.handleReplyEvent(agentEvents.ToolFinished, {
            thread_id: "thread-a",
            tool_call_id: "call-1",
            is_error: true,
        });

        expect(store.liveTools).toEqual([
            { id: "call-1", toolName: "search_messages", finished: true, isError: true },
        ]);
    });

    it("reloads the open thread when its reply finishes", async () => {
        const store = useAgentsStore();
        const thread = writingThread("thread-a");

        store.currentThread = thread;
        store.threads = [{ ...thread }];

        const savedThread = { ...thread, reply_status: agentReplyStatus.Ready };

        agentService.getThreadMessages.mockResolvedValue({
            data: { thread: savedThread, messages: [{ id: "m1", role: "agent", text: "Done" }] },
        });

        store.handleReplyEvent(agentEvents.ReplyFinished, { thread_id: "thread-a" });
        await vi.waitFor(() => expect(store.messages).toHaveLength(1));

        expect(store.threads[0].reply_status).toBe(agentReplyStatus.Ready);
        expect(store.liveText).toBe("");
    });

    it("keeps the failure reason for the open thread", () => {
        const store = useAgentsStore();

        store.currentThread = writingThread("thread-a");
        agentService.getThreadMessages.mockReturnValue(new Promise(() => {}));

        store.handleReplyEvent(agentEvents.ReplyFailed, {
            thread_id: "thread-a",
            status: agentReplyStatus.Failed,
            reason: "step_limit",
        });

        expect(store.currentThread.reply_status).toBe(agentReplyStatus.Failed);
        expect(store.failureReason).toBe("step_limit");
    });

    it("takes back the message when sending fails", async () => {
        const store = useAgentsStore();

        store.currentThread = { id: "thread-a", reply_status: agentReplyStatus.Ready };
        agentService.sendMessage.mockRejectedValue(new Error("network"));

        const sent = await store.sendMessage("Hello");

        expect(sent).toBe(false);
        expect(store.messages).toHaveLength(0);
        expect(store.currentThread.reply_status).toBe(agentReplyStatus.Ready);
    });

    it("keeps older pages the reader loaded when the newest page reloads", async () => {
        const store = useAgentsStore();

        store.currentThread = { id: "thread-a", reply_status: agentReplyStatus.Ready };
        store.messages = [
            { id: "m1", position: 0, role: "user", text: "Old" },
            { id: "m2", position: 1, role: "agent", text: "Old answer" },
            { id: "local-1", role: "user", text: "Just sent" },
        ];
        agentService.getThreadMessages.mockResolvedValue({
            data: {
                thread: store.currentThread,
                messages: [
                    { id: "m2", position: 1, role: "agent", text: "Old answer" },
                    { id: "m3", position: 2, role: "user", text: "Just sent" },
                ],
                has_older: true,
            },
        });

        await store.reloadCurrentThread();

        const ids = store.messages.map((message) => message.id);

        expect(ids).toEqual(["m1", "m2", "m3"]);
    });

    it("puts older messages in front", () => {
        const store = useAgentsStore();

        store.messages = [{ id: "m3", position: 2 }];
        store.hasOlderMessages = true;

        store.prependOlderMessages({
            messages: [
                { id: "m1", position: 0 },
                { id: "m2", position: 1 },
            ],
            has_older: false,
        });

        const ids = store.messages.map((message) => message.id);

        expect(ids).toEqual(["m1", "m2", "m3"]);
        expect(store.hasOlderMessages).toBe(false);
    });
});
