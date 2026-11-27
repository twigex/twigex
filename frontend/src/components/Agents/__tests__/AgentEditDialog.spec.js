// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it, vi } from "vitest";
import { DOMWrapper, flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";

vi.mock("@/services/agentService", () => ({
    default: {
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
        createAgent: vi.fn(async (input) => ({ data: { id: "agent-1", ...input } })),
        updateAgent: vi.fn(async (agentId, input) => ({ data: { id: agentId, ...input } })),
    },
}));

import agentService from "@/services/agentService";
import { useUserStore } from "@/store/user";
import AgentEditDialog from "@/components/Agents/AgentEditDialog.vue";

globalThis.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

async function openDialog(agent = null) {
    const wrapper = mount(AgentEditDialog, {
        props: { open: false, agent },
        attachTo: document.body,
    });

    await wrapper.setProps({ open: true });
    await flushPromises();

    return new DOMWrapper(document.body);
}

function checkboxFor(wrapper, label) {
    const labels = wrapper.findAll("label");
    const match = labels.find((item) => item.text() === label);

    return wrapper.find(`#${match.attributes("for")}`);
}

describe("AgentEditDialog", () => {
    beforeEach(() => {
        document.body.innerHTML = "";
        setActivePinia(createPinia());
        vi.clearAllMocks();
    });

    it("saves only the tools switched away from their default", async () => {
        const wrapper = await openDialog();

        await wrapper.find("#agent-name").setValue("Helper");
        await checkboxFor(wrapper, "Search messages").setValue(false);
        await checkboxFor(wrapper, "Post and reply to messages").setValue(true);

        const buttons = wrapper.findAll("button");
        const createButton = buttons.find((button) => button.text() === "Create");

        await createButton.trigger("click");
        await flushPromises();

        const sent = agentService.createAgent.mock.calls[0][0];

        expect(sent.tool_overrides).toEqual({ search_messages: false, post_message: true });
    });

    it("saves no overrides when nothing changed", async () => {
        const wrapper = await openDialog();

        await wrapper.find("#agent-name").setValue("Helper");

        const buttons = wrapper.findAll("button");
        const createButton = buttons.find((button) => button.text() === "Create");

        await createButton.trigger("click");
        await flushPromises();

        const sent = agentService.createAgent.mock.calls[0][0];

        expect(sent.tool_overrides).toEqual({});
    });

    it("fills in the agent being edited and saves its changes", async () => {
        const agent = {
            id: "agent-7",
            name: "Planner",
            instructions: "Plan the week.",
            provider_id: "env",
            model: "model-a",
            tool_overrides: { post_message: true },
            is_system: false,
        };

        const wrapper = await openDialog(agent);

        expect(wrapper.text()).toContain("Edit agent");
        expect(wrapper.find("#agent-name").element.value).toBe("Planner");
        expect(wrapper.find("#agent-instructions").element.value).toBe("Plan the week.");
        expect(checkboxFor(wrapper, "Post and reply to messages").element.checked).toBe(true);
        expect(checkboxFor(wrapper, "Search messages").element.checked).toBe(true);

        await checkboxFor(wrapper, "Search messages").setValue(false);

        const buttons = wrapper.findAll("button");
        const saveButton = buttons.find((button) => button.text() === "Save");

        await saveButton.trigger("click");
        await flushPromises();

        const [agentId, sent] = agentService.updateAgent.mock.calls[0];

        expect(agentId).toBe("agent-7");
        expect(sent.name).toBe("Planner");
        expect(sent.model).toBe("model-a");
        expect(sent.tool_overrides).toEqual({ search_messages: false, post_message: true });
        expect(agentService.createAgent).not.toHaveBeenCalled();
    });

    it("keeps the agent's limits and hides them from a user who is not an admin", async () => {
        const agent = {
            id: "agent-7",
            name: "Planner",
            provider_id: "env",
            model: "model-a",
            tool_overrides: {},
            is_system: false,
            limits: { max_steps: 5, max_tokens: 0, timeout_seconds: 0 },
        };

        const wrapper = await openDialog(agent);

        expect(wrapper.find("#agent-limit-max_steps").exists()).toBe(false);

        const buttons = wrapper.findAll("button");
        const saveButton = buttons.find((button) => button.text() === "Save");

        await saveButton.trigger("click");
        await flushPromises();

        const sent = agentService.updateAgent.mock.calls[0][1];

        expect(sent.limits).toEqual({ max_steps: 5, max_tokens: 0, timeout_seconds: 0 });
    });

    it("lets an admin set the agent's own limits", async () => {
        useUserStore().user = { id: "admin", role: "system_admin" };

        const wrapper = await openDialog();

        await wrapper.find("#agent-name").setValue("Helper");
        await wrapper.find("#agent-limit-max_steps").setValue("5");
        await wrapper.find("#agent-limit-timeout_seconds").setValue("60");

        const buttons = wrapper.findAll("button");
        const createButton = buttons.find((button) => button.text() === "Create");

        await createButton.trigger("click");
        await flushPromises();

        const sent = agentService.createAgent.mock.calls[0][0];

        expect(sent.limits).toEqual({ max_steps: 5, max_tokens: 0, timeout_seconds: 60 });
    });

    it("asks for another model when the agent's model is no longer offered", async () => {
        const agent = {
            id: "agent-7",
            name: "Planner",
            provider_id: "env",
            model: "old-model",
            tool_overrides: {},
            is_system: false,
        };

        const wrapper = await openDialog(agent);

        expect(wrapper.text()).toContain("old-model is no longer offered");

        const buttons = wrapper.findAll("button");
        const saveButton = buttons.find((button) => button.text() === "Save");

        expect(saveButton.attributes("disabled")).toBeDefined();
    });
});
