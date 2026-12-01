// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";

let agents = [];

const routerPush = vi.fn();

vi.mock("vue-router", () => ({
    useRoute: () => ({ query: {} }),
    useRouter: () => ({ push: routerPush }),
}));

const createThread = vi.fn();

vi.mock("@/services/agentService", () => ({
    default: {
        getAgents: async () => ({ data: agents }),
        createThread: (...args) => createThread(...args),
        getThreadMessages: async () => ({
            data: { thread: { id: "thread-new" }, messages: [], approvals: [] },
        }),
    },
}));

import AgentNewThread from "@/components/Agents/AgentNewThread.vue";
import { useSettingsStore } from "@/store/settings";

async function showTo(agentAccess) {
    useSettingsStore().setConfig({ AgentAccess: agentAccess });

    const wrapper = mount(AgentNewThread, {
        global: { stubs: { AgentEditDialog: true } },
    });

    await flushPromises();

    return wrapper;
}

describe("AgentNewThread", () => {
    beforeEach(() => {
        setActivePinia(createPinia());
        agents = [];
        routerPush.mockClear();
        createThread.mockReset();
    });

    it("offers to create the first agent to people who may create one", async () => {
        const wrapper = await showTo({ can_use: true, can_create: true });

        expect(wrapper.text()).toContain("Create one to start.");
        expect(wrapper.text()).toContain("New agent");
    });

    it("tells people who may not create agents to ask an admin", async () => {
        const wrapper = await showTo({ can_use: true, can_create: false });

        expect(wrapper.text()).toContain("Ask an admin to set one up.");
        expect(wrapper.text()).not.toContain("New agent");
    });

    it("hides the new agent button next to the list from people who may not create", async () => {
        agents = [{ id: "shared", name: "Company helper", is_system: true }];

        const wrapper = await showTo({ can_use: true, can_create: false });

        expect(wrapper.find('button[aria-label="New agent"]').exists()).toBe(false);
    });

    it("does not offer an agent whose model was removed", async () => {
        agents = [
            { id: "broken", name: "Old helper", available: false },
            { id: "working", name: "Planner", available: true },
        ];

        const wrapper = await showTo({ can_use: true, can_create: true });
        const select = wrapper.findComponent({ name: "BaseSelect" });
        const labels = select.props("options").map((option) => option.label);

        expect(labels).toEqual(["Planner"]);
        expect(select.props("modelValue")).toBe("working");
    });

    it("opens the new conversation after the first message and clears the input", async () => {
        agents = [{ id: "helper", name: "Helper", available: true }];
        createThread.mockResolvedValue({ data: { id: "thread-new", title: "Hello" } });

        const wrapper = await showTo({ can_use: true, can_create: true });
        const input = wrapper.find("textarea");

        await input.setValue("Hello");
        await input.trigger("keydown", { key: "Enter" });
        await flushPromises();

        expect(createThread).toHaveBeenCalledTimes(1);
        expect(createThread).toHaveBeenCalledWith("helper", "Hello");
        expect(routerPush).toHaveBeenCalledWith({
            name: "chat-agents",
            params: { threadId: "thread-new" },
        });
        expect(input.element.value).toBe("");
    });
});
