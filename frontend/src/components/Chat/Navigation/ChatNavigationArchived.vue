<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <ChatNavigationSection
        name="archived"
        :title="t('channels.navigation.archived')"
        :icon="ArchiveBoxIcon"
        :count="archivedChannels.length"
        :default-open="false"
    >
        <ul role="list" class="mt-2 space-y-1">
            <li
                v-for="item in archivedChannels"
                :key="item.id"
                role="button"
                tabindex="0"
                class="cursor-pointer rounded-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-indigo-500"
                @click="openChannel(item)"
                @keydown.enter="openChannel(item)"
                @keydown.space.prevent="openChannel(item)"
            >
                <a
                    :class="[
                        item.id == route.params.chatId
                            ? 'bg-gray-50 text-indigo-600'
                            : 'text-gray-400 hover:text-indigo-600 hover:bg-gray-50',
                        'group flex items-center gap-x-3 rounded-md p-2 text-sm leading-6 font-medium',
                    ]"
                >
                    <ArchiveBoxIcon class="size-5 shrink-0" aria-hidden="true" />
                    <span class="truncate">{{ item.displayname }}</span>
                </a>
            </li>
        </ul>
    </ChatNavigationSection>
</template>

<script setup>
import { ArchiveBoxIcon } from "@heroicons/vue/24/outline";
import ChatNavigationSection from "@/components/Chat/Navigation/ChatNavigationSection.vue";
import { t } from "@/i18n/index.js";
import { useChatNavigation } from "@/composables/chat/useChatNavigation";

const { route, archivedChannels, openChannel } = useChatNavigation();
</script>
