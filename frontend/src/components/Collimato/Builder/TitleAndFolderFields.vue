<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
        <div>
            <label :for="titleId" :class="labelClass">{{
                t("collimato.builder.model_title")
            }}</label>
            <input
                :id="titleId"
                :value="title"
                type="text"
                :maxlength="MAX_TITLE_LENGTH"
                :placeholder="titlePlaceholder"
                :class="inputClass"
                @input="emit('update:title', $event.target.value)"
            />
            <p class="mt-1 text-xs text-gray-500">{{ t("collimato.builder.model_title_help") }}</p>
        </div>
        <div>
            <span :class="labelClass">{{ t("collimato.builder.folder") }}</span>
            <FolderSelect
                :model-value="folder"
                :folders="folders"
                :workspace-id="workspaceId"
                @update:model-value="emit('update:folder', $event)"
                @created="emit('folder-created', $event)"
            />
            <p class="mt-1 text-xs text-gray-500">{{ t("collimato.builder.folder_help") }}</p>
        </div>
    </div>
</template>

<script setup>
import { useId } from "vue";
import { t } from "@/i18n/index.js";
import FolderSelect from "@/components/Collimato/Builder/FolderSelect.vue";

// The server refuses a longer title.
const MAX_TITLE_LENGTH = 100;

defineProps({
    title: { type: String, default: "" },
    folder: { type: String, default: "" },
    titlePlaceholder: { type: String, default: "" },
    folders: { type: Array, default: () => [] },
    workspaceId: { type: String, required: true },
});

const emit = defineEmits(["update:title", "update:folder", "folder-created"]);

const titleId = useId();

const labelClass = "block text-sm font-medium text-gray-700";
const inputClass =
    "mt-1 block w-full rounded-md border-0 py-1.5 text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-indigo-600 sm:text-sm";
</script>
