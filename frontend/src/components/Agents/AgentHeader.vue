<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div class="flex h-full w-full items-center px-4">
        <div class="flex min-w-0 items-center gap-x-2">
            <SparklesIcon class="size-5 shrink-0 text-gray-400" aria-hidden="true" />
            <h1 class="truncate text-sm font-semibold text-gray-900">{{ title }}</h1>
            <span
                v-if="agentName"
                class="hidden shrink-0 items-center rounded-full bg-gray-100 px-2 py-0.5 text-xs font-medium text-gray-500 sm:inline-flex"
            >
                {{ agentName }}
            </span>
        </div>

        <BaseButton
            v-if="canDelete"
            variant="ghost"
            color="text-gray-400 hover:bg-gray-100 hover:text-red-600"
            class="ml-auto"
            :prepend-icon="TrashIcon"
            :aria-label="t('agents.delete_thread.button')"
            :title="t('agents.delete_thread.button')"
            @click="emit('delete')"
        />
    </div>
</template>

<script setup>
import { SparklesIcon, TrashIcon } from "@heroicons/vue/24/outline";
import BaseButton from "@/components/BaseButton.vue";
import { t } from "@/i18n";

defineProps({
    title: {
        type: String,
        default: "",
    },
    agentName: {
        type: String,
        default: "",
    },
    canDelete: {
        type: Boolean,
        default: false,
    },
});

const emit = defineEmits(["delete"]);
</script>
