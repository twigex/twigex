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
                    {{
                        access.granted
                            ? t("collimato.twigex_data.all_projects")
                            : t("collimato.twigex_data.own_projects")
                    }}
                </p>
            </div>
        </div>

        <div v-if="access.can_grant" class="mt-4 border-t border-gray-100 pt-4">
            <ToggleSwitch
                :model-value="access.granted"
                :label="t('collimato.twigex_data.grant')"
                :disabled="saving"
                @update:model-value="setGrant"
            />
            <p class="mt-1 text-xs text-gray-500">
                {{ t("collimato.twigex_data.grant_help") }}
            </p>
        </div>
    </div>
</template>

<script setup>
import { onMounted, ref } from "vue";
import { CircleStackIcon } from "@heroicons/vue/24/outline";
import { t } from "@/i18n/index.js";
import ToggleSwitch from "@/components/ToggleSwitch.vue";
import collimatoService from "@/services/collimatoService";
import { useAlertStore } from "@/store/alerts";
import { extractErrorMessage } from "@/utils/errors";

const props = defineProps({
    workspaceId: { type: String, required: true },
});

const alertStore = useAlertStore();

const access = ref(null);
const saving = ref(false);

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

function setGrant(granted) {
    saving.value = true;

    collimatoService
        .setTwigexDataGrant(props.workspaceId, granted)
        .then(() => {
            access.value = { ...access.value, granted };
        })
        .catch((error) => alertStore.showError(extractErrorMessage(error)))
        .finally(() => {
            saving.value = false;
        });
}

onMounted(load);
</script>
