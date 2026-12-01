// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { defineStore } from "pinia";
import agentService from "@/services/agentService";
import { useAlertStore } from "@/store/alerts";
import { t } from "@/i18n";
import { agentEvents, agentReplyStatus, agentRoles } from "@/constants/agents";

// A reload brings only the newest page. Older pages the reader already
// scrolled up to stay, so the view does not jump.
function keepOlderMessages(currentMessages, newestPage) {
    if (!newestPage.length) {
        return currentMessages;
    }

    const firstNewPosition = newestPage[0].position;
    const olderMessages = currentMessages.filter((message) => {
        return message.position !== undefined && message.position < firstNewPosition;
    });

    return [...olderMessages, ...newestPage];
}

function showError(key) {
    const alertStore = useAlertStore();

    alertStore.showError(t.value(key));
}

export const useAgentsStore = defineStore("agents", {
    state: () => ({
        agents: [],
        providerChoices: [],
        toolChoices: [],
        threads: [],
        threadsLoaded: false,
        currentThread: null,
        messages: [],
        hasOlderMessages: false,
        loadingThread: false,
        liveText: "",
        liveTools: [],
        failureReason: "",
        approvals: [],
        decidingToolCallIds: [],
    }),
    getters: {
        isReplying: (state) => state.currentThread?.reply_status === agentReplyStatus.Writing,
        agentById: (state) => (agentId) => state.agents.find((agent) => agent.id === agentId),
    },
    actions: {
        async loadAgents() {
            try {
                const { data } = await agentService.getAgents();

                this.agents = data || [];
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
        async openThread(threadId) {
            this.loadingThread = true;
            this.resetLiveReply();

            try {
                const { data } = await agentService.getThreadMessages(threadId);

                this.currentThread = data.thread;
                this.messages = data.messages || [];
                this.hasOlderMessages = data.has_older;
                this.approvals = data.approvals || [];
            } catch {
                this.currentThread = null;
                this.messages = [];
                this.hasOlderMessages = false;
                this.approvals = [];
                showError("agents.errors.load");
            } finally {
                this.loadingThread = false;
            }
        },
        async reloadCurrentThread() {
            if (!this.currentThread) {
                return;
            }

            try {
                const { data } = await agentService.getThreadMessages(this.currentThread.id);

                this.currentThread = data.thread;
                this.messages = keepOlderMessages(this.messages, data.messages || []);
                this.approvals = data.approvals || [];
                this.liveText = "";
                this.liveTools = [];
                this.updateThreadInList(data.thread);
            } catch {
                showError("agents.errors.load");
            }
        },
        async fetchOlderMessages() {
            const oldest = this.messages[0];

            if (!this.currentThread || !this.hasOlderMessages || !oldest) {
                return null;
            }

            try {
                const { data } = await agentService.getThreadMessages(
                    this.currentThread.id,
                    oldest.position,
                );

                return data;
            } catch {
                showError("agents.errors.load");

                return null;
            }
        },
        prependOlderMessages(page) {
            this.messages = [...page.messages, ...this.messages];
            this.hasOlderMessages = page.has_older;
        },
        closeThread() {
            this.currentThread = null;
            this.messages = [];
            this.hasOlderMessages = false;
            this.approvals = [];
            this.resetLiveReply();
        },
        async startThread(agentId, text) {
            try {
                const { data } = await agentService.createThread(agentId, text);

                this.threads.unshift(data);
                this.currentThread = data;
                this.messages = [this.localUserMessage(text)];
                this.resetLiveReply();

                // Events sent before this request returned were dropped, because the
                // thread was not current yet. Reloading catches a reply that already ended.
                this.reloadCurrentThread();

                return data;
            } catch {
                showError("agents.errors.send");

                return null;
            }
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
                this.messages = this.messages.filter((message) => message.id !== localMessage.id);
                this.approvals = previousApprovals;
                this.setReplyStatus(threadId, previousStatus);
                showError("agents.errors.send");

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
                return;
            }

            const threadId = this.currentThread.id;
            const otherApprovals = this.approvals.filter(
                (item) => item.tool_call_id !== toolCallId,
            );

            this.decidingToolCallIds.push(toolCallId);

            // The reply carries on as soon as the last one is decided, and its
            // first events can arrive before this request returns.
            if (!otherApprovals.length) {
                this.resetLiveReply();
                this.setReplyStatus(threadId, agentReplyStatus.Writing);
            }

            try {
                if (approved) {
                    await agentService.approveToolCall(threadId, toolCallId);
                } else {
                    await agentService.declineToolCall(threadId, toolCallId);
                }

                this.approvals = this.approvals.filter((item) => item.tool_call_id !== toolCallId);
            } catch {
                showError("agents.errors.decide");
                this.reloadCurrentThread();
            } finally {
                this.decidingToolCallIds = this.decidingToolCallIds.filter(
                    (id) => id !== toolCallId,
                );
            }
        },
        async createAgent(input) {
            try {
                const { data } = await agentService.createAgent(input);

                this.agents.push(data);

                return data;
            } catch {
                showError("agents.errors.save");

                return null;
            }
        },
        handleReplyEvent(eventName, data) {
            const isCurrentThread = this.currentThread?.id === data.thread_id;

            if (eventName === agentEvents.ReplyFinished) {
                this.setReplyStatus(data.thread_id, agentReplyStatus.Ready);
                if (isCurrentThread) this.reloadCurrentThread();

                return;
            }

            if (eventName === agentEvents.ApprovalNeeded) {
                this.setReplyStatus(data.thread_id, agentReplyStatus.NeedsApproval);
                if (isCurrentThread) {
                    this.approvals = data.approvals || [];
                    this.reloadCurrentThread();
                }

                return;
            }

            if (eventName === agentEvents.ReplyFailed) {
                this.setReplyStatus(data.thread_id, data.status);
                if (isCurrentThread) {
                    this.failureReason = data.reason;
                    this.reloadCurrentThread();
                }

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
            const index = this.threads.findIndex((item) => item.id === updatedThread.id);

            if (index >= 0) {
                this.threads[index] = updatedThread;
            }
        },
        resetLiveReply() {
            this.liveText = "";
            this.liveTools = [];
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
