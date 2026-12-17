// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { computed } from "vue";
import { useRouter, useRoute } from "vue-router";
import { useUserStore } from "@/store/user";
import { useChannelsStore } from "@/store/channels";
import useChatOperations from "@/composables/chat/useChatOperations";
import chatService from "@/services/chatService";
import userService from "@/services/userService";

export function useChatNavigation() {
    const router = useRouter();
    const route = useRoute();
    const userStore = useUserStore();
    const channelsStore = useChannelsStore();
    const { getDirectChannelName } = useChatOperations();

    const highlightId = computed(() => route.query.meeting || "");

    const channelsUnreadCount = computed(() =>
        channelsStore.channels
            .filter((c) => c.type !== "D" && !c.deleted)
            .reduce(
                (sum, c) => sum + channelsStore.getChannelUnreadPosts(c.id, userStore.user.id),
                0,
            ),
    );

    const dmsUnreadCount = computed(() =>
        channelsStore.channels
            .filter((c) => c.type === "D" && isChannelListed(c))
            .reduce(
                (sum, c) => sum + channelsStore.getChannelUnreadPosts(c.id, userStore.user.id),
                0,
            ),
    );

    // Channels alphabetically; DMs by most recent activity.
    const regularChannels = computed(() =>
        channelsStore.channels
            .filter((c) => c.type !== "D" && !c.deleted)
            .sort((a, b) => (a.displayname || "").localeCompare(b.displayname || "")),
    );

    const archivedChannels = computed(() =>
        channelsStore.channels
            .filter((c) => c.type !== "D" && c.deleted)
            .sort((a, b) => (a.displayname || "").localeCompare(b.displayname || "")),
    );

    function isChannelListed(channel) {
        if (channel.type !== "D") {
            return true;
        }

        return !userStore.isDirectChannelHidden(channel.id);
    }

    function setDirectMessageShown(channel, shown) {
        userStore.setDirectChannelShown(channel.id, shown);

        const preference = {
            user_id: userStore.user.id,
            category: "direct_channel_show",
            name: channel.id,
            value: String(shown),
        };

        return userService.updatePreferences({ preferences: [preference] });
    }

    function showDirectMessage(channel) {
        if (channel?.type !== "D" || isChannelListed(channel)) {
            return;
        }

        setDirectMessageShown(channel, true);
    }

    function closeDirectMessage(channel) {
        setDirectMessageShown(channel, false);

        if (channelsStore.currentChannel?.id !== channel.id) {
            return;
        }

        const nextChannel = channelsStore.channels.find(
            (candidate) => candidate.id !== channel.id && isChannelListed(candidate),
        );

        if (nextChannel) {
            openChannel(nextChannel);
        }
    }

    const directMessages = computed(() =>
        channelsStore.channels
            .filter((c) => c.type === "D" && isChannelListed(c))
            .sort((a, b) => (b.last_post || 0) - (a.last_post || 0)),
    );

    const unreadByChannel = computed(() => {
        const map = {};

        for (const c of channelsStore.channels) {
            map[c.id] = channelsStore.getChannelUnreadPosts(c.id, userStore.user.id);
        }

        return map;
    });

    const mentionsByChannel = computed(() => {
        const map = {};

        for (const c of channelsStore.channels) {
            map[c.id] = channelsStore.getChannelMentions(c.id, userStore.user.id);
        }

        return map;
    });

    // Highlighted when it's the deep-link target or the meeting open in the call overlay.
    function rowActive(meeting) {
        return meeting.id === highlightId.value || meeting.id === channelsStore.currentMeeting?.id;
    }

    function openMeetingPage(meeting) {
        router.push({ name: "meeting", params: { id: meeting.id } });
    }

    function openChannel(channel) {
        channelsStore.setCurrentChannel(channel);

        router.push({ name: "chat", params: { chatId: channel.id } });
    }

    function findDirectMessageWith(userId) {
        return channelsStore.channels.find(
            (channel) =>
                channel.type === "D" &&
                channel.channel_members?.some((member) => member.user_id === userId),
        );
    }

    async function openDirectMessageWith(userId, name) {
        const existing = findDirectMessageWith(userId);

        if (existing) {
            openChannel(existing);

            return;
        }

        try {
            const response = await chatService.createChannel({
                type: "direct",
                name,
                description: "",
                user: userId,
            });

            channelsStore.setChannels([response.data]);
            openChannel(response.data);
        } catch (error) {
            // Someone else may have started this DM without this client having loaded it yet.
            if (error.response?.status !== 409) {
                return;
            }

            const response = await chatService.getChannels();

            channelsStore.setChannels(response.data);

            const channel = findDirectMessageWith(userId);

            if (channel) {
                openChannel(channel);
            }
        }
    }

    function getDirectChannelUser(channel) {
        let me = userStore.user;

        for (let i = 0; i < channel.channel_members.length; i++) {
            const memberId = channel.channel_members[i].user_id;

            if (me.id != memberId) {
                // Fall back to an id-only object so UserAvatar (which only needs
                // the id) renders while the user record is still loading.
                return userStore.getUserById(memberId) || { id: memberId };
            }
        }
    }

    function getChannelName(channel) {
        return getDirectChannelName(userStore, channel);
    }

    return {
        route,
        channelsUnreadCount,
        dmsUnreadCount,
        regularChannels,
        archivedChannels,
        directMessages,
        unreadByChannel,
        mentionsByChannel,
        rowActive,
        openMeetingPage,
        openChannel,
        openDirectMessageWith,
        isChannelListed,
        showDirectMessage,
        closeDirectMessage,
        getDirectChannelUser,
        getChannelName,
    };
}
