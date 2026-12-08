<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div class="px-4 py-3">
        <div class="flex items-center gap-x-3">
            <div class="flex-1 border-t border-dashed border-gray-300" />
            <button
                type="button"
                class="flex items-center gap-x-1 whitespace-nowrap rounded-full bg-gray-100 px-3 py-0.5 text-xs font-medium text-gray-500 hover:text-gray-700 focus:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500"
                :aria-expanded="open"
                @click="open = !open"
            >
                {{ t("agents.summary.title") }}
                <ChevronDownIcon
                    :class="['size-4 transition-transform', open ? 'rotate-180' : '']"
                    aria-hidden="true"
                />
            </button>
            <div class="flex-1 border-t border-dashed border-gray-300" />
        </div>

        <div
            v-if="open"
            class="mx-auto mt-3 max-w-2xl whitespace-pre-line rounded-md bg-gray-50 px-4 py-3 text-sm text-gray-700"
        >
            {{ text }}
        </div>
    </div>
</template>

<script setup>
import { ref } from "vue";
import { ChevronDownIcon } from "@heroicons/vue/20/solid";
import { t } from "@/i18n";

defineProps({
    text: { type: String, required: true },
});

const open = ref(false);
</script>
