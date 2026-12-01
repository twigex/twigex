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
    },
}));

import agentService from "@/services/agentService";
import AgentEditDialog from "@/components/Agents/AgentEditDialog.vue";

globalThis.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

async function openDialog() {
    const wrapper = mount(AgentEditDialog, {
        props: { open: false },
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
});
