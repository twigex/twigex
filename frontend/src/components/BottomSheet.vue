<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <Dialog :open="open" class="relative z-[60]" @close="emit('close')">
        <div class="fixed inset-0 bg-black/60" aria-hidden="true" />

        <div class="fixed inset-x-0 bottom-0">
            <DialogPanel
                class="mx-auto max-h-[80vh] max-w-lg overflow-y-auto rounded-t-2xl bg-gray-900 px-4 pb-[max(1.5rem,env(safe-area-inset-bottom))] pt-3 text-white shadow-2xl ring-1 ring-white/10"
            >
                <div class="mx-auto mb-3 h-1 w-10 rounded-full bg-white/30" aria-hidden="true" />
                <DialogTitle :class="showTitle ? 'px-2 pb-2 text-base font-semibold' : 'sr-only'">
                    {{ title }}
                </DialogTitle>

                <slot />
            </DialogPanel>
        </div>
    </Dialog>
</template>

<script setup>
import { Dialog, DialogPanel, DialogTitle } from "@headlessui/vue";

defineProps({
    open: {
        type: Boolean,
        default: false,
    },
    title: {
        type: String,
        required: true,
    },
    showTitle: {
        type: Boolean,
        default: false,
    },
});

const emit = defineEmits(["close"]);
</script>
