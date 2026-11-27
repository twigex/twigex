// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { ref } from "vue";

vi.mock("@/composables/chat/useChatNavigation", () => ({
    useChatNavigation: () => ({ archivedChannels: ref([]) }),
}));

vi.mock("@/composables/useUser", () => ({
    useUsers: () => {},
}));

vi.mock("@/composables/chat/useChannelManagement", () => ({
    useChannelManagement: () => ({
        channelRenameDialog: ref(false),
        channelToRename: ref(null),
        leaveConfirmDialog: ref(false),
        archiveConfirmDialog: ref(false),
        channelToArchive: ref(null),
        channelToLeave: ref(null),
    }),
}));

vi.mock("@/store/meetings", () => ({
    useMeetingsStore: () => ({ myMeetings: [], loadMyMeetings: () => {} }),
}));

import ChatNavigation from "@/components/Chat/Navigation/ChatNavigation.vue";
import { useSettingsStore } from "@/store/settings";

const stubs = {
    ChatNavigationMeetings: true,
    ChatNavigationChannels: true,
    ChatNavigationDirectMessages: true,
    ChatNavigationArchived: true,
    ChatNavigationAgents: { template: "<div>Agents section</div>" },
    RenameChannelDialog: true,
    ArchiveChannelDialog: true,
    LeaveChannelDialog: true,
};

function showSidebarWith(agentAccess) {
    useSettingsStore().setConfig({ AgentAccess: agentAccess });

    return mount(ChatNavigation, { global: { stubs } });
}

describe("ChatNavigation", () => {
    beforeEach(() => {
        setActivePinia(createPinia());
    });

    it("shows the agents section, apart from team chat, when agents are on", () => {
        const wrapper = showSidebarWith({ can_use: true, can_create: true });

        expect(wrapper.text()).toContain("Agents section");
        expect(wrapper.text()).toContain("Team chat");
    });

    it("shows no agents section, and no team chat heading, when agents are off", () => {
        const wrapper = showSidebarWith({ can_use: false, can_create: false });

        expect(wrapper.text()).not.toContain("Agents section");
        expect(wrapper.text()).not.toContain("Team chat");
    });
});
