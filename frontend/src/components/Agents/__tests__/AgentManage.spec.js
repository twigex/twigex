// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it, vi } from "vitest";
import { DOMWrapper, flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";

const push = vi.fn();

vi.mock("vue-router", () => ({
    useRouter: () => ({ push }),
}));

vi.mock("@/services/agentService", () => ({
    default: {
        getAgents: async () => ({
            data: [
                {
                    id: "own",
                    name: "Planner",
                    provider_id: "env",
                    provider_name: "OpenRouter",
                    model: "model-a",
                    tool_overrides: { post_message: true },
                    is_system: false,
                    created_by: "user-a",
                },
                {
                    id: "shared",
                    name: "Company helper",
                    provider_id: "env",
                    provider_name: "OpenRouter",
                    model: "model-a",
                    tool_overrides: { search_messages: false },
                    is_system: true,
                    created_by: "admin",
                },
            ],
        }),
        getProviderChoices: async () => ({
            data: [{ id: "env", name: "OpenRouter", models: ["model-a"] }],
        }),
        getToolChoices: async () => ({
            data: [
                { name: "list_my_channels", on_by_default: true },
                { name: "search_messages", on_by_default: true },
                { name: "post_message", on_by_default: false, changes_data: true },
            ],
        }),
        deleteAgent: vi.fn(async () => ({})),
    },
}));

import agentService from "@/services/agentService";
import AgentManage from "@/components/Agents/AgentManage.vue";
import { useUserStore } from "@/store/user";
import { useSettingsStore } from "@/store/settings";
import { useAgentsStore } from "@/store/agents";

globalThis.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

async function showAgentsTo(user, agentAccess = { can_use: true, can_create: true }) {
    useUserStore().user = user;
    useSettingsStore().setConfig({ AgentAccess: agentAccess });

    const wrapper = mount(AgentManage, { attachTo: document.body });

    await flushPromises();

    return wrapper;
}

function rowFor(wrapper, name) {
    return wrapper.findAll("li").find((row) => row.text().includes(name));
}

describe("AgentManage", () => {
    beforeEach(() => {
        document.body.innerHTML = "";
        setActivePinia(createPinia());
        vi.clearAllMocks();
    });

    it("lists each agent with its model and how many tools are on", async () => {
        const wrapper = await showAgentsTo({ id: "user-a", role: "system_user" });

        const own = rowFor(wrapper, "Planner");
        const shared = rowFor(wrapper, "Company helper");

        expect(own.text()).toContain("OpenRouter · model-a");
        expect(own.text()).toContain("3 tools on");
        expect(shared.text()).toContain("System");
        expect(shared.text()).toContain("1 tool on");
    });

    it("lets people change only their own agents", async () => {
        const wrapper = await showAgentsTo({ id: "user-a", role: "system_user" });

        expect(rowFor(wrapper, "Planner").text()).toContain("Edit");
        expect(rowFor(wrapper, "Company helper").text()).not.toContain("Edit");
    });

    it("hides creating and changing agents from people who may only use them", async () => {
        const wrapper = await showAgentsTo(
            { id: "user-a", role: "system_user" },
            { can_use: true, can_create: false },
        );

        expect(wrapper.text()).not.toContain("New agent");
        expect(rowFor(wrapper, "Planner").text()).not.toContain("Edit");
        expect(
            rowFor(wrapper, "Planner").find('button[aria-label="Delete Planner"]').exists(),
        ).toBe(false);
    });

    it("lets an admin change system agents", async () => {
        const wrapper = await showAgentsTo({ id: "admin", role: "system_admin" });

        expect(rowFor(wrapper, "Company helper").text()).toContain("Edit");
    });

    it("starts a chat with the chosen agent", async () => {
        const wrapper = await showAgentsTo({ id: "user-a", role: "system_user" });

        const chatButton = rowFor(wrapper, "Company helper")
            .findAll("button")
            .find((button) => button.text() === "Chat");

        await chatButton.trigger("click");

        expect(push).toHaveBeenCalledWith({ name: "chat-agents", query: { agent: "shared" } });
    });

    it("deletes an agent after asking", async () => {
        const wrapper = await showAgentsTo({ id: "user-a", role: "system_user" });

        await rowFor(wrapper, "Planner")
            .find('button[aria-label="Delete Planner"]')
            .trigger("click");
        await flushPromises();

        const page = new DOMWrapper(document.body);

        expect(page.text()).toContain("Delete Planner?");

        const confirmButton = page.findAll("button").find((button) => button.text() === "Delete");

        await confirmButton.trigger("click");
        await flushPromises();

        expect(agentService.deleteAgent).toHaveBeenCalledWith("own");
        expect(rowFor(wrapper, "Planner")).toBeUndefined();
    });

    it("offers no chat with an agent whose model was removed", async () => {
        const wrapper = await showAgentsTo({ id: "user-a", role: "system_user" });

        useAgentsStore().agents[0].available = false;
        await flushPromises();

        const buttons = rowFor(wrapper, "Planner").findAll("button");

        expect(buttons.some((button) => button.text() === "Chat")).toBe(false);
        expect(rowFor(wrapper, "Planner").text()).toContain("Model unavailable");
    });
});
