// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it, vi } from "vitest";
import { shallowMount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";

const replace = vi.fn();

vi.mock("vue-router", () => ({
    useRoute: () => ({ params: { threadId: "thread-a" } }),
    useRouter: () => ({ replace }),
}));

import AgentsView from "@/views/Chat/AgentsView.vue";
import ChannelDialogs from "@/components/Chat/Dialogs/ChannelDialogs.vue";
import AgentConversation from "@/components/Agents/AgentConversation.vue";
import { useSettingsStore } from "@/store/settings";

function mountView() {
    return shallowMount(AgentsView, {
        global: {
            stubs: {
                SidebarLayout: { template: "<div><slot /></div>" },
            },
        },
    });
}

describe("AgentsView", () => {
    beforeEach(() => {
        setActivePinia(createPinia());
        vi.clearAllMocks();
    });

    it("can open the new channel and browse channels dialogs from an agent thread", () => {
        useSettingsStore().setConfig({ AgentAccess: { can_use: true, can_create: true } });

        const wrapper = mountView();

        expect(wrapper.findComponent(ChannelDialogs).exists()).toBe(true);
        expect(wrapper.findComponent(AgentConversation).exists()).toBe(true);
        expect(replace).not.toHaveBeenCalled();
    });

    it("sends people who may not use agents back to chat", () => {
        useSettingsStore().setConfig({ AgentAccess: { can_use: false, can_create: false } });

        const wrapper = mountView();

        expect(wrapper.findComponent(AgentConversation).exists()).toBe(false);
        expect(replace).toHaveBeenCalledWith({ name: "messages" });
    });

    it("waits for the settings before sending anyone away", () => {
        mountView();

        expect(replace).not.toHaveBeenCalled();
    });
});
