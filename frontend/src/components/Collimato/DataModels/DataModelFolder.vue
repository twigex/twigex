<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div
        :data-move-target="node.folder.id"
        class="rounded-md p-0.5 data-[drop-target]:bg-indigo-50 data-[drop-target]:ring-1 data-[drop-target]:ring-inset data-[drop-target]:ring-indigo-500"
    >
        <div
            class="group flex items-center gap-x-1 rounded-md py-1 pl-1 pr-1 text-sm text-gray-700 hover:bg-gray-50"
            :class="sidebar.isDragged(node.folder) ? 'opacity-50' : ''"
            @pointerdown="sidebar.pressFolder($event, node.folder)"
        >
            <button
                type="button"
                class="flex min-w-0 flex-1 items-center gap-x-1.5 text-left"
                :aria-expanded="open"
                @click="sidebar.toggle(key)"
            >
                <ChevronRightIcon
                    class="h-4 w-4 shrink-0 text-gray-400 transition-transform duration-200"
                    :class="open ? 'rotate-90' : ''"
                    aria-hidden="true"
                />
                <component
                    :is="open ? FolderOpenIcon : FolderIcon"
                    class="h-4 w-4 shrink-0 text-gray-400"
                    aria-hidden="true"
                />
                <span class="truncate font-medium">{{ node.folder.name }}</span>
                <span class="shrink-0 text-xs text-gray-400">{{ modelCount(node) }}</span>
            </button>
            <div
                class="invisible flex shrink-0 items-center group-focus-within:visible group-hover:visible"
            >
                <button
                    v-if="sidebar.canCreate"
                    type="button"
                    :title="t('collimato.folders.new_folder_inside')"
                    class="rounded p-0.5 text-gray-400 hover:bg-gray-200 hover:text-gray-600"
                    @click="sidebar.newFolder(node.folder)"
                >
                    <FolderPlusIcon class="h-3.5 w-3.5" aria-hidden="true" />
                </button>
                <button
                    v-if="sidebar.canEdit"
                    type="button"
                    :title="t('collimato.folders.rename')"
                    class="rounded p-0.5 text-gray-400 hover:bg-gray-200 hover:text-gray-600"
                    @click="sidebar.renameFolder(node.folder)"
                >
                    <PencilIcon class="h-3.5 w-3.5" aria-hidden="true" />
                </button>
                <button
                    v-if="sidebar.canDeleteModels"
                    type="button"
                    :title="t('collimato.folders.delete')"
                    class="rounded p-0.5 text-red-400 hover:bg-red-100 hover:text-red-600"
                    @click="sidebar.deleteFolder(node.folder)"
                >
                    <TrashIcon class="h-3.5 w-3.5" aria-hidden="true" />
                </button>
            </div>
        </div>
        <div v-show="open" class="mb-1 ml-3 border-l border-gray-200 pl-1">
            <DataModelFolder v-for="child in node.children" :key="child.folder.id" :node="child" />
            <ul role="list" class="space-y-0.5">
                <DataModelRow v-for="model in node.models" :key="model.file.name" :model="model" />
            </ul>
            <p
                v-if="node.children.length === 0 && node.models.length === 0"
                class="py-1 pl-2 text-xs text-gray-400"
            >
                {{ t("collimato.folders.empty") }}
            </p>
        </div>
    </div>
</template>

<script setup>
import { computed, inject } from "vue";
import { ChevronRightIcon } from "@heroicons/vue/20/solid";
import {
    FolderIcon,
    FolderOpenIcon,
    FolderPlusIcon,
    PencilIcon,
    TrashIcon,
} from "@heroicons/vue/24/outline";
import { t } from "@/i18n/index.js";
import { modelCount } from "@/utils/collimato/folders.js";
import DataModelRow from "@/components/Collimato/DataModels/DataModelRow.vue";

defineOptions({ name: "DataModelFolder" });

const props = defineProps({
    node: { type: Object, required: true },
});

const sidebar = inject("dataModelSidebar");

const key = computed(() => `folder:${props.node.folder.id}`);
const open = computed(() => sidebar.isOpen(key.value, true));
</script>
