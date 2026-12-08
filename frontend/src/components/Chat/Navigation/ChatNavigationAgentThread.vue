<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <li
        role="button"
        tabindex="0"
        class="group cursor-pointer rounded-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-indigo-500"
        @click="emit('open')"
        @keydown.enter="emit('open')"
        @keydown.space.prevent="emit('open')"
    >
        <a
            :class="[
                current
                    ? 'bg-gray-50 text-indigo-600'
                    : archived
                      ? 'text-gray-400 hover:text-indigo-600 hover:bg-gray-50'
                      : 'text-gray-500 hover:text-indigo-600 hover:bg-gray-50',
                'flex items-center gap-x-3 rounded-md px-2 py-1.5 text-sm leading-6 font-medium',
            ]"
        >
            <ArchiveBoxIcon v-if="archived" class="size-5 shrink-0" aria-hidden="true" />
            <span v-else class="size-6 shrink-0">
                <AgentAvatar />
            </span>
            <span class="truncate">{{ thread.title }}</span>
            <BaseSpinner
                v-if="thread.reply_status === agentReplyStatus.Writing"
                size="sm"
                class="ml-auto shrink-0 text-indigo-600"
                :label="t('agents.reply.writing')"
            />
            <span
                v-else-if="!archived && thread.reply_status === agentReplyStatus.NeedsApproval"
                class="ml-auto shrink-0 rounded-full bg-amber-50 px-2 py-0.5 text-xs font-medium text-amber-800 ring-1 ring-inset ring-amber-600/20"
            >
                {{ t("agents.approval.badge") }}
            </span>

            <!-- Clicks and keys stay in the menu, so they don't open the thread.
                 The open thread always shows it, for screens without hover. -->
            <span
                :class="[
                    current ? 'flex' : 'hidden group-focus-within:flex group-hover:flex',
                    'ml-auto h-6 shrink-0 items-center leading-none',
                ]"
                @click.stop
                @keydown.stop
            >
                <DropdownMenu :items="menuItems" size="sm" @select="(item) => emit('select', item)">
                    <template #button>
                        <span
                            class="flex items-center rounded-full bg-gray-100 text-gray-400 hover:text-gray-600"
                        >
                            <EllipsisVerticalIcon class="size-5" aria-hidden="true" />
                            <span class="sr-only">
                                {{ t("agents.navigation.thread_options") }}
                            </span>
                        </span>
                    </template>
                </DropdownMenu>
            </span>
        </a>
    </li>
</template>

<script setup>
import { ArchiveBoxIcon } from "@heroicons/vue/24/outline";
import { EllipsisVerticalIcon } from "@heroicons/vue/20/solid";
import BaseSpinner from "@/components/BaseSpinner.vue";
import DropdownMenu from "@/components/DropdownMenu.vue";
import AgentAvatar from "@/components/Agents/AgentAvatar.vue";
import { t } from "@/i18n";
import { agentReplyStatus } from "@/constants/agents";

defineProps({
    thread: {
        type: Object,
        required: true,
    },
    menuItems: {
        type: Array,
        required: true,
    },
    current: {
        type: Boolean,
        default: false,
    },
    archived: {
        type: Boolean,
        default: false,
    },
});

const emit = defineEmits(["open", "select"]);
</script>
