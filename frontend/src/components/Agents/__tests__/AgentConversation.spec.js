// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";

vi.mock("@/services/agentService", () => ({
    default: {
        getAgents: async () => ({
            data: [
                {
                    id: "agent-1",
                    name: "Report writer",
                    provider_name: "OpenRouter",
                    model: "gpt-5-mini",
                    is_system: false,
                },
            ],
        }),
        unarchiveThread: async () => ({
            data: { id: "thread-1", agent_id: "agent-1", title: "Weekly report", archived_at: 0 },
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
import DateSeparator from "@/components/Chat/Messages/DateSeparator.vue";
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
        expect(text).toContain("Model: OpenRouter · gpt-5-mini");
        expect(text).toContain("Write the report");
        expect(text).toContain("Done");
        expect(text).toContain("Used Search messages");
        expect(text).toContain("Working on the next part");
        expect(text).toContain("Stop");
    });

    it("marks the day once above the messages written on it", async () => {
        const wrapper = mount(AgentConversation, {
            props: { threadId: "thread-1" },
        });

        await flushPromises();

        expect(wrapper.findAllComponents(DateSeparator)).toHaveLength(1);
    });

    it("shows approval requests one at a time", async () => {
        const wrapper = mount(AgentConversation, {
            props: { threadId: "thread-1" },
        });

        await flushPromises();

        const agentsStore = useAgentsStore();

        agentsStore.approvals = [
            { tool_call_id: "a1", tool_name: "post_message", details: [] },
            { tool_call_id: "a2", tool_name: "create_task", details: [] },
            { tool_call_id: "a3", tool_name: "create_channel", details: [] },
        ];
        await flushPromises();

        expect(wrapper.findAll("section")).toHaveLength(1);
        expect(wrapper.find("section").text()).toContain("1 of 3");
        expect(wrapper.find("section").text()).toContain("Post and reply to messages");

        await wrapper.find('button[aria-label="Next request"]').trigger("click");

        expect(wrapper.find("section").text()).toContain("2 of 3");
        expect(wrapper.find("section").text()).toContain("Create tasks");

        agentsStore.approvals = agentsStore.approvals.filter((item) => item.tool_call_id !== "a1");
        await flushPromises();

        expect(wrapper.find("section").text()).toContain("1 of 2");
        expect(wrapper.find("section").text()).toContain("Create tasks");

        agentsStore.approvals = agentsStore.approvals.filter((item) => item.tool_call_id !== "a2");
        await flushPromises();

        expect(wrapper.find("section").text()).toContain("Needs approval");
        expect(wrapper.find("section").text()).toContain("Create channels");
        expect(wrapper.find("section").text()).not.toContain("1 of 1");
    });

    it("warns before approving all when some requests were not opened", async () => {
        const wrapper = mount(AgentConversation, {
            props: { threadId: "thread-1" },
            global: { stubs: { ConfirmDialog: true } },
        });

        await flushPromises();

        const agentsStore = useAgentsStore();
        const approveAll = vi.spyOn(agentsStore, "approveAll").mockResolvedValue();

        agentsStore.currentThread.reply_status = "needs_approval";
        agentsStore.approvals = [
            { tool_call_id: "a1", tool_name: "post_message", details: [] },
            { tool_call_id: "a2", tool_name: "create_task", details: [] },
            { tool_call_id: "a3", tool_name: "create_channel", details: [] },
        ];
        await flushPromises();

        await wrapper.find('button[aria-label="Next request"]').trigger("click");

        const approveAllButton = wrapper
            .findAll("section button")
            .find((button) => button.text() === "Approve all (3)");

        await approveAllButton.trigger("click");

        const dialog = wrapper
            .findAllComponents({ name: "ConfirmDialog" })
            .find((item) => item.props("title") === "Approve all 3 requests?");

        expect(dialog.props("open")).toBe(true);
        expect(dialog.props("message")).toContain("You haven't opened 1 of the 3 requests yet");
        expect(approveAll).not.toHaveBeenCalled();

        dialog.vm.$emit("confirm");
        await flushPromises();

        expect(approveAll).toHaveBeenCalledWith(["a1", "a2", "a3"]);
    });

    it("says when the agent is gone and keeps the conversation read-only", async () => {
        useUserStore().user = { id: "user-a", name: "Anna", lastname: "Kalnina" };

        const wrapper = mount(AgentConversation, {
            props: { threadId: "thread-1" },
        });

        await flushPromises();

        const agentsStore = useAgentsStore();

        agentsStore.currentThread.reply_status = "needs_approval";
        agentsStore.messages.push({
            id: "m5",
            role: "agent",
            text: "",
            tool_calls: [{ id: "c2", tool_name: "post_message" }],
            created_at: 103,
        });
        agentsStore.approvals = [{ tool_call_id: "c2", tool_name: "post_message", details: [] }];
        agentsStore.agents = [];
        await flushPromises();

        const text = wrapper.text();

        expect(text).toContain("This agent was deleted or is no longer available");
        expect(text).not.toContain("Approve");
        expect(text).toContain("Post and reply to messages: not finished");
        expect(wrapper.find("textarea").attributes("disabled")).toBeDefined();
    });

    it("keeps the conversation read-only when the agent's model was removed", async () => {
        useUserStore().user = { id: "user-a", name: "Anna", lastname: "Kalnina" };

        const wrapper = mount(AgentConversation, {
            props: { threadId: "thread-1" },
        });

        await flushPromises();

        const agentsStore = useAgentsStore();

        agentsStore.currentThread.reply_status = "ready";
        agentsStore.agents = [{ id: "agent-1", name: "Report writer", available: false }];
        await flushPromises();

        expect(wrapper.text()).toContain("This agent was deleted or is no longer available");
        expect(wrapper.find("textarea").attributes("disabled")).toBeDefined();
    });

    it("shows an archived conversation read-only until it is unarchived", async () => {
        useUserStore().user = { id: "user-a", name: "Anna", lastname: "Kalnina" };

        const wrapper = mount(AgentConversation, {
            props: { threadId: "thread-1" },
        });

        await flushPromises();

        const agentsStore = useAgentsStore();

        agentsStore.currentThread.reply_status = "ready";
        agentsStore.currentThread.archived_at = 400;
        await flushPromises();

        expect(wrapper.text()).toContain(
            "This conversation is archived. Unarchive it to continue.",
        );
        expect(wrapper.find("textarea").exists()).toBe(false);

        const unarchive = wrapper.findAll("button").find((button) => {
            return button.text() === "Unarchive";
        });

        await unarchive.trigger("click");
        await flushPromises();

        expect(agentsStore.currentThread.archived_at).toBe(0);
        expect(wrapper.find("textarea").exists()).toBe(true);
    });

    it("shows an archived thread's waiting action as not finished, not running", async () => {
        useUserStore().user = { id: "user-a", name: "Anna", lastname: "Kalnina" };

        const wrapper = mount(AgentConversation, {
            props: { threadId: "thread-1" },
        });

        await flushPromises();

        const agentsStore = useAgentsStore();

        agentsStore.currentThread.reply_status = "needs_approval";
        agentsStore.currentThread.archived_at = 400;
        agentsStore.messages = [
            {
                id: "m1",
                role: "agent",
                text: "",
                tool_calls: [{ id: "c9", tool_name: "post_message" }],
                created_at: 101,
            },
        ];
        agentsStore.approvals = [{ tool_call_id: "c9", tool_name: "post_message", details: [] }];
        await flushPromises();

        expect(wrapper.text()).toContain("Post and reply to messages: not finished");
        expect(wrapper.find('[role="status"] .animate-spin').exists()).toBe(false);
    });
});
