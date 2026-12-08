<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <Disclosure v-slot="{ open }" default-open>
        <!-- Enter and Space on the buttons inside are stopped there: the
             heading would otherwise take them to fold the section. -->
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
            <span class="uppercase tracking-wide text-gray-500">
                {{ t("agents.navigation.title") }}
            </span>
            <AgentExperimentalBadge class="ml-1" />
            <span class="flex-1" />
            <button
                v-if="open"
                type="button"
                :aria-label="t('agents.manage.title')"
                :title="t('agents.manage.title')"
                class="rounded p-0.5 text-gray-400 hover:bg-gray-200 hover:text-indigo-600 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600"
                @click.stop="openManage"
                @keydown.enter.stop
                @keydown.space.stop
            >
                <Cog6ToothIcon class="h-4 w-4" aria-hidden="true" />
            </button>
            <button
                v-if="open"
                type="button"
                :aria-label="t('agents.navigation.new_thread')"
                class="rounded p-0.5 text-gray-400 hover:bg-gray-200 hover:text-indigo-600 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600"
                @click.stop="openNewThread"
                @keydown.enter.stop
                @keydown.space.stop
            >
                <PlusIcon class="h-4 w-4" aria-hidden="true" />
            </button>
        </DisclosureButton>
        <DisclosurePanel>
            <ul role="list" class="mt-2 space-y-1">
                <li v-if="!threads.length" class="px-2 py-1.5 text-xs text-gray-400">
                    {{ t("agents.navigation.no_threads") }}
                </li>
                <ChatNavigationAgentThread
                    v-for="thread in threads"
                    :key="thread.id"
                    :thread="thread"
                    :current="thread.id === route.params.threadId"
                    :menu-items="threadMenuItems(thread)"
                    @open="openThread(thread)"
                    @select="(item) => item.action(thread)"
                />
            </ul>

            <Disclosure v-if="archivedThreads.length" as="div" class="mt-2">
                <DisclosureButton
                    v-slot="{ open: archivedOpen }"
                    as="div"
                    class="flex w-full cursor-pointer items-center gap-x-1 rounded-md px-2 py-1 text-xs font-semibold leading-6 text-gray-400 hover:bg-gray-50 hover:text-gray-600"
                >
                    <ChevronDownIcon
                        :class="[
                            'h-3 w-3 shrink-0 transition-transform duration-200',
                            archivedOpen ? '' : '-rotate-90',
                        ]"
                        aria-hidden="true"
                    />
                    <span>{{ t("agents.navigation.archived") }}</span>
                </DisclosureButton>
                <DisclosurePanel>
                    <ul role="list" class="mt-1 space-y-1">
                        <ChatNavigationAgentThread
                            v-for="thread in archivedThreads"
                            :key="thread.id"
                            :thread="thread"
                            :current="thread.id === route.params.threadId"
                            :menu-items="archivedMenuItems()"
                            archived
                            @open="openThread(thread)"
                            @select="(item) => item.action(thread)"
                        />
                    </ul>
                </DisclosurePanel>
            </Disclosure>
        </DisclosurePanel>
    </Disclosure>

    <FormDialog
        :open="Boolean(renamingThread)"
        :title="t('agents.rename_thread.title')"
        :confirm-label="t('common.button.save')"
        :confirm-disabled="!newTitle.trim()"
        :loading="renaming"
        @confirm="renameThread"
        @close="renamingThread = null"
    >
        <label for="agent-thread-title" class="block text-sm font-medium text-gray-900">
            {{ t("agents.rename_thread.label") }}
        </label>
        <input
            id="agent-thread-title"
            v-model="newTitle"
            type="text"
            maxlength="255"
            class="mt-2 block w-full rounded-md border-0 py-1.5 text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-indigo-600 sm:text-sm sm:leading-6"
        />
    </FormDialog>

    <ConfirmDialog
        :open="Boolean(deletingThread)"
        :title="t('agents.delete_thread.title')"
        :message="t('agents.delete_thread.message')"
        :confirm-label="t('common.button.delete')"
        @confirm="deleteThread"
        @close="deletingThread = null"
    />
</template>

<script setup>
import { onMounted, onUnmounted, ref } from "vue";
import { useRoute, useRouter } from "vue-router";
import { storeToRefs } from "pinia";
import { Disclosure, DisclosureButton, DisclosurePanel } from "@headlessui/vue";
import { Cog6ToothIcon, PlusIcon } from "@heroicons/vue/24/solid";
import { ChevronDownIcon } from "@heroicons/vue/20/solid";
import ConfirmDialog from "@/components/ConfirmDialog.vue";
import FormDialog from "@/components/FormDialog.vue";
import AgentExperimentalBadge from "@/components/Agents/AgentExperimentalBadge.vue";
import ChatNavigationAgentThread from "@/components/Chat/Navigation/ChatNavigationAgentThread.vue";
import { t } from "@/i18n";
import { onReconnect } from "@/js/websocket";
import { useAgentsStore } from "@/store/agents";
import { agentReplyStatus } from "@/constants/agents";

const route = useRoute();
const router = useRouter();
const agentsStore = useAgentsStore();
const { threads, threadsLoaded, archivedThreads, archivedThreadsLoaded } = storeToRefs(agentsStore);

const renamingThread = ref(null);
const newTitle = ref("");
const renaming = ref(false);
const deletingThread = ref(null);

function openNewThread() {
    router.push({ name: "chat-agents" });
}

function openManage() {
    router.push({ name: "chat-agents-manage" });
}

function openThread(thread) {
    router.push({ name: "chat-agents", params: { threadId: thread.id } });
}

// A thread the agent is writing in cannot be archived or deleted until the
// reply ends, nor summarized while an action waits for a decision.
function threadMenuItems(thread) {
    const items = [{ label: t.value("common.button.rename"), action: openRenameDialog }];

    const writing = thread.reply_status === agentReplyStatus.Writing;
    const waiting = thread.reply_status === agentReplyStatus.NeedsApproval;

    if (!writing && !waiting) {
        items.push({ label: t.value("agents.summarize_thread.button"), action: summarizeThread });
    }

    if (!writing) {
        items.push({ label: t.value("agents.archive_thread.button"), action: archiveThread });
        items.push({ label: t.value("common.button.delete"), action: openDeleteDialog });
    }

    return items;
}

function archivedMenuItems() {
    return [
        { label: t.value("agents.unarchive_thread.button"), action: unarchiveThread },
        { label: t.value("common.button.delete"), action: openDeleteDialog },
    ];
}

function summarizeThread(thread) {
    agentsStore.summarizeThread(thread.id);
}

function archiveThread(thread) {
    agentsStore.archiveThread(thread.id);
}

function unarchiveThread(thread) {
    agentsStore.unarchiveThread(thread.id);
}

function openRenameDialog(thread) {
    renamingThread.value = thread;
    newTitle.value = thread.title;
}

async function renameThread() {
    renaming.value = true;

    const renamed = await agentsStore.renameThread(renamingThread.value.id, newTitle.value.trim());

    renaming.value = false;

    if (renamed) {
        renamingThread.value = null;
    }
}

function openDeleteDialog(thread) {
    deletingThread.value = thread;
}

async function deleteThread() {
    const threadId = deletingThread.value.id;
    const wasOpen = threadId === route.params.threadId;

    deletingThread.value = null;

    const deleted = await agentsStore.deleteThread(threadId);

    if (deleted && wasOpen) {
        router.push({ name: "chat-agents" });
    }
}

let stopListening = null;

onMounted(() => {
    if (!threadsLoaded.value) {
        agentsStore.loadThreads();
    }

    if (!archivedThreadsLoaded.value) {
        agentsStore.loadArchivedThreads();
    }

    // Changes made while the connection was down sent no events.
    stopListening = onReconnect(() => {
        agentsStore.loadThreads();
        agentsStore.loadArchivedThreads();
    });
});

onUnmounted(() => {
    stopListening?.();
});
</script>
