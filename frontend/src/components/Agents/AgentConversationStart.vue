<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div class="flex flex-col items-center justify-center px-6 py-12 text-center">
        <div class="mb-4 size-16">
            <AgentAvatar />
        </div>
        <h2 class="mb-1 text-lg font-semibold text-gray-900">
            {{ title }}
        </h2>
        <p class="max-w-sm text-sm text-gray-500">
            {{ t("agents.start.description") }}
        </p>
        <slot />
    </div>
</template>

<script setup>
import { computed } from "vue";
import AgentAvatar from "@/components/Agents/AgentAvatar.vue";
import { t } from "@/i18n";

const props = defineProps({
    agentName: {
        type: String,
        default: "",
    },
});

const title = computed(() => {
    if (!props.agentName) {
        return t.value("agents.start.title_without_agent");
    }

    return t.value("agents.start.title", { agent: props.agentName });
});
</script>
