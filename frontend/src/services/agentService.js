// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import axios from "./api";

function threadPath(threadId) {
    return `/agents/threads/${encodeURIComponent(threadId)}`;
}

const agentService = {
    getAgents() {
        return axios.get("/agents");
    },
    createAgent(input) {
        return axios.post("/agents", input);
    },
    getProviderChoices() {
        return axios.get("/agents/models");
    },
    getThreads() {
        return axios.get("/agents/threads");
    },
    createThread(agentId, text) {
        return axios.post("/agents/threads", { agent_id: agentId, text });
    },
    getThreadMessages(threadId, beforePosition = 0) {
        const params = {};

        if (beforePosition > 0) {
            params.before = beforePosition;
        }

        return axios.get(`${threadPath(threadId)}/messages`, { params });
    },
    sendMessage(threadId, text) {
        return axios.post(`${threadPath(threadId)}/messages`, { text });
    },
    stopReply(threadId) {
        return axios.post(`${threadPath(threadId)}/stop`);
    },
};

export default agentService;
