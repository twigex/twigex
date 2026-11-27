<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div class="flex h-full min-h-0 flex-col">
        <header class="h-14 shrink-0 border-b border-gray-200 bg-white">
            <AgentHeader :title="currentThread?.title || ''" :agent-name="agentName" />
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

                    <AgentMessage
                        v-for="row in rows"
                        :key="row.id"
                        :role="row.role"
                        :text="row.text"
                        :tool-calls="row.toolCalls"
                        :agent-name="agentName"
                        :created-at="row.createdAt"
                    />

                    <AgentApprovalCard
                        v-for="approval in approvals"
                        :key="approval.tool_call_id"
                        :approval="approval"
                        :agent-name="agentName"
                        :deciding="decidingToolCallIds.includes(approval.tool_call_id)"
                        @approve="agentsStore.decideToolCall(approval.tool_call_id, true)"
                        @decline="agentsStore.decideToolCall(approval.tool_call_id, false)"
                    />

                    <AgentMessage
                        v-if="isReplying"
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
            <div class="px-4 pb-4 pt-2">
                <AgentComposer
                    :placeholder="t('agents.composer.placeholder', { agent: agentName })"
                    :replying="isReplying"
                    :disabled="loadingThread || !currentThread"
                    autofocus
                    @send="sendMessage"
                    @stop="agentsStore.stopReply"
                />
            </div>
        </div>
    </div>
</template>

<script setup>
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { storeToRefs } from "pinia";
import { ChevronDownIcon, ExclamationTriangleIcon } from "@heroicons/vue/20/solid";
import BaseSpinner from "@/components/BaseSpinner.vue";
import AgentHeader from "@/components/Agents/AgentHeader.vue";
import AgentConversationStart from "@/components/Agents/AgentConversationStart.vue";
import AgentMessage from "@/components/Agents/AgentMessage.vue";
import AgentApprovalCard from "@/components/Agents/AgentApprovalCard.vue";
import AgentComposer from "@/components/Agents/AgentComposer.vue";
import { t } from "@/i18n";
import { onReconnect } from "@/js/websocket";
import { useAgentsStore } from "@/store/agents";
import { useChannelScroll } from "@/composables/chat/useChannelScroll";
import { agentReplyStatus } from "@/constants/agents";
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
    approvals,
    decidingToolCallIds,
} = storeToRefs(agentsStore);

const scroll = useChannelScroll();
const messageListContainer = scroll.container;

const loadingOlder = ref(false);
const showScrollButton = ref(false);

const failureReasonKeys = {
    timeout: "agents.reply.timeout",
    step_limit: "agents.reply.step_limit",
    token_limit: "agents.reply.token_limit",
};

const agentName = computed(() => {
    if (!currentThread.value) {
        return "";
    }

    const agent = agentsStore.agentById(currentThread.value.agent_id);

    return agent?.name || "";
});

const rows = computed(() => conversationRows(messages.value));

const liveRowToolCalls = computed(() => liveToolCalls(liveTools.value));

const statusNotice = computed(() => {
    const status = currentThread.value?.reply_status;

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

async function sendMessage(text) {
    scrollToLatest();
    await agentsStore.sendMessage(text);
}

watch(
    () => props.threadId,
    async (threadId) => {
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

let stopListening = null;

onMounted(() => {
    if (!agentsStore.agents.length) {
        agentsStore.loadAgents();
    }

    stopListening = onReconnect(() => agentsStore.reloadCurrentThread());
});

onUnmounted(() => {
    if (stopListening) {
        stopListening();
    }
});
</script>
