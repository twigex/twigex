<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <ChatNavigationSection
        name="meetings"
        :title="t('meetings.nav.title')"
        :icon="CalendarDaysIcon"
        :count="meetingsStore.myMeetings.length"
        :badge="meetingsStore.liveMeetings.length"
        badge-class="bg-green-500"
    >
        <ul role="list" class="mt-2 space-y-1">
            <li
                v-for="m in meetingsStore.liveMeetings"
                :key="m.id"
                role="button"
                tabindex="0"
                @click="openMeetingPage(m)"
                @keydown.enter="openMeetingPage(m)"
                @keydown.space.prevent="openMeetingPage(m)"
                :class="[
                    'flex cursor-pointer items-center justify-between gap-x-2 rounded-md px-2 py-1.5 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-indigo-500',
                    rowActive(m) ? 'bg-indigo-50' : 'hover:bg-gray-50',
                ]"
            >
                <div class="min-w-0">
                    <div
                        class="flex items-center gap-x-1.5 truncate text-sm font-semibold text-gray-700"
                    >
                        <span
                            class="h-2 w-2 shrink-0 rounded-full bg-green-500"
                            aria-hidden="true"
                        />
                        <span class="truncate">{{ m.title }}</span>
                    </div>
                    <div class="truncate text-xs text-gray-400">
                        {{
                            t("meetings.picker.in_call", {
                                count: m.participants,
                            })
                        }}<template v-if="m.channel_name">
                            ·
                            {{
                                t("meetings.nav.in_channel", {
                                    channel: m.channel_name,
                                })
                            }}</template
                        >
                    </div>
                </div>
                <button
                    type="button"
                    @click.stop="joinMeeting(m)"
                    class="shrink-0 rounded-md bg-indigo-600 px-2.5 py-1 text-xs font-semibold text-white hover:bg-indigo-500"
                >
                    {{ t("meetings.picker.join") }}
                </button>
            </li>

            <li
                v-for="m in meetingsStore.scheduledMeetings"
                :key="m.id"
                role="button"
                tabindex="0"
                @click="openMeetingPage(m)"
                @keydown.enter="openMeetingPage(m)"
                @keydown.space.prevent="openMeetingPage(m)"
                :class="[
                    'cursor-pointer rounded-md px-2 py-1.5 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-indigo-500',
                    rowActive(m) ? 'bg-indigo-50' : 'hover:bg-gray-50',
                ]"
            >
                <div class="truncate text-sm font-semibold text-gray-700">
                    {{ m.title }}
                </div>
                <div class="truncate text-xs text-gray-400">
                    {{ getDateAndTime(m.scheduled_at)
                    }}<template v-if="m.channel_name">
                        ·
                        {{
                            t("meetings.nav.in_channel", {
                                channel: m.channel_name,
                            })
                        }}</template
                    >
                </div>
            </li>
        </ul>
    </ChatNavigationSection>
</template>

<script setup>
import { t } from "@/i18n/index.js";

import { CalendarDaysIcon } from "@heroicons/vue/20/solid";
import ChatNavigationSection from "@/components/Chat/Navigation/ChatNavigationSection.vue";
import { useChannelsStore } from "@/store/channels";
import { useMeetingsStore } from "@/store/meetings";
import useDateOperations from "@/composables/useDateOperations";
import { useChatNavigation } from "@/composables/chat/useChatNavigation";

const channelsStore = useChannelsStore();
const meetingsStore = useMeetingsStore();
const { getDateAndTime } = useDateOperations();
const { rowActive, openMeetingPage } = useChatNavigation();

function joinMeeting(meeting) {
    channelsStore.openVideoChat(meeting);
}
</script>
