<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div
        class="rounded-xl border border-gray-200 bg-white transition-colors focus-within:border-indigo-400 focus-within:ring-1 focus-within:ring-indigo-400"
    >
        <label :for="inputId" class="sr-only">{{ placeholder }}</label>
        <textarea
            :id="inputId"
            ref="input"
            v-model="text"
            :rows="rows"
            :placeholder="placeholder"
            :disabled="disabled"
            class="block w-full resize-none border-0 bg-transparent px-3 pb-1 pt-2.5 text-sm text-gray-900 placeholder:text-gray-400 focus:outline-none focus:ring-0 disabled:cursor-not-allowed"
            @keydown.enter.exact.prevent="send"
        />
        <div class="flex items-center justify-end gap-x-1.5 px-2 pb-2">
            <span
                v-if="model"
                class="mr-auto inline-flex min-w-0 items-center gap-x-1 px-1 text-xs text-gray-400"
                :title="t('agents.composer.model', { model })"
            >
                <CpuChipIcon class="size-3.5 shrink-0" aria-hidden="true" />
                <span class="sr-only">{{ t("agents.composer.model", { model }) }}</span>
                <span class="truncate" aria-hidden="true">{{ model }}</span>
            </span>
            <BaseButton
                v-if="replying"
                variant="secondary"
                size="small"
                :prepend-icon="StopIcon"
                @click="emit('stop')"
            >
                {{ t("agents.composer.stop") }}
            </BaseButton>
            <button
                v-else
                type="button"
                :disabled="!canSend"
                :aria-label="t('agents.composer.send')"
                :title="t('agents.composer.send')"
                :class="[
                    canSend
                        ? 'bg-indigo-600 text-white hover:bg-indigo-500'
                        : 'cursor-not-allowed text-gray-300',
                    'flex size-8 items-center justify-center rounded-md transition-colors',
                ]"
                @click="send"
            >
                <PaperAirplaneIcon class="size-4" aria-hidden="true" />
            </button>
        </div>
    </div>
</template>

<script setup>
import { computed, onMounted, ref } from "vue";
import { PaperAirplaneIcon, StopIcon } from "@heroicons/vue/24/solid";
import { CpuChipIcon } from "@heroicons/vue/24/outline";
import BaseButton from "@/components/BaseButton.vue";
import { t } from "@/i18n";

const props = defineProps({
    inputId: {
        type: String,
        default: "agent-composer",
    },
    placeholder: {
        type: String,
        default: "",
    },
    model: {
        type: String,
        default: "",
    },
    replying: {
        type: Boolean,
        default: false,
    },
    disabled: {
        type: Boolean,
        default: false,
    },
    autofocus: {
        type: Boolean,
        default: false,
    },
});

const emit = defineEmits(["send", "stop"]);

const maxRows = 8;

const text = ref("");
const input = ref(null);

const rows = computed(() => {
    const lineCount = text.value.split("\n").length;

    return Math.min(lineCount, maxRows);
});

const canSend = computed(() => {
    return text.value.trim() !== "" && !props.replying && !props.disabled;
});

function send() {
    if (!canSend.value) {
        return;
    }

    emit("send", text.value.trim());
    text.value = "";
}

// A message that could not be sent comes back, unless something new was typed.
function restore(previousText) {
    if (text.value.trim() === "") {
        text.value = previousText;
    }
}

defineExpose({ restore });

onMounted(() => {
    if (props.autofocus && input.value) {
        input.value.focus();
    }
});
</script>
