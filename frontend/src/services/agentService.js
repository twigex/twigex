// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import axios from "./api";
import { useUserStore } from "@/store/user";

function threadPath(threadId) {
    return `/agents/threads/${encodeURIComponent(threadId)}`;
}

// Only the browser knows an automatic time zone, so requests that start a reply
// or show its approvals send the zone and clock the user sees.
function userClock() {
    const userStore = useUserStore();

    return { tz: userStore.getTimezone, clock: userStore.getClockDisplay };
}

const agentService = {
    getAgents() {
        return axios.get("/agents");
    },
    createAgent(input) {
        return axios.post("/agents", input);
    },
    updateAgent(agentId, input) {
        return axios.put(`/agents/${encodeURIComponent(agentId)}`, input);
    },
    deleteAgent(agentId) {
        return axios.delete(`/agents/${encodeURIComponent(agentId)}`);
    },
    getProviderChoices() {
        return axios.get("/agents/models");
    },
    getToolChoices() {
        return axios.get("/agents/tools");
    },
    getThreads() {
        return axios.get("/agents/threads");
    },
    getArchivedThreads() {
        return axios.get("/agents/threads", { params: { archived: true } });
    },
    createThread(agentId, text) {
        return axios.post("/agents/threads", { agent_id: agentId, text }, { params: userClock() });
    },
    getThreadMessages(threadId, beforePosition = 0) {
        const params = userClock();

        if (beforePosition > 0) {
            params.before = beforePosition;
        }

        return axios.get(`${threadPath(threadId)}/messages`, { params });
    },
    getThreadMessagesAfter(threadId, afterPosition) {
        return axios.get(`${threadPath(threadId)}/messages`, {
            params: { ...userClock(), after: afterPosition },
        });
    },
    sendMessage(threadId, text) {
        return axios.post(`${threadPath(threadId)}/messages`, { text }, { params: userClock() });
    },
    editMessage(threadId, messageId, text) {
        return axios.post(
            `${threadPath(threadId)}/messages/${encodeURIComponent(messageId)}/edit`,
            { text },
            { params: userClock() },
        );
    },
    archiveThread(threadId) {
        return axios.post(`${threadPath(threadId)}/archive`);
    },
    unarchiveThread(threadId) {
        return axios.post(`${threadPath(threadId)}/unarchive`);
    },
    renameThread(threadId, title) {
        return axios.put(threadPath(threadId), { title });
    },
    deleteThread(threadId) {
        return axios.delete(threadPath(threadId));
    },
    summarizeThread(threadId) {
        return axios.post(`${threadPath(threadId)}/summarize`);
    },
    stopReply(threadId) {
        return axios.post(`${threadPath(threadId)}/stop`);
    },
    approveToolCall(threadId, toolCallId) {
        return axios.post(
            `${threadPath(threadId)}/tool-calls/${encodeURIComponent(toolCallId)}/approve`,
            null,
            { params: userClock() },
        );
    },
    declineToolCall(threadId, toolCallId) {
        return axios.post(
            `${threadPath(threadId)}/tool-calls/${encodeURIComponent(toolCallId)}/decline`,
            null,
            { params: userClock() },
        );
    },
};

export default agentService;
