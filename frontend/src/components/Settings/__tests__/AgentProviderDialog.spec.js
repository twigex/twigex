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
import FormDialog from "@/components/FormDialog.vue";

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
                    props: { open: Boolean, confirmDisabled: Boolean, scrollable: Boolean },
                    emits: ["confirm"],
                    template:
                        "<div v-if='open'><slot /><button class='confirm' :disabled='confirmDisabled' @click=\"$emit('confirm')\">Confirm</button></div>",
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

    it("scrolls the form inside the dialog so a long model list keeps the buttons on screen", async () => {
        const wrapper = await openDialog(null);

        expect(wrapper.findComponent(FormDialog).props("scrollable")).toBe(true);
    });

    it("loads the provider's models and adds the ones ticked", async () => {
        settingsService.listAgentProviderModels.mockResolvedValue({
            data: {
                models: [{ name: "llama3.3" }, { name: "qwen3:8b" }, { name: "mistral-small" }],
            },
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
            data: { models: [{ name: "llama3.3" }, { name: "qwen3:8b" }] },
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

    it("keeps a context size for each model", async () => {
        const provider = {
            ...savedProvider,
            models: ["llama3.3", "qwen3:8b"],
            model_context_tokens: { "llama3.3": 8192 },
        };
        const wrapper = await openDialog(provider);

        const llama = wrapper.find("#provider-context-tokens-0");
        const qwen = wrapper.find("#provider-context-tokens-1");

        expect(wrapper.find("label[for='provider-context-tokens-0']").text()).toBe("llama3.3");
        expect(llama.element.value).toBe("8192");
        expect(qwen.element.value).toBe("");

        await qwen.setValue("16384");
        await wrapper.find("button.confirm").trigger("click");

        expect(wrapper.emitted("save")[0][0].model_context_tokens).toEqual({
            "llama3.3": 8192,
            "qwen3:8b": 16384,
        });

        await llama.setValue("");
        await wrapper.find("button.confirm").trigger("click");

        expect(wrapper.emitted("save")[1][0].model_context_tokens).toEqual({ "qwen3:8b": 16384 });
    });

    it("drops the size of a model taken off the list", async () => {
        const provider = {
            ...savedProvider,
            models: ["llama3.3", "qwen3:8b"],
            model_context_tokens: { "llama3.3": 8192, "qwen3:8b": 16384 },
        };
        const wrapper = await openDialog(provider);

        await wrapper.find("#provider-models").setValue("qwen3:8b");
        await wrapper.find("button.confirm").trigger("click");

        expect(wrapper.emitted("save")[0][0].model_context_tokens).toEqual({ "qwen3:8b": 16384 });
    });

    it("does not save a context size the server would refuse", async () => {
        const wrapper = await openDialog(savedProvider);

        await wrapper.find("#provider-context-tokens-0").setValue("100");

        expect(wrapper.find("button.confirm").attributes("disabled")).toBeDefined();
    });

    it("explains where a local server's context size comes from", async () => {
        const wrapper = await openDialog(savedProvider);

        expect(wrapper.text()).toContain("or 32,000 if it reports none");
        expect(wrapper.text()).toContain("OLLAMA_CONTEXT_LENGTH");
    });

    it("shows the size each loaded model reports", async () => {
        settingsService.listAgentProviderModels.mockResolvedValue({
            data: {
                models: [{ name: "llama3.3", context_tokens: 131072 }, { name: "qwen3:8b" }],
            },
        });

        const provider = { ...savedProvider, models: ["llama3.3", "qwen3:8b"] };
        const wrapper = await openDialog(provider);

        expect(wrapper.find("#provider-context-tokens-0").attributes("placeholder")).toBe("");

        await loadButton(wrapper).trigger("click");
        await flushPromises();

        const listed = wrapper.findAll("li label");

        expect(listed[0].text()).toContain("llama3.3");
        expect(listed[0].text()).toContain("131,072 tokens");
        expect(listed[1].text()).not.toContain("tokens");

        expect(wrapper.find("#provider-context-tokens-0").attributes("placeholder")).toBe(
            "131,072 (reported)",
        );
        expect(wrapper.find("#provider-context-tokens-1").attributes("placeholder")).toBe(
            "not reported, using 32,000",
        );
    });
});
