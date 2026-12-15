// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { defineStore } from "pinia";
import agentService from "@/services/agentService";
import { useAlertStore } from "@/store/alerts";
import { t } from "@/i18n";
import { agentEvents, agentReplyStatus, agentRoles } from "@/constants/agents";

// Messages typed here have no position until the server saves them.
function savedMessages(messages) {
    return messages.filter((message) => message.position !== undefined);
}

function lastSavedPosition(messages) {
    let last = -1;

    for (const message of messages) {
        if (message.position !== undefined && message.position > last) {
            last = message.position;
        }
    }

    return last;
}

function showError(key) {
    const alertStore = useAlertStore();

    alertStore.showError(t.value(key));
}

// A refused save says what to change, such as the highest limits allowed, or
// why it can't happen now, such as a reply still being written.
function showSaveError(error, fallbackKey = "agents.errors.save") {
    const status = error?.response?.status;
    const refused = status === 400 || status === 409;
    const message = error?.response?.data?.error;

    if (refused && message) {
        useAlertStore().showError(message);

        return;
    }

    showError(fallbackKey);
}

function newestFirst(threads) {
    return [...threads].sort((first, second) => second.updated_at - first.updated_at);
}

export const useAgentsStore = defineStore("agents", {
    state: () => ({
        agents: [],
        agentsLoaded: false,
        providerChoices: [],
        toolChoices: [],
        threads: [],
        threadsLoaded: false,
        archivedThreads: [],
        archivedThreadsLoaded: false,
        currentThread: null,
        openingThreadId: null,
        pendingStart: null,
        startCount: 0,
        messages: [],
        hasOlderMessages: false,
        loadingThread: false,
        liveText: "",
        liveTools: [],
        summarizing: false,
        failureReason: "",
        approvals: [],
        decidingToolCallIds: [],
    }),
    getters: {
        isReplying: (state) => state.currentThread?.reply_status === agentReplyStatus.Writing,
        isSummarized: (state) => {
            return state.messages.some((message) => message.role === agentRoles.Summary);
        },
        agentById: (state) => (agentId) => state.agents.find((agent) => agent.id === agentId),
    },
    actions: {
        async loadAgents() {
            try {
                const { data } = await agentService.getAgents();

                this.agents = data || [];
                this.agentsLoaded = true;
            } catch {
                showError("agents.errors.load");
            }
        },
        async loadProviderChoices() {
            try {
                const { data } = await agentService.getProviderChoices();

                this.providerChoices = data || [];
            } catch {
                showError("agents.errors.load");
            }
        },
        async loadToolChoices() {
            try {
                const { data } = await agentService.getToolChoices();

                this.toolChoices = data || [];
            } catch {
                showError("agents.errors.load");
            }
        },
        async loadThreads() {
            try {
                const { data } = await agentService.getThreads();

                this.threads = data || [];
                this.threadsLoaded = true;
            } catch {
                showError("agents.errors.load");
            }
        },
        // Only the thread asked for last is shown, whichever answer comes last.
        async openThread(threadId) {
            this.openingThreadId = threadId;
            this.pendingStart = null;
            this.loadingThread = true;
            this.resetLiveReply();

            try {
                const { data } = await agentService.getThreadMessages(threadId);

                if (this.openingThreadId !== threadId) {
                    return;
                }

                this.currentThread = data.thread;
                this.failureReason = data.thread.failure_reason || "";
                this.messages = data.messages || [];
                this.hasOlderMessages = data.has_older;
                this.approvals = data.approvals || [];
            } catch {
                if (this.openingThreadId !== threadId) {
                    return;
                }

                this.currentThread = null;
                this.messages = [];
                this.hasOlderMessages = false;
                this.approvals = [];
                showError("agents.errors.load");
            } finally {
                if (this.openingThreadId === threadId) {
                    this.loadingThread = false;
                }
            }
        },
        async reloadCurrentThread() {
            if (!this.currentThread) {
                return false;
            }

            const threadId = this.currentThread.id;

            try {
                // Asking for what came after the last message shown gets a
                // reply whole, however many messages it added.
                const lastShown = lastSavedPosition(this.messages);

                let response;

                if (lastShown < 0) {
                    response = await agentService.getThreadMessages(threadId);
                } else {
                    response = await agentService.getThreadMessagesAfter(threadId, lastShown);
                }

                const data = response.data;

                if (!this.isShowing(threadId)) {
                    return false;
                }

                this.currentThread = data.thread;
                this.failureReason = data.thread.failure_reason || "";
                // Another reload may have added some of them already.
                const lastNow = lastSavedPosition(this.messages);
                const newMessages = (data.messages || []).filter(
                    (message) => message.position > lastNow,
                );

                this.messages = [...savedMessages(this.messages), ...newMessages];
                this.approvals = data.approvals || [];

                // A thread started here showed only the question typed, so
                // whether it has older messages is known only now.
                if (lastShown < 0) {
                    this.hasOlderMessages = data.has_older;
                }

                // A reply is saved only when it ends, so while it is still
                // being written the text streamed so far exists only here.
                if (data.thread.reply_status !== agentReplyStatus.Writing) {
                    this.liveText = "";
                    this.liveTools = [];
                    this.summarizing = false;
                }

                this.updateThreadInList(data.thread);

                return true;
            } catch {
                showError("agents.errors.load");

                return false;
            }
        },
        // The live reply stays on screen until the saved messages replace it
        // in one go, so the answer does not vanish while they load.
        async endLiveReply(threadId, status, approvals = []) {
            if (!this.isShowing(threadId)) {
                this.setReplyStatus(threadId, status);

                return;
            }

            const reloaded = await this.reloadCurrentThread();

            if (reloaded) {
                return;
            }

            this.setReplyStatus(threadId, status);

            if (this.isShowing(threadId)) {
                this.approvals = approvals;
            }
        },
        async fetchOlderMessages() {
            const oldest = this.messages[0];

            if (!this.currentThread || !this.hasOlderMessages || !oldest) {
                return null;
            }

            const threadId = this.currentThread.id;

            try {
                const { data } = await agentService.getThreadMessages(threadId, oldest.position);

                return { ...data, threadId };
            } catch {
                showError("agents.errors.load");

                return null;
            }
        },
        // A page asked for before another thread was opened belongs to that
        // first thread, so it is left out.
        prependOlderMessages(page) {
            if (!this.isShowing(page.threadId)) {
                return;
            }

            this.messages = [...page.messages, ...this.messages];
            this.hasOlderMessages = page.has_older;
        },
        closeThread() {
            this.openingThreadId = null;
            this.pendingStart = null;
            this.loadingThread = false;
            this.currentThread = null;
            this.messages = [];
            this.hasOlderMessages = false;
            this.approvals = [];
            this.resetLiveReply();
        },
        // The new thread is opened only if the user is still waiting for it;
        // returns null when it was not.
        async startThread(agentId, text) {
            // A number, because state hands back a reactive copy of an object,
            // which never equals the object put in.
            this.startCount += 1;

            const start = this.startCount;

            this.pendingStart = start;

            try {
                const { data } = await agentService.createThread(agentId, text);

                this.threads.unshift(data);

                if (this.pendingStart !== start) {
                    return null;
                }

                this.pendingStart = null;
                this.openingThreadId = data.id;
                this.currentThread = data;
                this.messages = [this.localUserMessage(text)];
                this.resetLiveReply();

                // Events sent before this request returned were dropped, because the
                // thread was not current yet. Reloading catches a reply that already ended.
                this.reloadCurrentThread();

                return data;
            } catch {
                if (this.pendingStart === start) {
                    this.pendingStart = null;
                }

                showError("agents.errors.send");

                return null;
            }
        },
        cancelPendingStart() {
            this.pendingStart = null;
        },
        async sendMessage(text) {
            if (!this.currentThread) {
                return false;
            }

            const threadId = this.currentThread.id;
            const previousStatus = this.currentThread.reply_status;
            const localMessage = this.localUserMessage(text);

            const previousApprovals = this.approvals;

            this.resetLiveReply();
            this.messages.push(localMessage);
            this.approvals = [];
            this.setReplyStatus(threadId, agentReplyStatus.Writing);

            try {
                await agentService.sendMessage(threadId, text);

                return true;
            } catch {
                if (this.isShowing(threadId)) {
                    this.messages = this.messages.filter(
                        (message) => message.id !== localMessage.id,
                    );
                    this.approvals = previousApprovals;
                }

                this.setReplyStatus(threadId, previousStatus);
                showError("agents.errors.send");

                return false;
            }
        },
        async editMessage(messageId, text) {
            if (!this.currentThread) {
                return false;
            }

            const threadId = this.currentThread.id;
            const edited = this.messages.find((message) => message.id === messageId);

            if (!edited || edited.position === undefined) {
                return false;
            }

            const previousMessages = this.messages;
            const previousStatus = this.currentThread.reply_status;
            const previousApprovals = this.approvals;
            const kept = savedMessages(this.messages).filter(
                (message) => message.position < edited.position,
            );

            this.resetLiveReply();
            this.messages = [...kept, this.localUserMessage(text)];
            this.approvals = [];
            this.setReplyStatus(threadId, agentReplyStatus.Writing);

            try {
                await agentService.editMessage(threadId, messageId, text);

                return true;
            } catch {
                if (this.isShowing(threadId)) {
                    this.messages = previousMessages;
                    this.approvals = previousApprovals;
                }

                this.setReplyStatus(threadId, previousStatus);
                showError("agents.errors.edit");

                return false;
            }
        },
        // Another tab showing the thread drops the replaced messages too, so
        // the reply that follows is added after the right ones.
        applyMessagesReplaced(data) {
            this.setReplyStatus(data.thread_id, agentReplyStatus.Writing);

            if (!this.isShowing(data.thread_id)) {
                return;
            }

            this.messages = this.messages.filter((message) => {
                return message.position === undefined || message.position < data.from_position;
            });
            this.approvals = [];
        },
        // Summarizing runs like a reply: the thread shows as writing until
        // the summary is saved, and the same events end it.
        async summarizeThread(threadId) {
            const thread = this.threads.find((item) => item.id === threadId);
            const previousStatus = thread?.reply_status ?? agentReplyStatus.Ready;

            const showing = this.isShowing(threadId);

            if (showing) {
                this.resetLiveReply();
                this.summarizing = true;
            }

            this.setReplyStatus(threadId, agentReplyStatus.Writing);

            try {
                await agentService.summarizeThread(threadId);

                return true;
            } catch (error) {
                if (showing) {
                    this.summarizing = false;
                }

                this.setReplyStatus(threadId, previousStatus);
                showSaveError(error, "agents.errors.summarize");

                return false;
            }
        },
        async stopReply() {
            if (!this.currentThread) {
                return;
            }

            try {
                await agentService.stopReply(this.currentThread.id);
            } catch {
                showError("agents.errors.stop");
            }
        },
        async decideToolCall(toolCallId, approved) {
            if (!this.currentThread || this.decidingToolCallIds.includes(toolCallId)) {
                return false;
            }

            const threadId = this.currentThread.id;

            this.decidingToolCallIds.push(toolCallId);

            // Every decision resumes the reply until it has run the action, and
            // its first events can arrive before this request returns.
            this.resetLiveReply();
            this.setReplyStatus(threadId, agentReplyStatus.Writing);

            try {
                if (approved) {
                    await agentService.approveToolCall(threadId, toolCallId);
                } else {
                    await agentService.declineToolCall(threadId, toolCallId);
                }

                if (this.isShowing(threadId)) {
                    this.approvals = this.approvals.filter(
                        (item) => item.tool_call_id !== toolCallId,
                    );
                }

                return true;
            } catch {
                showError("agents.errors.decide");
                this.reloadCurrentThread();

                return false;
            } finally {
                this.decidingToolCallIds = this.decidingToolCallIds.filter(
                    (id) => id !== toolCallId,
                );
            }
        },
        // One at a time, so a failure stops the rest from being approved. The
        // server takes the next decision only once the last action has run.
        async approveAll(toolCallIds) {
            const threadId = this.currentThread?.id;

            for (const toolCallId of toolCallIds) {
                await this.waitForReplyToPause(threadId);

                const stillWaiting =
                    this.isShowing(threadId) &&
                    this.approvals.some((item) => item.tool_call_id === toolCallId);

                if (!stillWaiting) {
                    return;
                }

                const approved = await this.decideToolCall(toolCallId, true);

                if (!approved) {
                    return;
                }
            }
        },
        waitForReplyToPause(threadId) {
            const paused = () => !this.isShowing(threadId) || !this.isReplying;

            if (paused()) {
                return Promise.resolve();
            }

            return new Promise((resolve) => {
                const stopWatching = this.$subscribe(() => {
                    if (paused()) {
                        stopWatching();
                        resolve();
                    }
                });
            });
        },
        async loadArchivedThreads() {
            try {
                const { data } = await agentService.getArchivedThreads();

                this.archivedThreads = data || [];
                this.archivedThreadsLoaded = true;
            } catch {
                showError("agents.errors.load");
            }
        },
        async archiveThread(threadId) {
            try {
                const { data } = await agentService.archiveThread(threadId);

                this.applyThreadChange(data);

                return true;
            } catch (error) {
                showSaveError(error, "agents.errors.archive");

                return false;
            }
        },
        async unarchiveThread(threadId) {
            try {
                const { data } = await agentService.unarchiveThread(threadId);

                this.applyThreadChange(data);

                return true;
            } catch (error) {
                showSaveError(error, "agents.errors.unarchive");

                return false;
            }
        },
        // A rename, archive or unarchive, made here or in another tab. The
        // listed reply status is kept, because reply events keep that one current.
        applyThreadChange(changed) {
            const listed = [...this.threads, ...this.archivedThreads].find((thread) => {
                return thread.id === changed.id;
            });
            const thread = {
                ...changed,
                reply_status: listed?.reply_status ?? changed.reply_status,
            };
            const threadsInUse = this.threads.filter((item) => item.id !== thread.id);
            const archivedThreads = this.archivedThreads.filter((item) => item.id !== thread.id);

            if (thread.archived_at) {
                this.threads = threadsInUse;
                this.archivedThreads = newestFirst([thread, ...archivedThreads]);
            } else {
                this.threads = newestFirst([thread, ...threadsInUse]);
                this.archivedThreads = archivedThreads;
            }

            if (this.currentThread?.id === thread.id) {
                this.currentThread.title = thread.title;
                this.currentThread.archived_at = thread.archived_at;
            }
        },
        async renameThread(threadId, title) {
            try {
                const { data } = await agentService.renameThread(threadId, title);

                this.applyThreadChange(data);

                return true;
            } catch (error) {
                showSaveError(error, "agents.errors.rename");

                return false;
            }
        },
        async deleteThread(threadId) {
            try {
                await agentService.deleteThread(threadId);
            } catch (error) {
                showSaveError(error, "agents.errors.delete");

                return false;
            }

            this.removeThread(threadId);

            return true;
        },
        removeThread(threadId) {
            this.threads = this.threads.filter((thread) => thread.id !== threadId);
            this.archivedThreads = this.archivedThreads.filter((thread) => thread.id !== threadId);

            if (this.currentThread?.id === threadId) {
                this.closeThread();
            }
        },
        async createAgent(input) {
            try {
                const { data } = await agentService.createAgent(input);

                this.agents.push(data);

                return data;
            } catch (error) {
                showSaveError(error);

                return null;
            }
        },
        async updateAgent(agentId, input) {
            try {
                const { data } = await agentService.updateAgent(agentId, input);
                const index = this.agents.findIndex((agent) => agent.id === agentId);

                if (index >= 0) {
                    this.agents[index] = data;
                }

                return data;
            } catch (error) {
                showSaveError(error);

                return null;
            }
        },
        async deleteAgent(agentId) {
            try {
                await agentService.deleteAgent(agentId);
            } catch {
                showError("agents.errors.delete_agent");

                return false;
            }

            this.agents = this.agents.filter((agent) => agent.id !== agentId);

            return true;
        },
        handleReplyEvent(eventName, data) {
            const isCurrentThread = this.isShowing(data.thread_id);

            if (isCurrentThread && eventName === agentEvents.SummaryStarted) {
                this.summarizing = true;

                return;
            }

            if (isCurrentThread && eventName === agentEvents.SummaryEnded) {
                this.summarizing = false;

                return;
            }

            if (eventName === agentEvents.ReplyFinished) {
                this.endLiveReply(data.thread_id, agentReplyStatus.Ready);

                return;
            }

            if (eventName === agentEvents.ApprovalNeeded) {
                this.endLiveReply(
                    data.thread_id,
                    agentReplyStatus.NeedsApproval,
                    data.approvals || [],
                );

                return;
            }

            if (eventName === agentEvents.ReplyFailed) {
                if (isCurrentThread) {
                    this.failureReason = data.reason;
                }

                this.endLiveReply(data.thread_id, data.status);

                return;
            }

            if (!isCurrentThread) {
                return;
            }

            if (eventName === agentEvents.ReplyText) {
                this.liveText += data.text;

                return;
            }

            if (eventName === agentEvents.ToolStarted) {
                this.liveTools.push({
                    id: data.tool_call_id,
                    toolName: data.tool_name,
                    finished: false,
                    isError: false,
                });

                return;
            }

            if (eventName === agentEvents.ToolFinished) {
                const tool = this.liveTools.find((item) => item.id === data.tool_call_id);

                if (tool) {
                    tool.finished = true;
                    tool.isError = data.is_error;
                }
            }
        },
        // isShowing says whether the thread is the one on screen and the one
        // last asked for. While another thread loads, the old one is still on
        // screen, and nothing that arrives for it may be added any more.
        isShowing(threadId) {
            return this.currentThread?.id === threadId && this.openingThreadId === threadId;
        },
        setReplyStatus(threadId, status) {
            if (this.currentThread?.id === threadId) {
                this.currentThread.reply_status = status;
            }

            const thread = this.threads.find((item) => item.id === threadId);

            if (thread) {
                thread.reply_status = status;
            }
        },
        updateThreadInList(updatedThread) {
            for (const list of [this.threads, this.archivedThreads]) {
                const index = list.findIndex((item) => item.id === updatedThread.id);

                if (index >= 0) {
                    list[index] = updatedThread;
                }
            }
        },
        resetLiveReply() {
            this.liveText = "";
            this.liveTools = [];
            this.summarizing = false;
            this.failureReason = "";
        },
        localUserMessage(text) {
            return {
                id: `local-${Date.now()}`,
                role: agentRoles.User,
                text,
                tool_calls: [],
                created_at: Math.floor(Date.now() / 1000),
            };
        },
    },
});
