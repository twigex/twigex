<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <li class="group relative">
        <button
            type="button"
            :class="[
                selected
                    ? 'bg-indigo-50 text-indigo-600'
                    : 'text-gray-700 hover:bg-gray-50 hover:text-indigo-600',
                sidebar.isDragged(model) ? 'opacity-50' : '',
                'flex w-full items-center gap-x-2 rounded-md py-1.5 pl-2 pr-8 text-left text-sm font-medium',
            ]"
            @click="sidebar.select(model.file)"
            @pointerdown="sidebar.pressModel($event, model)"
        >
            <span class="shrink-0" :title="typeLabel">
                <component
                    :is="model.isView ? RectangleStackIcon : CircleStackIcon"
                    :class="[model.isView ? 'text-emerald-600' : 'text-indigo-500', 'h-4 w-4']"
                    aria-hidden="true"
                />
                <span class="sr-only">{{ typeLabel }}</span>
            </span>
            <span class="flex min-w-0 flex-1 flex-col">
                <span class="truncate">{{ model.title }}</span>
                <span v-if="showsName(model)" class="truncate text-xs font-normal text-gray-400">{{
                    model.name
                }}</span>
            </span>
            <ExclamationTriangleIcon
                v-if="warning"
                class="h-4 w-4 shrink-0 text-amber-500"
                :title="warning"
                aria-hidden="true"
            />
        </button>
        <button
            v-if="sidebar.canDeleteModels"
            type="button"
            :title="t('common.button.delete')"
            class="invisible absolute right-1 top-1/2 -translate-y-1/2 rounded p-0.5 text-red-400 hover:bg-red-100 hover:text-red-600 group-focus-within:visible group-hover:visible"
            @click="sidebar.deleteModel(model.file)"
        >
            <TrashIcon class="h-3.5 w-3.5" aria-hidden="true" />
        </button>
    </li>
</template>

<script setup>
import { computed, inject } from "vue";
import {
    CircleStackIcon,
    ExclamationTriangleIcon,
    RectangleStackIcon,
    TrashIcon,
} from "@heroicons/vue/24/outline";
import { t } from "@/i18n/index.js";
import { showsName } from "@/utils/collimato/modelGroups.js";

const props = defineProps({
    model: { type: Object, required: true },
});

const sidebar = inject("dataModelSidebar");

const selected = computed(() => sidebar.selectedFile.value === props.model.file);
const warning = computed(() => sidebar.warningOf(props.model.file));

const typeLabel = computed(() =>
    props.model.isView
        ? t.value("collimato.model_summary.view")
        : t.value("collimato.model_summary.dataset"),
);
</script>
