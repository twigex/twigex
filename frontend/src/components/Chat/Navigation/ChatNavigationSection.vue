<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <section :class="open ? 'pb-5' : ''">
        <div
            class="group sticky top-0 z-10 flex items-center gap-x-1 rounded-md bg-white pr-1 hover:bg-gray-50"
        >
            <button
                type="button"
                class="flex min-w-0 flex-1 items-center gap-x-2 rounded-md px-2 py-1.5 text-left text-sm font-semibold leading-6 text-gray-600 focus-visible:outline focus-visible:outline-2 focus-visible:outline-indigo-600"
                :aria-expanded="open"
                :aria-controls="panelId"
                @click="toggle"
            >
                <ChevronRightIcon
                    :class="[
                        'h-3.5 w-3.5 shrink-0 text-gray-400 transition-transform duration-200',
                        open ? 'rotate-90' : '',
                    ]"
                    aria-hidden="true"
                />
                <component :is="icon" class="h-4 w-4 shrink-0 text-gray-400" aria-hidden="true" />
                <span class="shrink-0">{{ title }}</span>
                <slot name="title-extra" />
                <span v-if="!open && count > 0" class="text-xs font-normal text-gray-400">
                    {{ count > 99 ? "99+" : count }}
                </span>
            </button>

            <span
                v-if="!open && badge > 0"
                :class="[
                    badgeClass,
                    'rounded-full px-1.5 text-xs font-medium leading-5 text-white',
                ]"
                aria-hidden="true"
            >
                {{ badge > 99 ? "99+" : badge }}
            </span>

            <div
                v-if="$slots.actions"
                :class="[
                    'items-center gap-x-0.5',
                    open ? 'flex' : 'hidden group-hover:flex group-has-[:focus-visible]:flex',
                ]"
            >
                <slot name="actions" />
            </div>
        </div>

        <div v-show="open" :id="panelId">
            <slot />
        </div>
    </section>
</template>

<script setup>
import { ref } from "vue";
import { ChevronRightIcon } from "@heroicons/vue/20/solid";

const props = defineProps({
    name: {
        type: String,
        required: true,
    },
    title: {
        type: String,
        required: true,
    },
    icon: {
        type: [Object, Function],
        required: true,
    },
    count: {
        type: Number,
        default: 0,
    },
    badge: {
        type: Number,
        default: 0,
    },
    badgeClass: {
        type: String,
        default: "bg-red-500",
    },
    defaultOpen: {
        type: Boolean,
        default: true,
    },
});

const storageKey = `chat_nav_${props.name}_open`;
const panelId = `chat-nav-${props.name}`;

const saved = localStorage.getItem(storageKey);
const open = ref(saved === null ? props.defaultOpen : saved === "true");

function toggle() {
    open.value = !open.value;

    localStorage.setItem(storageKey, String(open.value));
}
</script>
