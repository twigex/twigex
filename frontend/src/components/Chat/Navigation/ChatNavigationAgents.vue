<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <Disclosure v-slot="{ open }" default-open>
        <DisclosureButton
            as="div"
            class="sticky top-0 z-10 flex w-full cursor-pointer items-center gap-x-1 rounded-md bg-white px-2 py-1 text-xs font-semibold leading-6 text-gray-400 hover:bg-gray-50 hover:text-gray-600"
        >
            <ChevronDownIcon
                :class="[
                    'h-3 w-3 shrink-0 transition-transform duration-200',
                    open ? '' : '-rotate-90',
                ]"
                aria-hidden="true"
            />
            <span>{{ t("agents.navigation.title") }}</span>
            <span class="flex-1" />
            <button
                v-if="open"
                type="button"
                :aria-label="t('agents.navigation.new_thread')"
                class="rounded p-0.5 text-gray-400 hover:bg-gray-200 hover:text-indigo-600 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600"
                @click.stop="openNewThread"
            >
                <PlusIcon class="h-4 w-4" aria-hidden="true" />
            </button>
        </DisclosureButton>
        <DisclosurePanel>
            <ul role="list" class="mt-2 space-y-1">
                <li v-if="!threads.length" class="px-2 py-1.5 text-xs text-gray-400">
                    {{ t("agents.navigation.no_threads") }}
                </li>
                <li
                    v-for="thread in threads"
                    :key="thread.id"
                    role="button"
                    tabindex="0"
                    class="cursor-pointer rounded-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-indigo-500"
                    @click="openThread(thread)"
                    @keydown.enter="openThread(thread)"
                    @keydown.space.prevent="openThread(thread)"
                >
                    <a
                        :class="[
                            thread.id === route.params.threadId
                                ? 'bg-gray-50 text-indigo-600'
                                : 'text-gray-500 hover:text-indigo-600 hover:bg-gray-50',
                            'group flex items-center gap-x-3 rounded-md px-2 py-1.5 text-sm leading-6 font-medium',
                        ]"
                    >
                        <span class="size-6 shrink-0">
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
                            v-else-if="thread.reply_status === agentReplyStatus.NeedsApproval"
                            class="ml-auto shrink-0 rounded-full bg-amber-50 px-2 py-0.5 text-xs font-medium text-amber-800 ring-1 ring-inset ring-amber-600/20"
                        >
                            {{ t("agents.approval.badge") }}
                        </span>
                    </a>
                </li>
            </ul>
        </DisclosurePanel>
    </Disclosure>
</template>

<script setup>
import { onMounted } from "vue";
import { useRoute, useRouter } from "vue-router";
import { storeToRefs } from "pinia";
import { Disclosure, DisclosureButton, DisclosurePanel } from "@headlessui/vue";
import { PlusIcon } from "@heroicons/vue/24/solid";
import { ChevronDownIcon } from "@heroicons/vue/20/solid";
import BaseSpinner from "@/components/BaseSpinner.vue";
import AgentAvatar from "@/components/Agents/AgentAvatar.vue";
import { t } from "@/i18n";
import { useAgentsStore } from "@/store/agents";
import { agentReplyStatus } from "@/constants/agents";

const route = useRoute();
const router = useRouter();
const agentsStore = useAgentsStore();
const { threads, threadsLoaded } = storeToRefs(agentsStore);

function openNewThread() {
    router.push({ name: "chat-agents" });
}

function openThread(thread) {
    router.push({ name: "chat-agents", params: { threadId: thread.id } });
}

onMounted(() => {
    if (!threadsLoaded.value) {
        agentsStore.loadThreads();
    }
});
</script>
