<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div>
        <BaseSelect
            class="mt-1"
            :model-value="modelValue"
            :options="options"
            @update:model-value="choose"
        >
            <template #selected>
                <span class="flex items-center gap-x-2 truncate">
                    <FolderIcon class="h-4 w-4 shrink-0 text-gray-400" aria-hidden="true" />
                    <span class="truncate" :class="modelValue ? '' : 'text-gray-500'">
                        {{ chosenPath || t("collimato.folders.no_folder") }}
                    </span>
                </span>
            </template>
            <template #option="{ option, active, selected }">
                <span
                    class="flex items-center gap-x-2 truncate"
                    :style="{ paddingLeft: `${option.depth ?? 0}rem` }"
                >
                    <component
                        :is="option.action ? FolderPlusIcon : FolderIcon"
                        v-if="option.value !== ''"
                        class="h-4 w-4 shrink-0"
                        :class="option.action || active ? '' : 'text-gray-400'"
                        aria-hidden="true"
                    />
                    <span
                        class="truncate"
                        :class="selected && !option.action ? 'font-semibold' : ''"
                        >{{ option.label }}</span
                    >
                </span>
            </template>
        </BaseSelect>

        <div v-if="creating" class="mt-2 flex items-center gap-x-2">
            <input
                ref="nameInput"
                v-model="newName"
                type="text"
                maxlength="100"
                :placeholder="t('collimato.folders.name')"
                class="block w-full rounded-md border-0 py-1.5 text-sm text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-indigo-600"
                @keydown.enter.prevent="create"
                @keydown.esc.stop="creating = false"
            />
            <button
                type="button"
                :disabled="!newName.trim() || saving"
                class="shrink-0 rounded-md bg-indigo-600 px-2.5 py-1.5 text-sm font-semibold text-white shadow-sm hover:bg-indigo-500 disabled:opacity-50"
                @click="create"
            >
                {{ t("common.button.create") }}
            </button>
            <button
                type="button"
                class="shrink-0 rounded-md px-2 py-1.5 text-sm text-gray-500 hover:text-gray-700"
                @click="creating = false"
            >
                {{ t("common.button.cancel") }}
            </button>
        </div>
    </div>
</template>

<script setup>
import { computed, nextTick, ref } from "vue";
import { FolderIcon, FolderPlusIcon } from "@heroicons/vue/20/solid";
import { t } from "@/i18n/index.js";
import BaseSelect from "@/components/BaseSelect.vue";
import collimatoService from "@/services/collimatoService";
import { useAlertStore } from "@/store/alerts";
import { useCollimatoStore } from "@/store/collimato";
import { extractErrorMessage } from "@/utils/errors";
import { folderOptions, folderPaths } from "@/utils/collimato/folders.js";

// The option that opens the box for a new folder's name instead of choosing.
const NEW_FOLDER = "\u0000new";

const props = defineProps({
    modelValue: { type: String, default: "" },
    folders: { type: Array, default: () => [] },
    workspaceId: { type: String, required: true },
});

const emit = defineEmits(["update:modelValue", "created"]);

const alertStore = useAlertStore();
const collimatoStore = useCollimatoStore();

const creating = ref(false);
const newName = ref("");
const saving = ref(false);
const nameInput = ref(null);

const options = computed(() => {
    const list = [{ value: "", label: t.value("collimato.folders.no_folder") }];

    for (const folder of folderOptions(props.folders)) {
        list.push({ value: folder.id, label: folder.name, depth: folder.depth });
    }

    if (collimatoStore.hasPermissionToCreateDataModels) {
        list.push({
            value: NEW_FOLDER,
            label: t.value("collimato.folders.new_folder_option"),
            action: true,
        });
    }

    return list;
});

const chosenPath = computed(() => folderPaths(props.folders).get(props.modelValue) ?? "");

function choose(value) {
    if (value !== NEW_FOLDER) {
        emit("update:modelValue", value);

        return;
    }

    creating.value = true;
    newName.value = "";
    nextTick(() => nameInput.value?.focus());
}

// create makes a folder at the top and puts the model in it.
async function create() {
    const name = newName.value.trim();

    if (!name || saving.value) return;

    saving.value = true;

    try {
        const response = await collimatoService.createFolder(props.workspaceId, name, "");

        emit("created", response.data);
        emit("update:modelValue", response.data.id);
        creating.value = false;
    } catch (error) {
        alertStore.showError(extractErrorMessage(error));
    } finally {
        saving.value = false;
    }
}
</script>
