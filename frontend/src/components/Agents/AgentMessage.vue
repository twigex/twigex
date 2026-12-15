<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div
        class="group relative flex space-x-3 border-t border-gray-200 px-3 pt-2 transition-colors hover:bg-gray-100"
    >
        <div
            v-if="editable && !editing"
            class="pointer-events-none absolute -top-5 right-2 z-10 flex items-center rounded-md border bg-white p-1 opacity-0 focus-within:pointer-events-auto focus-within:opacity-100 group-hover:pointer-events-auto group-hover:opacity-100"
        >
            <button
                type="button"
                class="rounded-md p-1 hover:bg-gray-100"
                :title="t('agents.message.edit')"
                :aria-label="t('agents.message.edit')"
                @click="startEditing"
            >
                <PencilIcon class="size-6 text-gray-400" aria-hidden="true" />
            </button>
        </div>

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

            <div
                v-if="editing"
                ref="editBox"
                class="mt-1 rounded-xl border border-gray-200 bg-white transition-colors focus-within:border-indigo-400 focus-within:ring-1 focus-within:ring-indigo-400"
            >
                <textarea
                    ref="editInput"
                    v-model="draft"
                    rows="1"
                    class="block max-h-40 w-full resize-none overflow-y-auto border-0 bg-transparent px-3 pb-1 pt-2.5 text-sm text-gray-900 focus:outline-none focus:ring-0"
                    @input="fitEditBox"
                    @keydown.enter.exact="saveOnEnter"
                    @keydown.esc="editing = false"
                />
                <div class="flex items-center justify-between gap-x-3 px-3 pb-2">
                    <p class="text-xs text-gray-500">{{ t("agents.message.edit_warning") }}</p>
                    <div class="flex flex-none items-center gap-x-1.5">
                        <button
                            type="button"
                            class="rounded-md px-3 py-1.5 text-sm font-medium text-gray-600 transition-colors hover:bg-gray-100"
                            @click="editing = false"
                        >
                            {{ t("common.button.cancel") }}
                        </button>
                        <button
                            type="button"
                            :disabled="!canSave"
                            class="rounded-md px-3 py-1.5 text-sm font-semibold text-white transition-colors disabled:cursor-not-allowed disabled:opacity-50"
                            :class="canSave ? 'bg-indigo-600 hover:bg-indigo-500' : 'bg-gray-300'"
                            @click="saveEdit"
                        >
                            {{ t("common.button.update") }}
                        </button>
                    </div>
                </div>
            </div>

            <div v-if="toolCalls.length" class="mt-1 flex flex-wrap gap-1.5">
                <span
                    v-for="toolCall in toolChips"
                    :key="toolCall.id"
                    :class="[
                        toolChipColors(toolCall),
                        'inline-flex items-center gap-x-1 rounded-md px-2 py-0.5 text-xs font-medium ring-1 ring-inset',
                    ]"
                >
                    <BaseSpinner
                        v-if="toolCall.state === agentToolCallStates.Running"
                        size="sm"
                        class="text-indigo-600"
                        :label="toolLabel(toolCall)"
                    />
                    <component
                        :is="toolIcon(toolCall)"
                        v-else
                        class="size-3.5"
                        aria-hidden="true"
                    />
                    {{ toolLabel(toolCall) }}
                    <span v-if="toolCall.count > 1" class="font-semibold">
                        ×{{ toolCall.count }}
                    </span>
                </span>
            </div>

            <div
                v-if="text && !editing"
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
import { computed, nextTick, ref, watch } from "vue";
import {
    ClockIcon,
    ExclamationCircleIcon,
    MinusCircleIcon,
    NoSymbolIcon,
    PencilIcon,
    WrenchScrewdriverIcon,
} from "@heroicons/vue/24/outline";
import UserAvatar from "@/components/UserAvatar.vue";
import BaseSpinner from "@/components/BaseSpinner.vue";
import MessageContent from "@/components/Chat/Messages/MessageContent.vue";
import AgentAvatar from "@/components/Agents/AgentAvatar.vue";
import { t } from "@/i18n";
import { useUserStore } from "@/store/user";
import useDateOperations from "@/composables/useDateOperations";
import { useAgentToolLabels } from "@/composables/agents/useAgentToolLabels";
import { agentRoles, agentToolCallStates } from "@/constants/agents";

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
    editable: {
        type: Boolean,
        default: false,
    },
});

const emit = defineEmits(["edit"]);

const userStore = useUserStore();
const { getDateAndTime } = useDateOperations();
const { agentToolLabel } = useAgentToolLabels();

const typingDotDelays = ["0ms", "150ms", "300ms"];

const fromUser = computed(() => props.role === agentRoles.User);

const editing = ref(false);
const draft = ref("");
const editInput = ref(null);
const editBox = ref(null);

const canSave = computed(() => {
    const text = draft.value.trim();

    return text !== "" && text !== props.text;
});

// The agent may start replying, from another tab, while the box is open, and
// a save would then only fail.
watch(
    () => props.editable,
    (editable) => {
        if (!editable) {
            editing.value = false;
        }
    },
);

async function startEditing() {
    draft.value = props.text;
    editing.value = true;

    await nextTick();

    const end = draft.value.length;

    editInput.value?.focus({ preventScroll: true });
    editInput.value?.setSelectionRange(end, end);
    fitEditBox();
}

// Sized to the wrapped text, not its line breaks, since a prompt is often one
// long line. The box stays in view as it grows, so its buttons do too.
function fitEditBox() {
    const input = editInput.value;

    if (!input) {
        return;
    }

    input.style.height = "auto";
    input.style.height = `${input.scrollHeight}px`;
    editBox.value?.scrollIntoView({ block: "nearest" });
}

// Enter that confirms an input method's text, such as Japanese, is not a save.
function saveOnEnter(event) {
    if (event.isComposing) {
        return;
    }

    event.preventDefault();
    saveEdit();
}

function saveEdit() {
    if (!canSave.value) {
        return;
    }

    emit("edit", draft.value.trim());
    editing.value = false;
}

const toolChips = computed(() => {
    const chips = [];

    for (const toolCall of props.toolCalls) {
        const sameChip = chips.find((chip) => {
            return chip.toolName === toolCall.toolName && chip.state === toolCall.state;
        });

        if (sameChip) {
            sameChip.count++;
            continue;
        }

        chips.push({ ...toolCall, count: 1 });
    }

    return chips;
});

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

const toolChipColorsByState = {
    [agentToolCallStates.Failed]: "bg-red-50 text-red-700 ring-red-600/20",
    [agentToolCallStates.Waiting]: "bg-amber-50 text-amber-800 ring-amber-600/20",
    [agentToolCallStates.Declined]: "bg-gray-50 text-gray-500 ring-gray-500/10",
    [agentToolCallStates.NotDone]: "bg-gray-50 text-gray-500 ring-gray-500/10",
};

const toolIconsByState = {
    [agentToolCallStates.Failed]: ExclamationCircleIcon,
    [agentToolCallStates.Waiting]: ClockIcon,
    [agentToolCallStates.Declined]: NoSymbolIcon,
    [agentToolCallStates.NotDone]: MinusCircleIcon,
};

const toolLabelKeysByState = {
    [agentToolCallStates.Failed]: "agents.message.tool_failed",
    [agentToolCallStates.Waiting]: "agents.message.waiting_tool",
    [agentToolCallStates.Declined]: "agents.message.declined_tool",
    [agentToolCallStates.NotDone]: "agents.message.not_done_tool",
};

function toolChipColors(toolCall) {
    return toolChipColorsByState[toolCall.state] ?? "bg-gray-50 text-gray-600 ring-gray-500/10";
}

function toolIcon(toolCall) {
    return toolIconsByState[toolCall.state] ?? WrenchScrewdriverIcon;
}

function toolLabel(toolCall) {
    const tool = agentToolLabel(toolCall.toolName);
    const key = toolLabelKeysByState[toolCall.state] ?? "agents.message.used_tool";

    return t.value(key, { tool });
}
</script>
