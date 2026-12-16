<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <Menu as="div" class="relative text-left">
        <MenuButton ref="reference" :class="buttonClass" :aria-label="label">
            <slot />
        </MenuButton>

        <transition
            enter-active-class="transition ease-out duration-100"
            enter-from-class="transform opacity-0 scale-95"
            enter-to-class="transform opacity-100 scale-100"
            leave-active-class="transition ease-in duration-75"
            leave-from-class="transform opacity-100 scale-100"
            leave-to-class="transform opacity-0 scale-95"
        >
            <MenuItems
                ref="floating"
                class="z-30 w-56 origin-top-right rounded-md bg-white py-1 shadow-lg ring-1 ring-black/5 focus:outline-none"
                :style="floatingStyles"
            >
                <MenuItem v-slot="{ active }" @click="channelsStore.newChannelDialog = true">
                    <a
                        :class="[
                            active ? 'bg-gray-100 text-gray-900' : 'text-gray-700',
                            'flex cursor-pointer items-center px-4 py-2 text-sm',
                        ]"
                    >
                        <PlusIcon class="mr-3 size-5 text-gray-400" aria-hidden="true" />
                        {{ t("channels.navigation.menu.create_channel") }}
                    </a>
                </MenuItem>
                <MenuItem v-slot="{ active }" @click="channelsStore.browseChannelDialog = true">
                    <a
                        :class="[
                            active ? 'bg-gray-100 text-gray-900' : 'text-gray-700',
                            'flex cursor-pointer items-center px-4 py-2 text-sm',
                        ]"
                    >
                        <GlobeAltIcon class="mr-3 size-5 text-gray-400" aria-hidden="true" />
                        {{ t("channels.navigation.menu.browse_channels") }}
                    </a>
                </MenuItem>
            </MenuItems>
        </transition>
    </Menu>
</template>

<script setup>
import { ref } from "vue";
import { Menu, MenuButton, MenuItem, MenuItems } from "@headlessui/vue";
import { GlobeAltIcon } from "@heroicons/vue/24/outline";
import { PlusIcon } from "@heroicons/vue/24/solid";
import { useFloating, flip, shift } from "@floating-ui/vue";
import { autoUpdate } from "@floating-ui/dom";
import { t } from "@/i18n/index.js";
import { useChannelsStore } from "@/store/channels";

defineProps({
    buttonClass: {
        type: String,
        default: "",
    },
    label: {
        type: String,
        default: undefined,
    },
});

const channelsStore = useChannelsStore();

const reference = ref(null);
const floating = ref(null);

const { floatingStyles } = useFloating(reference, floating, {
    strategy: "fixed",
    transform: false,
    placement: "bottom-end",
    middleware: [flip(), shift({ padding: 8 })],
    whileElementsMounted: autoUpdate,
});
</script>
