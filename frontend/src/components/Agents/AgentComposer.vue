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
            <button
                v-if="replying"
                type="button"
                class="inline-flex items-center gap-x-1.5 rounded-md px-3 py-1.5 text-sm font-medium text-gray-600 transition-colors hover:bg-gray-100"
                @click="emit('stop')"
            >
                <StopIcon class="size-4" aria-hidden="true" />
                {{ t("agents.composer.stop") }}
            </button>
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

onMounted(() => {
    if (props.autofocus && input.value) {
        input.value.focus();
    }
});
</script>
