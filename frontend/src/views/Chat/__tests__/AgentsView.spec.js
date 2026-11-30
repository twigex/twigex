// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it, vi } from "vitest";
import { shallowMount } from "@vue/test-utils";

vi.mock("vue-router", () => ({
    useRoute: () => ({ params: { threadId: "thread-a" } }),
}));

import AgentsView from "@/views/Chat/AgentsView.vue";
import ChannelDialogs from "@/components/Chat/Dialogs/ChannelDialogs.vue";

describe("AgentsView", () => {
    it("can open the new channel and browse channels dialogs from an agent thread", () => {
        const wrapper = shallowMount(AgentsView, {
            global: {
                stubs: {
                    SidebarLayout: { template: "<div><slot /></div>" },
                },
            },
        });

        expect(wrapper.findComponent(ChannelDialogs).exists()).toBe(true);
    });
});
