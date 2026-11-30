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

import settingsService from "@/services/settingsService";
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
        env_locked: false,
        ...overrides,
    };
}

async function mountView() {
    const wrapper = mount(AgentsSettingsView, {
        global: { stubs: { teleport: true } },
    });

    await flushPromises();

    return wrapper;
}

describe("AgentsSettingsView", () => {
    beforeEach(() => {
        setActivePinia(createPinia());
        vi.clearAllMocks();
        settingsService.getAgentSettings.mockResolvedValue({ data: savedSettings() });
        settingsService.updateAgentSettings.mockResolvedValue({});
    });

    it("lists the saved providers and their models", async () => {
        const wrapper = await mountView();

        expect(wrapper.text()).toContain("OpenRouter");
        expect(wrapper.text()).toContain("deepseek/deepseek-v4.1-flash");
    });

    it("saves the switch and shows agents in this browser at once", async () => {
        const settingsStore = useSettingsStore();

        settingsStore.setConfig({ FeatureFlags: { Agents: false } });

        const wrapper = await mountView();

        await wrapper.find("#agents-enable").setValue(true);
        await wrapper.find("button.bg-indigo-600").trigger("click");
        await flushPromises();

        const sent = settingsService.updateAgentSettings.mock.calls[0][0];

        expect(sent.enabled).toBe(true);
        expect(sent.providers[0].api_key).toBe("********");
        expect(settingsStore.isFeatureEnabled("Agents")).toBe(true);
    });

    it("locks the page when the settings come from the environment", async () => {
        settingsService.getAgentSettings.mockResolvedValue({
            data: savedSettings({ env_locked: true }),
        });

        const wrapper = await mountView();

        expect(wrapper.find("#agents-enable").attributes("disabled")).toBeDefined();
    });
});
