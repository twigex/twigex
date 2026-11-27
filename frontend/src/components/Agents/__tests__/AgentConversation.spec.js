// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";

vi.mock("@/services/agentService", () => ({
    default: {
        getAgents: async () => ({
            data: [{ id: "agent-1", name: "Report writer", is_system: false }],
        }),
        getThreadMessages: async () => ({
            data: {
                thread: {
                    id: "thread-1",
                    agent_id: "agent-1",
                    title: "Weekly report",
                    reply_status: "writing",
                },
                messages: [
                    { id: "m1", role: "user", text: "Write the report", created_at: 100 },
                    {
                        id: "m2",
                        role: "agent",
                        text: "",
                        tool_calls: [{ id: "c1", tool_name: "search_messages" }],
                        created_at: 101,
                    },
                    { id: "m3", role: "tool_result", text: "ok", tool_call_id: "c1" },
                    { id: "m4", role: "agent", text: "**Done**", created_at: 102 },
                ],
            },
        }),
    },
}));

vi.mock("@/js/websocket", () => ({
    onReconnect: () => () => {},
}));

vi.mock("@/composables/useDateOperations", () => ({
    default: () => ({
        getDateAndTime: () => "10:00",
    }),
}));

import AgentConversation from "@/components/Agents/AgentConversation.vue";
import { useAgentsStore } from "@/store/agents";
import { useUserStore } from "@/store/user";

describe("AgentConversation", () => {
    beforeEach(() => {
        setActivePinia(createPinia());
    });

    it("shows the saved reply, the live reply and the stop button", async () => {
        const userStore = useUserStore();

        userStore.user = { id: "user-a", name: "Anna", lastname: "Kalnina" };

        const wrapper = mount(AgentConversation, {
            props: { threadId: "thread-1" },
        });

        await flushPromises();

        const agentsStore = useAgentsStore();

        agentsStore.handleReplyEvent("agent_reply_text", {
            thread_id: "thread-1",
            text: "Working on the next part",
        });
        await flushPromises();

        const text = wrapper.text();

        expect(text).toContain("Weekly report");
        expect(text).toContain("Report writer");
        expect(text).toContain("Write the report");
        expect(text).toContain("Done");
        expect(text).toContain("Used Search messages");
        expect(text).toContain("Working on the next part");
        expect(text).toContain("Stop");
    });
});
