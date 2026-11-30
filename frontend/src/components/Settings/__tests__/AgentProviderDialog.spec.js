// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";

vi.mock("@/services/settingsService", () => ({
    default: {
        listAgentProviderModels: vi.fn(),
    },
}));

import settingsService from "@/services/settingsService";
import AgentProviderDialog from "@/components/Settings/AgentProviderDialog.vue";

const savedProvider = {
    id: "provider-1",
    name: "Local Ollama",
    kind: "openai_compatible",
    base_url: "http://localhost:11434/v1",
    api_key: "********",
    models: ["llama3.3"],
};

async function openDialog(provider) {
    const wrapper = mount(AgentProviderDialog, {
        props: { open: false, provider },
        global: {
            stubs: {
                FormDialog: {
                    props: ["open"],
                    template: "<div v-if='open'><slot /></div>",
                },
            },
        },
    });

    await wrapper.setProps({ open: true });

    return wrapper;
}

function loadButton(wrapper) {
    return wrapper.findAll("button").find((button) => button.text() === "Load models");
}

describe("AgentProviderDialog", () => {
    beforeEach(() => {
        vi.clearAllMocks();
    });

    it("loads the provider's models and adds the ones ticked", async () => {
        settingsService.listAgentProviderModels.mockResolvedValue({
            data: { models: ["llama3.3", "qwen3:8b", "mistral-small"] },
        });

        const wrapper = await openDialog(savedProvider);

        await loadButton(wrapper).trigger("click");
        await flushPromises();

        expect(settingsService.listAgentProviderModels).toHaveBeenCalledWith({
            id: "provider-1",
            kind: "openai_compatible",
            base_url: "http://localhost:11434/v1",
            api_key: "********",
        });

        const checkboxes = wrapper.findAll("li input[type=checkbox]");

        expect(checkboxes).toHaveLength(3);
        expect(checkboxes[0].element.checked).toBe(true);

        await wrapper.find("input[type=search]").setValue("qwen");

        const shown = wrapper.findAll("li input[type=checkbox]");

        expect(shown).toHaveLength(1);

        await shown[0].trigger("change");

        expect(wrapper.find("textarea").element.value).toBe("llama3.3\nqwen3:8b");
    });

    it("unticking a model takes it off the list", async () => {
        settingsService.listAgentProviderModels.mockResolvedValue({
            data: { models: ["llama3.3", "qwen3:8b"] },
        });

        const wrapper = await openDialog(savedProvider);

        await loadButton(wrapper).trigger("click");
        await flushPromises();
        await wrapper.findAll("li input[type=checkbox]")[0].trigger("change");

        expect(wrapper.find("textarea").element.value).toBe("");
    });

    it("says why the models could not be loaded", async () => {
        settingsService.listAgentProviderModels.mockRejectedValue({
            response: { data: { error: "Could not load the models." } },
        });

        const wrapper = await openDialog(savedProvider);

        await loadButton(wrapper).trigger("click");
        await flushPromises();

        expect(wrapper.find('[role="alert"]').text()).toContain("Could not load the models.");
        expect(wrapper.find("textarea").element.value).toBe("llama3.3");
    });

    it("waits for an address before loading from an OpenAI-compatible server", async () => {
        const wrapper = await openDialog(null);

        const select = wrapper.findComponent({ name: "BaseSelect" });

        select.vm.$emit("update:modelValue", "openai_compatible");
        await flushPromises();

        expect(loadButton(wrapper).attributes("disabled")).toBeDefined();

        await wrapper.find("#provider-base-url").setValue("http://localhost:11434/v1");

        expect(loadButton(wrapper).attributes("disabled")).toBeUndefined();
    });
});
