// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";

vi.mock("@/services/settingsService", () => ({
    default: {
        getAgentSettings: vi.fn(),
        updateAgentSettings: vi.fn(),
    },
}));

vi.mock("@/services/configService", () => ({
    default: {
        config: vi.fn(),
    },
}));

import settingsService from "@/services/settingsService";
import configService from "@/services/configService";
import AgentsSettingsView from "@/views/Settings/AgentsSettingsView.vue";
import { useSettingsStore } from "@/store/settings";

function savedSettings(overrides = {}) {
    return {
        enabled: false,
        providers: [
            {
                id: "provider-1",
                name: "OpenRouter",
                kind: "openrouter",
                base_url: "",
                api_key: "********",
                models: ["deepseek/deepseek-v4.1-flash"],
            },
        ],
        max_steps_per_reply: 10,
        max_tokens_per_reply: 100000,
        reply_timeout_seconds: 180,
        use_access: "admins",
        allowed_user_ids: [],
        allowed_users: [],
        create_access: "admins",
        switch_env_locked: false,
        providers_env_locked: false,
        limits_env_locked: false,
        access_env_locked: false,
        ...overrides,
    };
}

async function mountView() {
    const wrapper = mount(AgentsSettingsView, {
        global: {
            stubs: {
                teleport: true,
                UserPicker: {
                    name: "UserPicker",
                    props: ["modelValue"],
                    emits: ["update:modelValue"],
                    template: "<div class='user-picker' />",
                },
            },
        },
    });

    await flushPromises();

    return wrapper;
}

// The checkbox has a generated id, so it is found through its label.
function enableCheckbox(wrapper) {
    const label = wrapper.findAll("label").find((item) => item.text() === "Enable agents");

    return wrapper.find(`[id="${label.attributes("for")}"]`);
}

function saveButton(wrapper) {
    return wrapper.findAll("button").find((button) => button.text() === "Save");
}

describe("AgentsSettingsView", () => {
    beforeEach(() => {
        setActivePinia(createPinia());
        vi.clearAllMocks();
        settingsService.getAgentSettings.mockResolvedValue({ data: savedSettings() });
        settingsService.updateAgentSettings.mockResolvedValue({});
        configService.config.mockResolvedValue({
            data: { AgentAccess: { can_use: true, can_create: true } },
        });
    });

    it("lists the saved providers and their models", async () => {
        const wrapper = await mountView();

        expect(wrapper.text()).toContain("OpenRouter");
        expect(wrapper.text()).toContain("deepseek/deepseek-v4.1-flash");
        expect(wrapper.text()).toContain("Experimental");
    });

    it("saves the switch and shows agents in this browser at once", async () => {
        const settingsStore = useSettingsStore();

        settingsStore.setConfig({ AgentAccess: { can_use: false, can_create: false } });

        const wrapper = await mountView();

        await enableCheckbox(wrapper).setValue(true);
        await saveButton(wrapper).trigger("click");
        await flushPromises();

        const sent = settingsService.updateAgentSettings.mock.calls[0][0];

        expect(sent.enabled).toBe(true);
        expect(sent.providers[0].api_key).toBe("********");
        expect(configService.config).toHaveBeenCalled();
        expect(settingsStore.canUseAgents).toBe(true);
    });

    it("lets only selected users use agents", async () => {
        const wrapper = await mountView();

        expect(wrapper.find(".user-picker").exists()).toBe(false);

        await wrapper.find("#agents-use-selected").setValue(true);

        const picker = wrapper.findComponent({ name: "UserPicker" });

        picker.vm.$emit("update:modelValue", [{ id: "user-b", name: "Anna", lastname: "Kalnina" }]);
        await wrapper.find("#agents-create-everyone").setValue(true);
        await saveButton(wrapper).trigger("click");
        await flushPromises();

        const sent = settingsService.updateAgentSettings.mock.calls[0][0];

        expect(sent.use_access).toBe("selected");
        expect(sent.allowed_user_ids).toEqual(["user-b"]);
        expect(sent.create_access).toBe("everyone");
    });

    it("locks the page when the settings come from the environment", async () => {
        settingsService.getAgentSettings.mockResolvedValue({
            data: savedSettings({
                switch_env_locked: true,
                providers_env_locked: true,
                limits_env_locked: true,
                access_env_locked: true,
            }),
        });

        const wrapper = await mountView();

        expect(enableCheckbox(wrapper).attributes("disabled")).toBeDefined();
        expect(saveButton(wrapper).attributes("disabled")).toBeDefined();
    });

    it("still lets the admin add providers when only the switch comes from the environment", async () => {
        settingsService.getAgentSettings.mockResolvedValue({
            data: savedSettings({ switch_env_locked: true }),
        });

        const wrapper = await mountView();

        const addProvider = wrapper.findAll("button").find((button) => {
            return button.text().includes("Add provider");
        });

        expect(enableCheckbox(wrapper).attributes("disabled")).toBeDefined();
        expect(addProvider.attributes("disabled")).toBeUndefined();
        expect(wrapper.find("#agents-max_steps_per_reply").attributes("disabled")).toBeUndefined();
    });

    it("still lets the admin choose access when only the provider comes from the environment", async () => {
        settingsService.getAgentSettings.mockResolvedValue({
            data: savedSettings({ switch_env_locked: true, providers_env_locked: true }),
        });

        const wrapper = await mountView();

        expect(enableCheckbox(wrapper).attributes("disabled")).toBeDefined();
        expect(wrapper.find("#agents-use-selected").attributes("disabled")).toBeUndefined();

        await wrapper.find("#agents-use-everyone").setValue(true);
        await saveButton(wrapper).trigger("click");
        await flushPromises();

        const sent = settingsService.updateAgentSettings.mock.calls[0][0];

        expect(sent.use_access).toBe("everyone");
    });

    it("locks access when it comes from the environment", async () => {
        settingsService.getAgentSettings.mockResolvedValue({
            data: savedSettings({ access_env_locked: true }),
        });

        const wrapper = await mountView();

        expect(wrapper.find("#agents-use-selected").attributes("disabled")).toBeDefined();
        expect(enableCheckbox(wrapper).attributes("disabled")).toBeUndefined();
    });
});
