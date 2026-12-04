<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div v-if="access?.enabled" class="rounded-lg border border-gray-200 bg-white p-4">
        <div class="flex items-start gap-x-3">
            <CircleStackIcon class="h-6 w-6 shrink-0 text-indigo-500" aria-hidden="true" />
            <div class="min-w-0 flex-1">
                <h2 class="text-sm font-semibold text-gray-900">
                    {{ t("collimato.twigex_data.title") }}
                </h2>
                <p class="mt-1 text-sm text-gray-500">
                    {{ t("collimato.twigex_data.description") }}
                </p>
                <p class="mt-2 text-sm text-gray-700">
                    {{ t("collimato.twigex_data.who") }}
                </p>
            </div>
        </div>
    </div>
</template>

<script setup>
import { onMounted, ref } from "vue";
import { CircleStackIcon } from "@heroicons/vue/24/outline";
import { t } from "@/i18n/index.js";
import collimatoService from "@/services/collimatoService";

const props = defineProps({
    workspaceId: { type: String, required: true },
});

const access = ref(null);

function load() {
    collimatoService
        .twigexData(props.workspaceId)
        .then((response) => {
            access.value = response.data;
        })
        .catch(() => {
            access.value = null;
        });
}

onMounted(load);
</script>
