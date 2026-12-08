<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div class="flex items-center gap-x-3 px-4 py-3" aria-hidden="true">
        <div class="flex-1 border-t border-gray-200" />
        <span
            class="px-3 py-0.5 rounded-full bg-gray-100 text-xs font-medium text-gray-500 whitespace-nowrap select-none"
        >
            {{ label }}
        </span>
        <div class="flex-1 border-t border-gray-200" />
    </div>
</template>

<script setup>
import { computed } from "vue";
import { t } from "@/i18n/index.js";
import { dateSeparatorLabel } from "@/composables/chat/useMessageGrouping";
import { useUserStore } from "@/store/user";

const props = defineProps({
    timestamp: { type: [Number, String], required: true },
});

const userStore = useUserStore();

const label = computed(() =>
    dateSeparatorLabel(props.timestamp, {
        locale: userStore.getLanguage || undefined,
        translate: t.value,
    }),
);
</script>
