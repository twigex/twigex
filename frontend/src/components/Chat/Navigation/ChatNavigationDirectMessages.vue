<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <ChatNavigationSection
        name="direct_messages"
        :title="t('channels.navigation.direct_messages')"
        :icon="ChatBubbleLeftRightIcon"
        :count="directMessages.length"
        :badge="dmsUnreadCount"
    >
        <template #actions>
            <button
                type="button"
                :aria-label="t('channels.new_message_dialog.title')"
                class="rounded p-0.5 text-gray-400 hover:bg-gray-200 hover:text-indigo-600 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600"
                @click="messageDialog = true"
            >
                <PlusIcon class="h-4 w-4" aria-hidden="true" />
            </button>
        </template>
        <NewMessageDialog v-model="messageDialog" @create="createDM" />

        <ul role="list" class="mt-2 space-y-1">
            <li v-if="!directMessages.length" class="px-2 py-1.5 text-xs text-gray-400">
                {{ t("channels.navigation.no_direct_messages") }}
            </li>
            <li
                v-for="item in directMessages"
                :key="item.id"
                role="button"
                tabindex="0"
                class="cursor-pointer rounded-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-indigo-500"
                @click="openChannel(item)"
                @keydown.enter="openChannel(item)"
                @keydown.space.prevent="openChannel(item)"
            >
                <a
                    :href="item.href"
                    :class="[
                        item.id == route.params.chatId
                            ? 'bg-gray-50 text-indigo-600'
                            : 'text-gray-500 hover:text-indigo-600 hover:bg-gray-50',
                        'group flex gap-x-3 rounded-md px-2 py-1.5 text-sm leading-6 font-medium',
                    ]"
                >
                    <div class="flex flex-row justify-between items-center w-full truncate">
                        <div class="flex flex-row gap-x-3 truncate py-0.5">
                            <div class="min-h-6 min-w-6 h-6 w-6">
                                <UserAvatar :user="getDirectChannelUser(item)" status />
                            </div>

                            <span
                                :class="[
                                    'truncate',
                                    unreadByChannel[item.id] > 0
                                        ? 'font-semibold text-gray-900'
                                        : '',
                                ]"
                                :title="getDirectChannelUser(item)?.email"
                                >{{ getChannelName(item) }}</span
                            >
                        </div>

                        <span
                            v-if="unreadByChannel[item.id] > 0"
                            class="group-hover:hidden flex items-center justify-center whitespace-nowrap rounded-full bg-red-500 px-1.5 text-center text-xs font-medium leading-5 text-white"
                            aria-hidden="true"
                        >
                            {{ unreadByChannel[item.id] > 99 ? "99+" : unreadByChannel[item.id] }}
                        </span>
                    </div>

                    <Menu as="div" class="relative text-left hidden group-hover:block">
                        <div>
                            <MenuButton
                                @click.stop
                                class="flex items-center rounded-full bg-gray-100 text-gray-400 hover:text-gray-600 focus:outline-none focus:ring-2 focus:ring-indigo-500 focus:ring-offset-2 focus:ring-offset-gray-100"
                            >
                                <EllipsisVerticalIcon class="size-5" aria-hidden="true" />
                            </MenuButton>
                        </div>

                        <transition
                            enter-active-class="transition ease-out duration-100"
                            enter-from-class="transform opacity-0 scale-95"
                            enter-to-class="transform opacity-100 scale-100"
                            leave-active-class="transition ease-in duration-75"
                            leave-from-class="transform opacity-100 scale-100"
                            leave-to-class="transform opacity-0 scale-95"
                        >
                            <MenuItems
                                class="absolute right-0 z-20 mt-2 w-56 origin-top-right rounded-md bg-white shadow-lg ring-1 ring-black/5 focus:outline-none"
                            >
                                <div class="py-1">
                                    <MenuItem
                                        v-slot="{ active }"
                                        @click.stop="closeDirectMessage(item)"
                                    >
                                        <a
                                            :class="[
                                                active
                                                    ? 'bg-gray-100 text-gray-600 outline-none'
                                                    : 'text-gray-700',
                                                'block px-4 py-2 text-sm font-normal',
                                            ]"
                                            >{{ t("channels.navigation.close_conversation") }}</a
                                        >
                                    </MenuItem>
                                </div>
                            </MenuItems>
                        </transition>
                    </Menu>
                </a>
            </li>
        </ul>
    </ChatNavigationSection>
</template>

<script setup>
import { t } from "@/i18n/index.js";

import { ref } from "vue";
import NewMessageDialog from "@/components/Chat/Dialogs/NewMessageDialog.vue";
import ChatNavigationSection from "@/components/Chat/Navigation/ChatNavigationSection.vue";
import UserAvatar from "@/components/UserAvatar.vue";
import { Menu, MenuButton, MenuItem, MenuItems } from "@headlessui/vue";
import { PlusIcon } from "@heroicons/vue/24/solid";
import { ChatBubbleLeftRightIcon, EllipsisVerticalIcon } from "@heroicons/vue/20/solid";
import { useChatNavigation } from "@/composables/chat/useChatNavigation";

const {
    route,
    dmsUnreadCount,
    directMessages,
    unreadByChannel,
    openChannel,
    openDirectMessageWith,
    closeDirectMessage,
    getDirectChannelUser,
    getChannelName,
} = useChatNavigation();

const messageDialog = ref(false);

function createDM(data) {
    messageDialog.value = false;
    openDirectMessageWith(data.user, data.name);
}
</script>
