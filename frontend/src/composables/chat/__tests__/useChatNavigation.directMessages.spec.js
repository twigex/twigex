// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";

const push = vi.fn();
const updatePreferences = vi.fn(() => Promise.resolve());

vi.mock("vue-router", () => ({
    useRouter: () => ({ push }),
    useRoute: () => ({ query: {}, params: {} }),
}));

vi.mock("@/composables/chat/useChatOperations", () => ({
    default: () => ({ getDirectChannelName: () => "" }),
}));

vi.mock("@/services/userService", () => ({
    default: { updatePreferences: (...args) => updatePreferences(...args) },
}));

import { useChatNavigation } from "@/composables/chat/useChatNavigation";
import { useChannelsStore } from "@/store/channels";
import { useUserStore } from "@/store/user";

function directMessage(id) {
    return { id, type: "D", last_post: 0, channel_members: [] };
}

function hidden(channelId) {
    return { user_id: "me", category: "direct_channel_show", name: channelId, value: "false" };
}

describe("useChatNavigation direct messages", () => {
    beforeEach(() => {
        setActivePinia(createPinia());
        push.mockClear();
        updatePreferences.mockClear();
        useUserStore().user = { id: "me" };
    });

    it("lists every DM except the ones closed for me", () => {
        useUserStore().setPreferences({ DirectChannelShow: [hidden("closed")] });
        useChannelsStore().setChannels([directMessage("closed"), directMessage("open")]);

        const { directMessages } = useChatNavigation();

        expect(directMessages.value.map((channel) => channel.id)).toEqual(["open"]);
    });

    it("never hides a channel that is not a DM", () => {
        const { isChannelListed } = useChatNavigation();

        expect(isChannelListed({ id: "team", type: "O" })).toBe(true);
    });

    it("closes a DM, saves that, and moves away when it was open", () => {
        const channelsStore = useChannelsStore();

        channelsStore.setChannels([directMessage("chat-with-ben"), { id: "team", type: "O" }]);
        channelsStore.setCurrentChannel(channelsStore.channels[0]);

        const { closeDirectMessage, directMessages } = useChatNavigation();

        closeDirectMessage(channelsStore.channels[0]);

        expect(directMessages.value).toEqual([]);
        expect(updatePreferences).toHaveBeenCalledWith({
            preferences: [
                {
                    user_id: "me",
                    category: "direct_channel_show",
                    name: "chat-with-ben",
                    value: "false",
                },
            ],
        });
        expect(channelsStore.currentChannel.id).toBe("team");
    });

    it("shows a closed DM again when it is opened", () => {
        useUserStore().setPreferences({ DirectChannelShow: [hidden("closed")] });
        useChannelsStore().setChannels([directMessage("closed")]);

        const { showDirectMessage, directMessages } = useChatNavigation();

        showDirectMessage(useChannelsStore().channels[0]);

        expect(directMessages.value.map((channel) => channel.id)).toEqual(["closed"]);
        expect(updatePreferences).toHaveBeenCalledTimes(1);
    });
});
