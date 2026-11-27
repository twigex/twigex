<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div
        class="flex space-x-3 border-t border-gray-200 px-3 pt-2 transition-colors hover:bg-gray-100"
    >
        <div class="mt-2 size-8 flex-none">
            <UserAvatar v-if="fromUser" :user="userStore.user" />
            <AgentAvatar v-else />
        </div>

        <div class="flex min-w-0 flex-1 flex-col pb-2 pt-1">
            <div class="flex items-center space-x-2">
                <span class="text-sm font-semibold text-gray-800">{{ authorName }}</span>
                <span v-if="createdAt" class="text-xs text-gray-500">
                    {{ getDateAndTime(createdAt) }}
                </span>
            </div>

            <div v-if="toolCalls.length" class="mt-1 flex flex-wrap gap-1.5">
                <span
                    v-for="toolCall in toolCalls"
                    :key="toolCall.id"
                    :class="[
                        toolChipColors(toolCall),
                        'inline-flex items-center gap-x-1 rounded-md px-2 py-0.5 text-xs font-medium ring-1 ring-inset',
                    ]"
                >
                    <BaseSpinner
                        v-if="toolCall.running"
                        size="sm"
                        class="text-indigo-600"
                        :label="toolLabel(toolCall)"
                    />
                    <ClockIcon v-else-if="toolCall.waiting" class="size-3.5" aria-hidden="true" />
                    <WrenchScrewdriverIcon v-else class="size-3.5" aria-hidden="true" />
                    {{ toolLabel(toolCall) }}
                </span>
            </div>

            <div
                v-if="text"
                class="prose chat-markdown mt-0.5 w-full max-w-full break-words text-sm text-gray-600"
            >
                <MessageContent :text="text" />
            </div>

            <div v-else-if="writing" class="mt-1.5 flex items-center gap-x-1" role="status">
                <span class="sr-only">{{ t("agents.reply.writing") }}</span>
                <span
                    v-for="delay in typingDotDelays"
                    :key="delay"
                    class="size-1.5 animate-bounce rounded-full bg-gray-400"
                    :style="{ animationDelay: delay }"
                    aria-hidden="true"
                />
            </div>
        </div>
    </div>
</template>

<script setup>
import { computed } from "vue";
import { ClockIcon, WrenchScrewdriverIcon } from "@heroicons/vue/24/outline";
import UserAvatar from "@/components/UserAvatar.vue";
import BaseSpinner from "@/components/BaseSpinner.vue";
import MessageContent from "@/components/Chat/Messages/MessageContent.vue";
import AgentAvatar from "@/components/Agents/AgentAvatar.vue";
import { t } from "@/i18n";
import { useUserStore } from "@/store/user";
import useDateOperations from "@/composables/useDateOperations";
import { useAgentToolLabels } from "@/composables/agents/useAgentToolLabels";
import { agentRoles } from "@/constants/agents";

const props = defineProps({
    role: {
        type: String,
        default: agentRoles.Agent,
        validator: (value) => Object.values(agentRoles).includes(value),
    },
    text: {
        type: String,
        default: "",
    },
    toolCalls: {
        type: Array,
        default: () => [],
    },
    agentName: {
        type: String,
        default: "",
    },
    createdAt: {
        type: Number,
        default: 0,
    },
    writing: {
        type: Boolean,
        default: false,
    },
});

const userStore = useUserStore();
const { getDateAndTime } = useDateOperations();
const { agentToolLabel } = useAgentToolLabels();

const typingDotDelays = ["0ms", "150ms", "300ms"];

const fromUser = computed(() => props.role === agentRoles.User);

const authorName = computed(() => {
    if (!fromUser.value) {
        return props.agentName || t.value("agents.message.agent");
    }

    const user = userStore.user;

    if (!user) {
        return "";
    }

    return `${user.name} ${user.lastname}`;
});

function toolChipColors(toolCall) {
    if (toolCall.isError) {
        return "bg-red-50 text-red-700 ring-red-600/20";
    }

    if (toolCall.waiting) {
        return "bg-amber-50 text-amber-800 ring-amber-600/20";
    }

    return "bg-gray-50 text-gray-600 ring-gray-500/10";
}

function toolLabel(toolCall) {
    const tool = agentToolLabel(toolCall.toolName);

    if (toolCall.waiting) {
        return t.value("agents.message.waiting_tool", { tool });
    }

    if (toolCall.isError) {
        return t.value("agents.message.tool_failed", { tool });
    }

    return t.value("agents.message.used_tool", { tool });
}
</script>
