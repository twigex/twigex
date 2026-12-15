// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";

vi.mock("@/services/agentService", () => ({
    default: {
        getThreadMessages: vi.fn(),
        getThreadMessagesAfter: vi.fn(),
        summarizeThread: vi.fn(),
        createThread: vi.fn(),
        renameThread: vi.fn(),
        archiveThread: vi.fn(),
        unarchiveThread: vi.fn(),
        sendMessage: vi.fn(),
        editMessage: vi.fn(),
        approveToolCall: vi.fn(),
        declineToolCall: vi.fn(),
        deleteThread: vi.fn(),
        updateAgent: vi.fn(),
        deleteAgent: vi.fn(),
    },
}));

import agentService from "@/services/agentService";
import { useAgentsStore } from "@/store/agents";
import { useAlertStore } from "@/store/alerts";
import { agentEvents, agentReplyStatus } from "@/constants/agents";

// showThread opens a thread the way the app does: asked for and shown.
function showThread(store, thread) {
    store.openingThreadId = thread.id;
    store.currentThread = thread;
}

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

        showThread(store, writingThread("thread-a"));

        store.handleReplyEvent(agentEvents.ReplyText, { thread_id: "thread-a", text: "Hel" });
        store.handleReplyEvent(agentEvents.ReplyText, { thread_id: "thread-a", text: "lo" });
        store.handleReplyEvent(agentEvents.ReplyText, { thread_id: "thread-b", text: "other" });

        expect(store.liveText).toBe("Hello");
    });

    it("marks a tool as failed when it finishes with an error", () => {
        const store = useAgentsStore();

        showThread(store, writingThread("thread-a"));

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

        showThread(store, thread);
        store.threads = [{ ...thread }];

        const savedThread = { ...thread, reply_status: agentReplyStatus.Ready };

        agentService.getThreadMessages.mockResolvedValue({
            data: {
                thread: savedThread,
                messages: [{ id: "m1", position: 0, role: "agent", text: "Done" }],
            },
        });

        store.handleReplyEvent(agentEvents.ReplyFinished, { thread_id: "thread-a" });
        await vi.waitFor(() => expect(store.messages).toHaveLength(1));

        expect(store.threads[0].reply_status).toBe(agentReplyStatus.Ready);
        expect(store.liveText).toBe("");
    });

    it("keeps the failure reason for the open thread", () => {
        const store = useAgentsStore();

        showThread(store, writingThread("thread-a"));
        agentService.getThreadMessages.mockReturnValue(new Promise(() => {}));

        store.handleReplyEvent(agentEvents.ReplyFailed, {
            thread_id: "thread-a",
            status: agentReplyStatus.Failed,
            reason: "step_limit",
        });

        expect(store.failureReason).toBe("step_limit");
    });

    it("keeps the live reply until the saved answer replaces it", async () => {
        const store = useAgentsStore();
        const thread = writingThread("thread-a");
        let answer;

        showThread(store, thread);
        store.liveText = "Done";
        agentService.getThreadMessages.mockReturnValue(
            new Promise((resolve) => {
                answer = resolve;
            }),
        );

        store.handleReplyEvent(agentEvents.ReplyFinished, { thread_id: "thread-a" });

        expect(store.isReplying).toBe(true);
        expect(store.liveText).toBe("Done");

        answer({
            data: {
                thread: { ...thread, reply_status: agentReplyStatus.Ready },
                messages: [{ id: "m1", position: 0, role: "agent", text: "Done" }],
            },
        });
        await vi.waitFor(() => expect(store.messages).toHaveLength(1));

        expect(store.isReplying).toBe(false);
        expect(store.liveText).toBe("");
    });

    it("ends the live reply even when the saved answer cannot load", async () => {
        const store = useAgentsStore();

        showThread(store, writingThread("thread-a"));
        agentService.getThreadMessages.mockRejectedValue(new Error("network"));

        store.handleReplyEvent(agentEvents.ReplyFailed, {
            thread_id: "thread-a",
            status: agentReplyStatus.Failed,
            reason: "step_limit",
        });

        await vi.waitFor(() => {
            expect(store.currentThread.reply_status).toBe(agentReplyStatus.Failed);
        });
    });

    it("does not show a reloaded thread after the reader opened another", async () => {
        const store = useAgentsStore();
        let answer;

        showThread(store, writingThread("thread-a"));
        agentService.getThreadMessages.mockReturnValue(
            new Promise((resolve) => {
                answer = resolve;
            }),
        );

        const reloading = store.reloadCurrentThread();

        showThread(store, writingThread("thread-b"));
        answer({ data: { thread: writingThread("thread-a"), messages: [{ id: "m1" }] } });

        expect(await reloading).toBe(false);
        expect(store.currentThread.id).toBe("thread-b");
        expect(store.messages).toEqual([]);
    });

    it("takes back the message when sending fails", async () => {
        const store = useAgentsStore();

        showThread(store, { id: "thread-a", reply_status: agentReplyStatus.Ready });
        agentService.sendMessage.mockRejectedValue(new Error("network"));

        const sent = await store.sendMessage("Hello");

        expect(sent).toBe(false);
        expect(store.messages).toHaveLength(0);
        expect(store.currentThread.reply_status).toBe(agentReplyStatus.Ready);
    });

    it("keeps only the messages before an edited one while the agent answers again", async () => {
        const store = useAgentsStore();

        showThread(store, { id: "thread-a", reply_status: agentReplyStatus.Ready });
        store.messages = [
            { id: "m0", role: "user", text: "First", position: 0 },
            { id: "m1", role: "agent", text: "First answer", position: 1 },
            { id: "m2", role: "user", text: "Second", position: 2 },
            { id: "m3", role: "agent", text: "Second answer", position: 3 },
        ];
        agentService.editMessage.mockResolvedValue({ data: {} });

        const edited = await store.editMessage("m2", "Second, again");

        expect(edited).toBe(true);
        expect(agentService.editMessage).toHaveBeenCalledWith("thread-a", "m2", "Second, again");
        expect(store.messages.map((message) => message.text)).toEqual([
            "First",
            "First answer",
            "Second, again",
        ]);
        expect(store.currentThread.reply_status).toBe(agentReplyStatus.Writing);
    });

    it("puts the messages back when an edit fails", async () => {
        const store = useAgentsStore();
        const messages = [
            { id: "m0", role: "user", text: "First", position: 0 },
            { id: "m1", role: "agent", text: "First answer", position: 1 },
        ];

        showThread(store, { id: "thread-a", reply_status: agentReplyStatus.Ready });
        store.messages = messages;
        agentService.editMessage.mockRejectedValue(new Error("network"));

        const edited = await store.editMessage("m0", "Changed");

        expect(edited).toBe(false);
        expect(store.messages).toEqual(messages);
        expect(store.currentThread.reply_status).toBe(agentReplyStatus.Ready);
    });

    it("drops the replaced messages when another tab edits the open thread", () => {
        const store = useAgentsStore();

        showThread(store, { id: "thread-a", reply_status: agentReplyStatus.Ready });
        store.messages = [
            { id: "m0", role: "user", text: "First", position: 0 },
            { id: "m1", role: "agent", text: "First answer", position: 1 },
            { id: "m2", role: "user", text: "Second", position: 2 },
        ];

        store.applyMessagesReplaced({ thread_id: "thread-a", from_position: 1 });

        expect(store.messages.map((message) => message.id)).toEqual(["m0"]);
        expect(store.currentThread.reply_status).toBe(agentReplyStatus.Writing);
    });

    it("follows a summary of the open thread from start to end", () => {
        const store = useAgentsStore();

        showThread(store, writingThread("thread-a"));

        store.handleReplyEvent(agentEvents.SummaryStarted, { thread_id: "thread-a" });
        expect(store.summarizing).toBe(true);

        store.handleReplyEvent(agentEvents.SummaryEnded, { thread_id: "thread-a" });
        expect(store.summarizing).toBe(false);
    });

    it("ignores a summary of another thread", () => {
        const store = useAgentsStore();

        showThread(store, writingThread("thread-a"));

        store.handleReplyEvent(agentEvents.SummaryStarted, { thread_id: "thread-b" });

        expect(store.summarizing).toBe(false);
    });

    it("shows a summary asked for here as started at once", async () => {
        const store = useAgentsStore();

        showThread(store, { id: "thread-a", reply_status: agentReplyStatus.Ready });
        store.threads = [{ id: "thread-a", reply_status: agentReplyStatus.Ready }];
        agentService.summarizeThread.mockResolvedValue({});

        await store.summarizeThread("thread-a");

        expect(store.summarizing).toBe(true);
        expect(store.isReplying).toBe(true);
    });

    it("knows a thread is summarized from its messages", () => {
        const store = useAgentsStore();

        store.messages = [{ id: "m1", position: 0, role: "user", text: "Hello" }];
        expect(store.isSummarized).toBe(false);

        store.messages.push({ id: "m2", position: 1, role: "summary", text: "Summary" });
        expect(store.isSummarized).toBe(true);
    });

    it("puts the status back and says why when a summary is refused", async () => {
        const store = useAgentsStore();
        const alertStore = useAlertStore();

        store.threads = [{ id: "thread-a", reply_status: agentReplyStatus.Ready }];
        agentService.summarizeThread.mockRejectedValue({
            response: { status: 409, data: { error: "There is nothing to summarize yet." } },
        });
        const showError = vi.spyOn(alertStore, "showError");

        const summarized = await store.summarizeThread("thread-a");

        expect(summarized).toBe(false);
        expect(store.threads[0].reply_status).toBe(agentReplyStatus.Ready);
        expect(showError).toHaveBeenCalledWith("There is nothing to summarize yet.");
    });

    it("adds every message saved after the last one shown", async () => {
        const store = useAgentsStore();

        showThread(store, { id: "thread-a", reply_status: agentReplyStatus.Ready });
        store.messages = [
            { id: "m1", position: 0, role: "user", text: "Old" },
            { id: "m2", position: 1, role: "agent", text: "Old answer" },
            { id: "local-1", role: "user", text: "Just sent" },
        ];

        const replySteps = [];

        for (let position = 3; position < 80; position++) {
            replySteps.push({ id: `m${position + 1}`, position, role: "agent", text: "" });
        }

        agentService.getThreadMessagesAfter.mockResolvedValue({
            data: {
                thread: store.currentThread,
                messages: [
                    { id: "m3", position: 2, role: "user", text: "Just sent" },
                    ...replySteps,
                ],
                has_older: true,
            },
        });

        await store.reloadCurrentThread();

        const positions = store.messages.map((message) => message.position);

        expect(agentService.getThreadMessagesAfter).toHaveBeenCalledWith("thread-a", 1);
        expect(positions).toEqual([...Array(80).keys()]);
    });

    it("adds each message once when two reloads run at the same time", async () => {
        const store = useAgentsStore();

        showThread(store, { id: "thread-a", reply_status: agentReplyStatus.Ready });
        store.messages = [{ id: "m1", position: 0, role: "user", text: "Old" }];
        agentService.getThreadMessagesAfter.mockResolvedValue({
            data: {
                thread: store.currentThread,
                messages: [{ id: "m2", position: 1, role: "agent", text: "Answer" }],
                has_older: true,
            },
        });

        await Promise.all([store.reloadCurrentThread(), store.reloadCurrentThread()]);

        expect(store.messages.map((message) => message.id)).toEqual(["m1", "m2"]);
    });

    it("learns that a thread started here has older messages once its reply is saved", async () => {
        const store = useAgentsStore();

        showThread(store, { id: "thread-a", reply_status: agentReplyStatus.Writing });
        store.messages = [{ id: "local-1", role: "user", text: "Check every task" }];
        agentService.getThreadMessages.mockResolvedValue({
            data: {
                thread: { id: "thread-a", reply_status: agentReplyStatus.Ready },
                messages: [{ id: "m9", position: 9, role: "agent", text: "Done" }],
                has_older: true,
            },
        });

        await store.reloadCurrentThread();

        expect(store.messages.map((message) => message.id)).toEqual(["m9"]);
        expect(store.hasOlderMessages).toBe(true);
    });

    it("shows the approvals of the open thread when its reply pauses", async () => {
        const store = useAgentsStore();
        const thread = writingThread("thread-a");
        const approval = { tool_call_id: "call-1", tool_name: "post_message", details: [] };
        const pausedThread = { ...thread, reply_status: agentReplyStatus.NeedsApproval };

        showThread(store, thread);
        store.threads = [{ ...thread }];
        agentService.getThreadMessages.mockResolvedValue({
            data: { thread: pausedThread, messages: [], approvals: [approval] },
        });

        store.handleReplyEvent(agentEvents.ApprovalNeeded, {
            thread_id: "thread-a",
            approvals: [approval],
        });
        await vi.waitFor(() => expect(store.approvals).toEqual([approval]));

        expect(store.currentThread.reply_status).toBe(agentReplyStatus.NeedsApproval);
        expect(store.threads[0].reply_status).toBe(agentReplyStatus.NeedsApproval);
    });

    it("marks another thread as needing approval without showing its cards", () => {
        const store = useAgentsStore();

        showThread(store, writingThread("thread-a"));
        store.threads = [writingThread("thread-b")];

        store.handleReplyEvent(agentEvents.ApprovalNeeded, {
            thread_id: "thread-b",
            approvals: [{ tool_call_id: "call-1", tool_name: "post_message", details: [] }],
        });

        expect(store.approvals).toEqual([]);
        expect(store.threads[0].reply_status).toBe(agentReplyStatus.NeedsApproval);
    });

    it("carries the reply on after the last approval", async () => {
        const store = useAgentsStore();

        showThread(store, { id: "thread-a", reply_status: agentReplyStatus.NeedsApproval });
        store.approvals = [{ tool_call_id: "call-1", tool_name: "post_message", details: [] }];
        agentService.approveToolCall.mockResolvedValue({});

        await store.decideToolCall("call-1", true);

        expect(agentService.approveToolCall).toHaveBeenCalledWith("thread-a", "call-1");
        expect(store.approvals).toEqual([]);
        expect(store.currentThread.reply_status).toBe(agentReplyStatus.Writing);
        expect(store.decidingToolCallIds).toEqual([]);
    });

    it("shows the reply writing while an approved action runs", async () => {
        const store = useAgentsStore();

        showThread(store, { id: "thread-a", reply_status: agentReplyStatus.NeedsApproval });
        store.approvals = [
            { tool_call_id: "call-1", tool_name: "post_message", details: [] },
            { tool_call_id: "call-2", tool_name: "post_message", details: [] },
        ];
        agentService.declineToolCall.mockResolvedValue({});

        await store.decideToolCall("call-1", false);

        expect(agentService.declineToolCall).toHaveBeenCalledWith("thread-a", "call-1");
        expect(store.approvals.map((item) => item.tool_call_id)).toEqual(["call-2"]);
        expect(store.currentThread.reply_status).toBe(agentReplyStatus.Writing);
    });

    it("reloads the thread when a decision fails", async () => {
        const store = useAgentsStore();
        const thread = { id: "thread-a", reply_status: agentReplyStatus.NeedsApproval };
        const approval = { tool_call_id: "call-1", tool_name: "post_message", details: [] };

        showThread(store, thread);
        store.approvals = [approval];
        agentService.approveToolCall.mockRejectedValue(new Error("conflict"));
        agentService.getThreadMessages.mockResolvedValue({
            data: { thread, messages: [], approvals: [approval] },
        });

        await store.decideToolCall("call-1", true);
        await vi.waitFor(() => expect(agentService.getThreadMessages).toHaveBeenCalled());

        expect(store.decidingToolCallIds).toEqual([]);
    });

    it("approves every request in turn", async () => {
        const store = useAgentsStore();

        showThread(store, { id: "thread-a", reply_status: agentReplyStatus.NeedsApproval });
        store.approvals = [
            { tool_call_id: "call-1", tool_name: "post_message", details: [] },
            { tool_call_id: "call-2", tool_name: "create_task", details: [] },
        ];
        agentService.approveToolCall.mockResolvedValue({});

        const approving = store.approveAll(["call-1", "call-2"]);

        await vi.waitFor(() => expect(agentService.approveToolCall).toHaveBeenCalledTimes(1));

        // The server refuses the next decision until the first action has run.
        await Promise.resolve();
        expect(agentService.approveToolCall).toHaveBeenCalledTimes(1);

        store.setReplyStatus("thread-a", agentReplyStatus.NeedsApproval);
        await approving;

        const approvedIds = agentService.approveToolCall.mock.calls.map((call) => call[1]);

        expect(approvedIds).toEqual(["call-1", "call-2"]);
        expect(store.approvals).toEqual([]);
        expect(store.currentThread.reply_status).toBe(agentReplyStatus.Writing);
    });

    it("stops approving the rest when one approval fails", async () => {
        const store = useAgentsStore();
        const thread = { id: "thread-a", reply_status: agentReplyStatus.NeedsApproval };

        showThread(store, thread);
        store.approvals = [
            { tool_call_id: "call-1", tool_name: "post_message", details: [] },
            { tool_call_id: "call-2", tool_name: "create_task", details: [] },
        ];
        agentService.approveToolCall.mockRejectedValue(new Error("conflict"));
        agentService.getThreadMessages.mockResolvedValue({
            data: { thread, messages: [], approvals: store.approvals },
        });

        await store.approveAll(["call-1", "call-2"]);

        expect(agentService.approveToolCall).toHaveBeenCalledTimes(1);
    });

    it("shows why the reply of a reopened thread failed", async () => {
        const store = useAgentsStore();
        const thread = { id: "thread-a", reply_status: "failed", failure_reason: "timeout" };

        agentService.getThreadMessages.mockResolvedValue({
            data: { thread, messages: [], approvals: [] },
        });

        await store.openThread("thread-a");

        expect(store.failureReason).toBe("timeout");
    });

    it("shows the thread opened last when an earlier one loads later", async () => {
        const store = useAgentsStore();
        let finishFirst;

        agentService.getThreadMessages
            .mockImplementationOnce(() => new Promise((resolve) => (finishFirst = resolve)))
            .mockResolvedValueOnce({
                data: { thread: { id: "thread-b" }, messages: [], approvals: [] },
            });

        const first = store.openThread("thread-a");

        await store.openThread("thread-b");

        finishFirst({ data: { thread: { id: "thread-a" }, messages: [], approvals: [] } });
        await first;

        expect(store.currentThread.id).toBe("thread-b");
        expect(store.loadingThread).toBe(false);
    });

    it("stops loading when the user leaves a thread that is still loading", async () => {
        const store = useAgentsStore();
        let finishLoad;

        agentService.getThreadMessages.mockImplementationOnce(
            () => new Promise((resolve) => (finishLoad = resolve)),
        );

        const opening = store.openThread("thread-a");

        store.closeThread();
        finishLoad({ data: { thread: { id: "thread-a" }, messages: [], approvals: [] } });
        await opening;

        expect(store.loadingThread).toBe(false);
        expect(store.currentThread).toBeNull();
    });

    it("does not open a new thread the user has already left", async () => {
        const store = useAgentsStore();
        let finishCreate;

        agentService.createThread.mockImplementation(
            () => new Promise((resolve) => (finishCreate = resolve)),
        );

        const starting = store.startThread("agent-1", "Hello");

        store.cancelPendingStart();
        finishCreate({ data: { id: "thread-new", title: "Hello" } });

        expect(await starting).toBeNull();
        expect(store.currentThread).toBeNull();
        expect(store.threads.map((thread) => thread.id)).toEqual(["thread-new"]);
    });

    it("opens the thread it started", async () => {
        const store = useAgentsStore();

        agentService.createThread.mockResolvedValue({ data: { id: "thread-new", title: "Hello" } });
        agentService.getThreadMessages.mockResolvedValue({
            data: { thread: { id: "thread-new" }, messages: [], approvals: [] },
        });

        const started = await store.startThread("agent-1", "Hello");

        expect(started?.id).toBe("thread-new");
        expect(store.currentThread?.id).toBe("thread-new");
        expect(store.threads.map((thread) => thread.id)).toEqual(["thread-new"]);
    });

    it("renames a thread in the list and the open conversation", async () => {
        const store = useAgentsStore();

        store.threads = [
            { id: "thread-a", title: "Hello", reply_status: agentReplyStatus.Writing },
        ];
        store.currentThread = {
            id: "thread-a",
            title: "Hello",
            reply_status: agentReplyStatus.Writing,
        };

        agentService.renameThread.mockResolvedValue({
            data: { id: "thread-a", title: "Weekly report", reply_status: agentReplyStatus.Ready },
        });

        const renamed = await store.renameThread("thread-a", "Weekly report");

        expect(renamed).toBe(true);
        expect(store.threads[0].title).toBe("Weekly report");
        expect(store.currentThread.title).toBe("Weekly report");
        expect(store.currentThread.reply_status).toBe(agentReplyStatus.Writing);
    });

    it("moves an archived thread out of the list and back again", async () => {
        const store = useAgentsStore();
        const older = { id: "thread-old", title: "Older", updated_at: 100, archived_at: 0 };
        const newer = { id: "thread-new", title: "Newer", updated_at: 300, archived_at: 0 };
        const archived = { id: "thread-a", title: "Report", updated_at: 200, archived_at: 0 };

        store.threads = [newer, archived, older];
        showThread(store, { ...archived });

        agentService.archiveThread.mockResolvedValue({ data: { ...archived, archived_at: 400 } });

        expect(await store.archiveThread("thread-a")).toBe(true);
        expect(store.threads.map((thread) => thread.id)).toEqual(["thread-new", "thread-old"]);
        expect(store.archivedThreads.map((thread) => thread.id)).toEqual(["thread-a"]);
        expect(store.currentThread.archived_at).toBe(400);

        agentService.unarchiveThread.mockResolvedValue({ data: { ...archived, archived_at: 0 } });

        expect(await store.unarchiveThread("thread-a")).toBe(true);
        expect(store.threads.map((thread) => thread.id)).toEqual([
            "thread-new",
            "thread-a",
            "thread-old",
        ]);
        expect(store.archivedThreads).toEqual([]);
        expect(store.currentThread.archived_at).toBe(0);
    });

    it("follows a thread archived and renamed in another tab", () => {
        const store = useAgentsStore();
        const thread = {
            id: "thread-a",
            title: "Hello",
            updated_at: 200,
            archived_at: 0,
            reply_status: agentReplyStatus.NeedsApproval,
        };

        store.threads = [{ ...thread }];
        showThread(store, { ...thread });

        store.applyThreadChange({
            ...thread,
            title: "Launch plan",
            archived_at: 400,
            reply_status: agentReplyStatus.Ready,
        });

        expect(store.threads).toEqual([]);
        expect(store.archivedThreads.map((item) => item.title)).toEqual(["Launch plan"]);
        expect(store.archivedThreads[0].reply_status).toBe(agentReplyStatus.NeedsApproval);
        expect(store.currentThread.title).toBe("Launch plan");
        expect(store.currentThread.archived_at).toBe(400);
    });

    it("closes and forgets a deleted thread", async () => {
        const store = useAgentsStore();
        const thread = { id: "thread-a", title: "Report", reply_status: agentReplyStatus.Ready };

        showThread(store, thread);
        store.threads = [{ ...thread }, { id: "thread-b", title: "Other" }];
        store.messages = [{ id: "m1", role: "user", text: "Hello" }];

        agentService.deleteThread.mockResolvedValue({});

        const deleted = await store.deleteThread("thread-a");

        expect(deleted).toBe(true);
        expect(store.threads.map((item) => item.id)).toEqual(["thread-b"]);
        expect(store.currentThread).toBeNull();
        expect(store.messages).toEqual([]);
    });

    it("keeps a thread that could not be deleted", async () => {
        const store = useAgentsStore();

        store.threads = [{ id: "thread-a", title: "Report" }];

        agentService.deleteThread.mockRejectedValue(new Error("conflict"));

        const deleted = await store.deleteThread("thread-a");

        expect(deleted).toBe(false);
        expect(store.threads).toHaveLength(1);
    });

    it("replaces an agent with its saved version", async () => {
        const store = useAgentsStore();

        store.agents = [
            { id: "agent-a", name: "Planner" },
            { id: "agent-b", name: "Helper" },
        ];

        agentService.updateAgent.mockResolvedValue({
            data: { id: "agent-a", name: "Weekly planner" },
        });

        await store.updateAgent("agent-a", { name: "Weekly planner" });

        expect(store.agents.map((agent) => agent.name)).toEqual(["Weekly planner", "Helper"]);
    });

    it("shows why a save was refused, and a general message otherwise", async () => {
        const store = useAgentsStore();
        const alertStore = useAlertStore();
        const showError = vi.spyOn(alertStore, "showError");

        agentService.updateAgent.mockRejectedValueOnce({
            response: { status: 400, data: { error: "At most 25 steps." } },
        });

        await store.updateAgent("agent-a", { name: "Planner" });

        expect(showError).toHaveBeenLastCalledWith("At most 25 steps.");

        agentService.updateAgent.mockRejectedValueOnce({
            response: { status: 500, data: { error: "agents.save_failed" } },
        });

        await store.updateAgent("agent-a", { name: "Planner" });

        expect(showError).toHaveBeenLastCalledWith("The agent could not be saved.");
    });

    it("forgets a deleted agent", async () => {
        const store = useAgentsStore();

        store.agents = [
            { id: "agent-a", name: "Planner" },
            { id: "agent-b", name: "Helper" },
        ];

        agentService.deleteAgent.mockResolvedValue({});

        const deleted = await store.deleteAgent("agent-a");

        expect(deleted).toBe(true);
        expect(store.agents.map((agent) => agent.id)).toEqual(["agent-b"]);
    });

    it("puts older messages in front", () => {
        const store = useAgentsStore();

        showThread(store, writingThread("thread-a"));
        store.messages = [{ id: "m3", position: 2 }];
        store.hasOlderMessages = true;

        store.prependOlderMessages({
            threadId: "thread-a",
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

    it("keeps the streamed text when it reloads a reply still being written", async () => {
        const store = useAgentsStore();

        showThread(store, { id: "thread-a", reply_status: agentReplyStatus.Writing });
        store.liveText = "The first part";

        agentService.getThreadMessages.mockResolvedValueOnce({
            data: {
                thread: { id: "thread-a", reply_status: agentReplyStatus.Writing },
                messages: [],
            },
        });

        await store.reloadCurrentThread();

        expect(store.liveText).toBe("The first part");

        agentService.getThreadMessages.mockResolvedValueOnce({
            data: {
                thread: { id: "thread-a", reply_status: agentReplyStatus.Ready },
                messages: [],
            },
        });

        await store.reloadCurrentThread();

        expect(store.liveText).toBe("");
    });

    describe("switching threads quickly", () => {
        // answerLater stands in for the server: the answer arrives only when
        // the test lets it.
        function answerLater() {
            let answer;

            const promise = new Promise((resolve) => {
                answer = resolve;
            });

            return { promise, answer };
        }

        it("adds nothing streamed for the old thread while the new one loads", async () => {
            const store = useAgentsStore();

            showThread(store, writingThread("thread-a"));

            const threadB = answerLater();

            agentService.getThreadMessages.mockReturnValueOnce(threadB.promise);

            const opening = store.openThread("thread-b");

            store.handleReplyEvent(agentEvents.ReplyText, {
                thread_id: "thread-a",
                text: "A's answer",
            });
            store.handleReplyEvent(agentEvents.ToolStarted, {
                thread_id: "thread-a",
                tool_call_id: "call-a",
                tool_name: "list_tasks",
            });

            threadB.answer({
                data: {
                    thread: { id: "thread-b", reply_status: agentReplyStatus.Ready },
                    messages: [],
                },
            });
            await opening;

            expect(store.currentThread.id).toBe("thread-b");
            expect(store.liveText).toBe("");
            expect(store.liveTools).toEqual([]);
        });

        it("leaves out older messages asked for before another thread opened", async () => {
            const store = useAgentsStore();

            showThread(store, writingThread("thread-a"));
            store.messages = [{ id: "a3", position: 2 }];
            store.hasOlderMessages = true;

            const olderOfA = answerLater();

            agentService.getThreadMessages.mockReturnValueOnce(olderOfA.promise);

            const fetching = store.fetchOlderMessages();

            showThread(store, writingThread("thread-b"));
            store.messages = [{ id: "b1", position: 0 }];

            olderOfA.answer({ data: { messages: [{ id: "a1", position: 0 }], has_older: false } });
            store.prependOlderMessages(await fetching);

            expect(store.messages.map((message) => message.id)).toEqual(["b1"]);
        });

        it("keeps a failed send's approvals in its own thread", async () => {
            const store = useAgentsStore();

            showThread(store, { id: "thread-a", reply_status: agentReplyStatus.NeedsApproval });
            store.approvals = [{ tool_call_id: "call-a" }];

            const sending = answerLater();

            agentService.sendMessage.mockReturnValueOnce(sending.promise);

            const sent = store.sendMessage("Go on");

            showThread(store, { id: "thread-b", reply_status: agentReplyStatus.Ready });
            store.messages = [{ id: "b1" }];
            store.approvals = [];

            sending.answer(Promise.reject(new Error("offline")));
            await sent;

            expect(store.approvals).toEqual([]);
            expect(store.messages.map((message) => message.id)).toEqual(["b1"]);
        });

        it("keeps a finished reply's approvals in its own thread", async () => {
            const store = useAgentsStore();

            showThread(store, writingThread("thread-a"));

            const reloadOfA = answerLater();

            agentService.getThreadMessages.mockReturnValueOnce(reloadOfA.promise);

            const ending = store.endLiveReply("thread-a", agentReplyStatus.NeedsApproval, [
                { tool_call_id: "call-a" },
            ]);

            showThread(store, { id: "thread-b", reply_status: agentReplyStatus.Ready });
            store.approvals = [];

            reloadOfA.answer({
                data: {
                    thread: { id: "thread-a", reply_status: agentReplyStatus.NeedsApproval },
                    messages: [],
                },
            });
            await ending;

            expect(store.currentThread.id).toBe("thread-b");
            expect(store.approvals).toEqual([]);
        });

        it("stops approving all when another thread is opened", async () => {
            const store = useAgentsStore();

            showThread(store, { id: "thread-a", reply_status: agentReplyStatus.NeedsApproval });
            store.approvals = [{ tool_call_id: "call-1" }, { tool_call_id: "call-2" }];

            const firstDecision = answerLater();

            agentService.approveToolCall.mockReturnValueOnce(firstDecision.promise);
            agentService.getThreadMessages.mockReturnValueOnce(new Promise(() => {}));

            const approving = store.approveAll(["call-1", "call-2"]);

            await vi.waitFor(() => expect(agentService.approveToolCall).toHaveBeenCalledTimes(1));

            store.openThread("thread-b");
            firstDecision.answer({});
            await approving;

            expect(agentService.approveToolCall).toHaveBeenCalledTimes(1);
            expect(agentService.approveToolCall).toHaveBeenCalledWith("thread-a", "call-1");
        });
    });
});
