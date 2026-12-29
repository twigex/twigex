<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div class="flex h-full min-h-0 flex-col">
        <header class="h-14 shrink-0 border-b border-gray-200 bg-white">
            <AgentHeader
                :title="currentThread?.title || ''"
                :agent-name="agentName"
                :can-delete="Boolean(currentThread) && !isReplying"
                @delete="deleteDialogOpen = true"
            />
        </header>

        <div class="relative min-h-0 flex-1">
            <div
                v-if="loadingThread"
                class="absolute inset-0 z-10 flex flex-col items-center justify-center gap-3 bg-white"
            >
                <BaseSpinner size="lg" class="text-indigo-600" :label="t('common.label.loading')" />
                <p class="text-sm text-gray-500">{{ t("common.label.loading") }}</p>
            </div>

            <div
                ref="messageListContainer"
                class="relative h-full overflow-y-auto overflow-x-hidden bg-white"
                @scroll="handleScroll"
            >
                <div v-show="!loadingThread" class="flex min-h-full flex-col justify-end">
                    <AgentConversationStart v-if="!hasOlderMessages" :agent-name="agentName" />

                    <div v-if="loadingOlder" class="flex justify-center py-3">
                        <BaseSpinner
                            size="sm"
                            class="text-indigo-600"
                            :label="t('common.label.loading')"
                        />
                    </div>

                    <template v-for="(row, index) in rows" :key="row.id">
                        <DateSeparator v-if="startsADay(index)" :timestamp="row.createdAt" />

                        <AgentSummaryDivider
                            v-if="row.role === agentRoles.Summary"
                            :text="row.text"
                        />

                        <AgentMessage
                            v-else
                            :role="row.role"
                            :text="row.text"
                            :tool-calls="row.toolCalls"
                            :agent-name="agentName"
                            :created-at="row.createdAt"
                            :editable="canEdit(row)"
                            @edit="(text) => editMessage(row.id, text)"
                        />
                    </template>

                    <AgentApprovalCard
                        v-if="shownApproval"
                        :key="shownApproval.tool_call_id"
                        :approval="shownApproval"
                        :agent-name="agentName"
                        :deciding="approvingAll || isReplying || decidingToolCallIds.length > 0"
                        :position="shownApprovalIndex + 1"
                        :total="shownApprovals.length"
                        @approve-all="approveAllDialogOpen = true"
                        @approve="agentsStore.decideToolCall(shownApproval.tool_call_id, true)"
                        @decline="agentsStore.decideToolCall(shownApproval.tool_call_id, false)"
                        @previous="approvalIndex = shownApprovalIndex - 1"
                        @next="approvalIndex = shownApprovalIndex + 1"
                    />

                    <AgentMessage
                        v-if="isReplying && !summarizing"
                        :text="liveText"
                        :tool-calls="liveRowToolCalls"
                        :agent-name="agentName"
                        writing
                    />

                    <div v-if="statusNotice" class="flex justify-center px-4 py-3" role="status">
                        <span
                            class="inline-flex items-center gap-x-1.5 rounded-full bg-amber-50 px-3 py-1 text-xs font-medium text-amber-800 ring-1 ring-inset ring-amber-600/20"
                        >
                            <ExclamationTriangleIcon class="size-4" aria-hidden="true" />
                            {{ statusNotice }}
                        </span>
                    </div>
                </div>
            </div>

            <Transition
                enter-active-class="transition ease-out duration-200"
                enter-from-class="opacity-0 translate-y-2"
                enter-to-class="opacity-100 translate-y-0"
                leave-active-class="transition ease-in duration-150"
                leave-from-class="opacity-100 translate-y-0"
                leave-to-class="opacity-0 translate-y-2"
            >
                <button
                    v-show="showScrollButton"
                    type="button"
                    :aria-label="t('channels.message_view.scroll_to_bottom')"
                    :title="t('channels.message_view.scroll_to_bottom')"
                    class="absolute bottom-4 right-4 z-10 flex size-10 items-center justify-center rounded-full bg-white text-gray-600 shadow-lg ring-1 ring-gray-200 hover:bg-gray-50 hover:text-gray-900 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600"
                    @click="scrollToLatest"
                >
                    <ChevronDownIcon class="size-5" aria-hidden="true" />
                </button>
            </Transition>
        </div>

        <div class="shrink-0 border-t border-gray-200 bg-white">
            <div
                v-if="isArchived"
                class="flex flex-wrap items-center justify-center gap-3 px-4 py-4 text-sm text-gray-500"
                role="status"
            >
                <ArchiveBoxIcon class="size-5 shrink-0 text-gray-400" aria-hidden="true" />
                <span>{{ t("agents.conversation.archived") }}</span>
                <BaseButton
                    variant="secondary"
                    size="small"
                    :is-loading="unarchiving"
                    @click="unarchiveThread"
                >
                    {{ t("agents.unarchive_thread.button") }}
                </BaseButton>
            </div>
            <div v-else class="px-4 pb-4 pt-2">
                <AgentComposer
                    ref="composer"
                    :placeholder="t('agents.composer.placeholder', { agent: agentName })"
                    :model="agentModel"
                    :replying="isReplying"
                    :summarizing="summarizing && isReplying"
                    :summarized="isSummarized"
                    :disabled="loadingThread || !currentThread || agentGone"
                    autofocus
                    @send="sendMessage"
                    @stop="agentsStore.stopReply"
                />
            </div>
        </div>

        <ConfirmDialog
            :open="deleteDialogOpen"
            :title="t('agents.delete_thread.title')"
            :message="t('agents.delete_thread.message')"
            :confirm-label="t('common.button.delete')"
            @confirm="deleteThread"
            @close="deleteDialogOpen = false"
        />

        <ConfirmDialog
            :open="approveAllDialogOpen"
            :title="t('agents.approval.approve_all_title', { count: approvals.length })"
            :message="approveAllMessage"
            :confirm-label="t('agents.approval.approve_all_confirm')"
            @confirm="approveAll"
            @close="approveAllDialogOpen = false"
        />
    </div>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { useRouter } from "vue-router";
import { storeToRefs } from "pinia";
import { ArchiveBoxIcon } from "@heroicons/vue/24/outline";
import { ChevronDownIcon, ExclamationTriangleIcon } from "@heroicons/vue/20/solid";
import BaseButton from "@/components/BaseButton.vue";
import BaseSpinner from "@/components/BaseSpinner.vue";
import ConfirmDialog from "@/components/ConfirmDialog.vue";
import AgentHeader from "@/components/Agents/AgentHeader.vue";
import AgentConversationStart from "@/components/Agents/AgentConversationStart.vue";
import AgentMessage from "@/components/Agents/AgentMessage.vue";
import AgentApprovalCard from "@/components/Agents/AgentApprovalCard.vue";
import AgentComposer from "@/components/Agents/AgentComposer.vue";
import AgentSummaryDivider from "@/components/Agents/AgentSummaryDivider.vue";
import DateSeparator from "@/components/Chat/Messages/DateSeparator.vue";
import { t } from "@/i18n";
import { agentModelLabel } from "@/utils/agents";
import { onReconnect } from "@/js/websocket";
import { useAgentsStore } from "@/store/agents";
import { useChannelScroll } from "@/composables/chat/useChannelScroll";
import { isFirstMessageOfDay } from "@/composables/chat/useMessageGrouping";
import { agentReplyStatus, agentRoles } from "@/constants/agents";
import { conversationRows, liveToolCalls } from "@/utils/agents";

const props = defineProps({
    threadId: {
        type: String,
        default: "",
    },
});

const NEAR_TOP = 300;

const agentsStore = useAgentsStore();
const {
    currentThread,
    messages,
    hasOlderMessages,
    loadingThread,
    liveText,
    liveTools,
    failureReason,
    isReplying,
    summarizing,
    isSummarized,
    approvals,
    decidingToolCallIds,
    agentsLoaded,
} = storeToRefs(agentsStore);

const scroll = useChannelScroll();
const composer = ref(null);
const messageListContainer = scroll.container;

const router = useRouter();

const loadingOlder = ref(false);
const deleteDialogOpen = ref(false);
const showScrollButton = ref(false);
const approvalIndex = ref(0);
const openedApprovalIds = ref([]);
const approveAllDialogOpen = ref(false);
const approvingAll = ref(false);

const failureReasonKeys = {
    timeout: "agents.reply.timeout",
    step_limit: "agents.reply.step_limit",
    repeated_call: "agents.reply.repeated_call",
    token_limit: "agents.reply.token_limit",
    answer_cut: "agents.reply.answer_cut",
    summary_failed: "agents.reply.summary_failed",
    provider_key: "agents.reply.provider_key",
    provider_limit: "agents.reply.provider_limit",
    provider_model: "agents.reply.provider_model",
    provider_too_long: "agents.reply.provider_too_long",
    provider_unavailable: "agents.reply.provider_unavailable",
    provider_rejected: "agents.reply.provider_rejected",
};

const agentName = computed(() => {
    if (!currentThread.value) {
        return "";
    }

    const agent = agentsStore.agentById(currentThread.value.agent_id);

    return agent?.name || "";
});

const agentModel = computed(() => {
    if (!currentThread.value) {
        return "";
    }

    const agent = agentsStore.agentById(currentThread.value.agent_id);

    return agentModelLabel(agent);
});

const agentGone = computed(() => {
    if (!currentThread.value || !agentsLoaded.value) {
        return false;
    }

    const agent = agentsStore.agentById(currentThread.value.agent_id);

    return !agent || agent.available === false;
});

const isArchived = computed(() => Boolean(currentThread.value?.archived_at));

// An archived thread waits, untouched, until it is unarchived.
const shownApprovals = computed(() => {
    if (agentGone.value || isArchived.value) {
        return [];
    }

    return approvals.value;
});

// Requests are shown one at a time. Once one is decided it leaves the list,
// so the same index then points at the request after it.
const shownApprovalIndex = computed(() => {
    const lastIndex = shownApprovals.value.length - 1;

    return Math.max(0, Math.min(approvalIndex.value, lastIndex));
});

const shownApproval = computed(() => {
    return shownApprovals.value[shownApprovalIndex.value] || null;
});

const rows = computed(() => {
    const unanswered = {
        waitingIds: shownApprovals.value.map((approval) => approval.tool_call_id),
        replying: isReplying.value || (isDeciding.value && !agentGone.value && !isArchived.value),
    };

    return conversationRows(messages.value, unanswered);
});

function startsADay(index) {
    const row = rows.value[index];

    if (!row.createdAt) {
        return false;
    }

    const previousRow = rows.value[index - 1];
    const previous = previousRow ? { created: previousRow.createdAt } : null;

    return isFirstMessageOfDay({ created: row.createdAt }, previous);
}

const isDeciding = computed(() => {
    return currentThread.value?.reply_status === agentReplyStatus.NeedsApproval;
});

const savedToolCallIds = computed(() => {
    const ids = new Set();

    for (const row of rows.value) {
        for (const toolCall of row.toolCalls) {
            ids.add(toolCall.id);
        }
    }

    return ids;
});

const liveRowToolCalls = computed(() => {
    const unsavedTools = liveTools.value.filter((tool) => !savedToolCallIds.value.has(tool.id));

    return liveToolCalls(unsavedTools);
});

const statusNotice = computed(() => {
    const status = currentThread.value?.reply_status;

    if (agentGone.value && status !== agentReplyStatus.Writing) {
        return t.value("agents.reply.agent_gone");
    }

    if (status === agentReplyStatus.Stopped) {
        return t.value("agents.reply.stopped");
    }

    if (status === agentReplyStatus.Interrupted) {
        return t.value("agents.reply.interrupted");
    }

    if (status === agentReplyStatus.Failed) {
        const key = failureReasonKeys[failureReason.value] ?? "agents.reply.failed";

        return t.value(key);
    }

    return "";
});

const approveAllMessage = computed(() => {
    const count = approvals.value.length;
    const unread = approvals.value.filter((approval) => {
        return !openedApprovalIds.value.includes(approval.tool_call_id);
    }).length;

    if (unread) {
        return t.value("agents.approval.approve_all_unread", { count, unread });
    }

    return t.value("agents.approval.approve_all_message");
});

async function approveAll() {
    approveAllDialogOpen.value = false;
    approvingAll.value = true;

    const toolCallIds = approvals.value.map((approval) => approval.tool_call_id);

    try {
        await agentsStore.approveAll(toolCallIds);
    } finally {
        approvingAll.value = false;
    }
}

const unarchiving = ref(false);

async function unarchiveThread() {
    unarchiving.value = true;

    await agentsStore.unarchiveThread(currentThread.value.id);

    unarchiving.value = false;
}

async function deleteThread() {
    deleteDialogOpen.value = false;

    const threadId = currentThread.value?.id;

    if (!threadId) {
        return;
    }

    const deleted = await agentsStore.deleteThread(threadId);

    if (deleted) {
        router.push({ name: "chat-agents" });
    }
}

async function loadOlderMessages() {
    loadingOlder.value = true;

    const page = await agentsStore.fetchOlderMessages();

    if (page) {
        scroll.preservePositionWhile(() => agentsStore.prependOlderMessages(page));
    }

    loadingOlder.value = false;
}

function handleScroll(event) {
    scroll.record(event);

    const nearTop = scroll.movedUp.value && scroll.distanceFromTop.value <= NEAR_TOP;

    if (nearTop && hasOlderMessages.value && !loadingOlder.value) {
        loadOlderMessages();
    }

    showScrollButton.value = scroll.distanceFromBottom.value > scroll.viewportHeight.value * 2;
}

function scrollToLatest() {
    scroll.scrollToNewest();
    showScrollButton.value = false;
}

// An edit replaces what came after it, so it waits until no reply is running.
function canEdit(row) {
    if (row.role !== agentRoles.User) {
        return false;
    }

    if (isReplying.value || loadingThread.value || isArchived.value || agentGone.value) {
        return false;
    }

    const saved = messages.value.some((message) => {
        return message.id === row.id && message.position !== undefined;
    });

    return saved;
}

async function editMessage(messageId, text) {
    scrollToLatest();

    await agentsStore.editMessage(messageId, text);
}

async function sendMessage(text) {
    scrollToLatest();

    const sent = await agentsStore.sendMessage(text);

    if (!sent) {
        composer.value?.restore(text);
    }
}

watch(
    () => props.threadId,
    async (threadId) => {
        approvalIndex.value = 0;
        openedApprovalIds.value = [];

        if (threadId && threadId !== currentThread.value?.id) {
            await agentsStore.openThread(threadId);
        }

        await nextTick();
        scrollToLatest();
    },
    { immediate: true },
);

watch(
    () => rows.value.length,
    () => nextTick(() => scroll.followNewest()),
);
watch(liveText, () => nextTick(() => scroll.followNewest()));
watch(
    () => liveTools.value.length,
    () => nextTick(() => scroll.followNewest()),
);
watch(
    () => approvals.value.length,
    () => nextTick(() => scroll.followNewest()),
);

// A request decided in the background leaves the list, so the one on screen
// is looked up again to keep it on screen.
watch(approvals, (list, previousList) => {
    if (!previousList?.length) {
        return;
    }

    const previousIndex = Math.min(approvalIndex.value, previousList.length - 1);
    const previous = previousList[previousIndex];
    const index = list.findIndex((item) => item.tool_call_id === previous.tool_call_id);

    if (index >= 0) {
        approvalIndex.value = index;
    }
});

watch(
    shownApproval,
    (approval) => {
        if (approval && !openedApprovalIds.value.includes(approval.tool_call_id)) {
            openedApprovalIds.value.push(approval.tool_call_id);
        }
    },
    { immediate: true },
);

let stopListening = null;

onMounted(() => {
    agentsStore.loadAgents();

    stopListening = onReconnect(() => agentsStore.reloadCurrentThread());
});

// Nothing reloads a thread that is not on screen, so it is opened afresh
// when the user comes back to it.
onUnmounted(() => {
    if (stopListening) {
        stopListening();
    }

    agentsStore.closeThread();
});
</script>
