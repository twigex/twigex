<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div class="flex items-center gap-2 text-white">
        <button
            v-if="canMinimize"
            type="button"
            :aria-label="t('calls.controls.minimize')"
            :class="iconButton"
            @click="emit('minimize')"
        >
            <ChevronDownIcon class="h-6 w-6" aria-hidden="true" />
        </button>

        <div class="min-w-0 flex-1 px-1">
            <p class="truncate text-base font-semibold">{{ title }}</p>
            <p class="text-xs tabular-nums text-white/70">{{ elapsed }}</p>
        </div>

        <button
            v-if="canSwitchLayout"
            type="button"
            :aria-label="
                layout === 'grid' ? t('calls.controls.speaker_view') : t('calls.controls.grid_view')
            "
            :class="iconButton"
            @click="emit('switchLayout')"
        >
            <UserIcon v-if="layout === 'grid'" class="h-6 w-6" aria-hidden="true" />
            <Squares2X2Icon v-else class="h-6 w-6" aria-hidden="true" />
        </button>

        <button
            type="button"
            :aria-label="t('calls.controls.people')"
            :class="[iconButton, 'gap-1 px-2']"
            @click="emit('people')"
        >
            <UsersIcon class="h-6 w-6" aria-hidden="true" />
            <span class="text-sm font-medium tabular-nums">{{ peopleCount }}</span>
        </button>
    </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from "vue";
import { t } from "@/i18n";
import { ChevronDownIcon, Squares2X2Icon, UserIcon, UsersIcon } from "@heroicons/vue/24/outline";

const props = defineProps({
    title: {
        type: String,
        default: "",
    },
    startedAt: {
        type: Number,
        required: true,
    },
    peopleCount: {
        type: Number,
        default: 0,
    },
    canMinimize: {
        type: Boolean,
        default: false,
    },
    canSwitchLayout: {
        type: Boolean,
        default: false,
    },
    layout: {
        type: String,
        default: "grid",
    },
});

const emit = defineEmits(["minimize", "switchLayout", "people"]);

const iconButton =
    "flex h-11 min-w-11 items-center justify-center rounded-full bg-black/30 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500";

const now = ref(Date.now());
let ticker = null;

function twoDigits(value) {
    return String(value).padStart(2, "0");
}

const elapsed = computed(() => {
    const totalSeconds = Math.max(0, Math.floor((now.value - props.startedAt) / 1000));
    const hours = Math.floor(totalSeconds / 3600);
    const minutes = Math.floor((totalSeconds % 3600) / 60);
    const seconds = totalSeconds % 60;

    if (hours > 0) {
        return `${hours}:${twoDigits(minutes)}:${twoDigits(seconds)}`;
    }

    return `${twoDigits(minutes)}:${twoDigits(seconds)}`;
});

onMounted(() => {
    ticker = setInterval(() => {
        now.value = Date.now();
    }, 1000);
});

onUnmounted(() => {
    clearInterval(ticker);
});
</script>
