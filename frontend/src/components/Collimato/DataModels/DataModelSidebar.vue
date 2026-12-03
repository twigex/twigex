<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div class="flex w-64 shrink-0 flex-col overflow-hidden border-r">
        <div class="flex shrink-0 items-center justify-between border-b px-3 py-2">
            <span class="text-xs font-semibold uppercase tracking-wide text-gray-400">
                {{ t("collimato.data_view.data_models") }}
            </span>
            <div class="flex items-center gap-x-1">
                <button
                    v-if="canCreate"
                    type="button"
                    :title="t('collimato.folders.new_folder')"
                    :aria-label="t('collimato.folders.new_folder')"
                    class="flex items-center rounded p-1 text-gray-400 hover:bg-gray-100 hover:text-gray-600"
                    @click="newFolder(null)"
                >
                    <FolderPlusIcon class="h-4 w-4" aria-hidden="true" />
                </button>
                <Menu v-if="canCreate" as="div" class="relative">
                    <MenuButton
                        class="flex items-center rounded p-1 text-gray-400 hover:bg-gray-100 hover:text-gray-600"
                    >
                        <PlusIcon class="h-4 w-4" aria-hidden="true" />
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
                            class="absolute right-0 z-10 mt-2 w-48 origin-top-right rounded-md bg-white shadow-lg ring-1 ring-black/5 focus:outline-none"
                        >
                            <div class="py-1">
                                <MenuItem v-slot="{ active }">
                                    <button
                                        type="button"
                                        :class="menuItemClass(active)"
                                        @click="emit('new-dataset')"
                                    >
                                        {{ t("collimato.builder.new_dataset_visual") }}
                                    </button>
                                </MenuItem>
                                <MenuItem v-slot="{ active }">
                                    <button
                                        type="button"
                                        :class="menuItemClass(active)"
                                        @click="emit('new-view')"
                                    >
                                        {{ t("collimato.view_builder.new_view_visual") }}
                                    </button>
                                </MenuItem>
                                <MenuItem v-slot="{ active }">
                                    <button
                                        type="button"
                                        :class="menuItemClass(active)"
                                        @click="newFolder(null)"
                                    >
                                        {{ t("collimato.folders.new_folder") }}
                                    </button>
                                </MenuItem>
                            </div>
                        </MenuItems>
                    </transition>
                </Menu>
            </div>
        </div>

        <div class="shrink-0 border-b px-2 py-2">
            <input
                v-model="search"
                type="search"
                :placeholder="t('common.placeholder.search')"
                class="block w-full rounded-md border-0 py-1 text-sm text-gray-900 ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-indigo-600"
            />
        </div>

        <nav class="flex min-h-0 flex-1 flex-col overflow-y-auto px-2 py-2">
            <p v-if="nothingFound" class="px-2 py-1.5 text-sm text-gray-500">
                {{ t("common.label.no_results") }}
            </p>

            <div v-if="shownTree.length > 0" class="mb-2 space-y-0.5">
                <DataModelFolder v-for="node in shownTree" :key="node.folder.id" :node="node" />
            </div>

            <div
                :data-move-target="TOP"
                class="flex-1 rounded-md p-0.5 pb-2 data-[drop-target]:bg-indigo-50 data-[drop-target]:ring-1 data-[drop-target]:ring-inset data-[drop-target]:ring-indigo-500"
            >
                <p v-if="dragging && draggedFromFolder" class="px-2 py-1.5 text-xs text-indigo-600">
                    {{ t("collimato.folders.drop_outside") }}
                </p>
                <ul role="list" class="space-y-0.5">
                    <DataModelRow
                        v-for="model in shownOutside"
                        :key="model.file.name"
                        :model="model"
                    />
                </ul>
            </div>
        </nav>

        <div v-if="canCreate" class="shrink-0 border-t p-2">
            <button
                type="button"
                class="inline-flex w-full items-center justify-center gap-x-1.5 rounded-md bg-indigo-600 px-3 py-1.5 text-sm font-semibold text-white shadow-sm hover:bg-indigo-500 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600"
                @click="emit('new-dataset')"
            >
                {{ t("collimato.data_view.button.new_data_model") }}
            </button>
        </div>

        <FormDialog
            :open="nameDialog.open"
            :title="nameDialogTitle"
            :confirm-label="nameDialog.folder ? t('common.button.save') : t('common.button.create')"
            :confirm-disabled="!nameDialog.name.trim()"
            :loading="saving"
            @confirm="saveFolderName"
            @close="nameDialog.open = false"
        >
            <label :for="nameInputId" class="block text-sm font-medium text-gray-700">{{
                t("collimato.folders.name")
            }}</label>
            <input
                :id="nameInputId"
                v-model="nameDialog.name"
                type="text"
                maxlength="100"
                class="mt-1 block w-full rounded-md border-0 py-1.5 text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-indigo-600 sm:text-sm"
            />
            <p v-if="nameDialog.parent" class="mt-2 text-xs text-gray-500">
                {{ t("collimato.folders.inside", { folder: nameDialog.parent.name }) }}
            </p>
        </FormDialog>

        <FormDialog
            :open="!!folderToDelete"
            :title="t('collimato.folders.delete')"
            :confirm-label="t('common.button.delete')"
            :loading="saving"
            destructive
            @confirm="confirmDeleteFolder"
            @close="folderToDelete = null"
        >
            <p class="text-sm text-gray-600">
                {{ t("collimato.folders.delete_confirm", { folder: folderToDelete?.name ?? "" }) }}
            </p>
        </FormDialog>
    </div>
</template>

<script setup>
import { computed, provide, reactive, ref, toRef, useId } from "vue";
import { Menu, MenuButton, MenuItem, MenuItems } from "@headlessui/vue";
import { PlusIcon } from "@heroicons/vue/20/solid";
import { FolderPlusIcon } from "@heroicons/vue/24/outline";
import { t } from "@/i18n/index.js";
import FormDialog from "@/components/FormDialog.vue";
import DataModelFolder from "@/components/Collimato/DataModels/DataModelFolder.vue";
import DataModelRow from "@/components/Collimato/DataModels/DataModelRow.vue";
import collimatoService from "@/services/collimatoService";
import { useAlertStore } from "@/store/alerts";
import { extractErrorMessage } from "@/utils/errors";
import { usePointerDrag } from "@/composables/usePointerDrag";
import { modelMatches } from "@/utils/collimato/modelGroups.js";
import { filterTree, folderTree, isInsideFolder } from "@/utils/collimato/folders.js";

// The drop target for taking a model or folder out of its folder.
const TOP = "top";

const props = defineProps({
    workspaceId: { type: String, required: true },
    files: { type: Array, required: true },
    selectedFile: { type: Object, default: null },
    // The workspace's field list, for the titles the server makes from names.
    fieldListDatasets: { type: Array, default: () => [] },
    folders: { type: Array, default: () => [] },
    warningOf: { type: Function, required: true },
    canCreate: { type: Boolean, default: false },
    canEdit: { type: Boolean, default: false },
    canDelete: { type: Boolean, default: false },
});

const emit = defineEmits(["select", "delete", "new-dataset", "new-view", "changed"]);

const alertStore = useAlertStore();
const { dragged, startPress } = usePointerDrag();

const search = ref("");
const saving = ref(false);
const nameInputId = useId();

// Groups and folders opened or closed by hand; the others keep their default.
const toggled = ref(new Set());

const nameDialog = reactive({ open: false, name: "", folder: null, parent: null });
const folderToDelete = ref(null);

function parsedModel(file) {
    try {
        return file?.builder_model ? JSON.parse(file.builder_model) : null;
    } catch {
        return null;
    }
}

// A saved model's name without the extension an old one written by hand has.
function dataModelName(fileName) {
    return fileName.replace(/\.(ya?ml|js)$/, "");
}

const sidebarModels = computed(() =>
    props.files.map((file) => {
        const model = parsedModel(file);
        const name = model?.name ?? dataModelName(file.name);
        const listed = props.fieldListDatasets.find((dataset) => dataset.name === name);
        const isView = file.type === "view";

        return {
            file,
            name,
            title: model?.title || listed?.title || name,
            folderId: model?.folder_id ?? "",
            isView,
            canMove: !!model,
        };
    }),
);

const tree = computed(() => folderTree(props.folders, sidebarModels.value));

const searching = computed(() => search.value.trim() !== "");

function folderMatches(folder) {
    return folder.name.toLowerCase().includes(search.value.trim().toLowerCase());
}

function modelFound(model) {
    return modelMatches(model, search.value);
}

const shownTree = computed(() => {
    if (!searching.value) return tree.value.top;

    return filterTree(tree.value.top, folderMatches, modelFound);
});

const shownOutside = computed(() => tree.value.outside.filter(modelFound));

const nothingFound = computed(
    () => searching.value && shownTree.value.length === 0 && shownOutside.value.length === 0,
);

const nameDialogTitle = computed(() => {
    if (nameDialog.folder) return t.value("collimato.folders.rename");

    return t.value("collimato.folders.new_folder");
});

function menuItemClass(active) {
    const colors = active ? "bg-gray-100 text-gray-900" : "text-gray-700";

    return `${colors} flex w-full items-center px-4 py-2 text-sm font-medium`;
}

// isOpen keeps everything open while searching, so nothing found is hidden.
function isOpen(key, openByDefault) {
    if (searching.value) return true;

    return openByDefault !== toggled.value.has(key);
}

function toggle(key) {
    const changed = new Set(toggled.value);

    if (changed.has(key)) {
        changed.delete(key);
    } else {
        changed.add(key);
    }

    toggled.value = changed;
}

// reveal opens the folders a file is in, so a model selected after saving it
// is not hidden in a closed one.
function reveal(file) {
    const model = sidebarModels.value.find((candidate) => candidate.file === file);

    if (!model) return;

    const byId = new Map(props.folders.map((folder) => [folder.id, folder]));
    let folder = byId.get(model.folderId);

    while (folder) {
        const key = `folder:${folder.id}`;

        if (!isOpen(key, true)) toggle(key);
        folder = byId.get(folder.parent_id);
    }
}

// firstModelIn is the first model in the folders as the list shows them:
// a folder's folders come before its models.
function firstModelIn(nodes) {
    for (const node of nodes) {
        const inside = firstModelIn(node.children) ?? node.models[0];

        if (inside) return inside;
    }

    return null;
}

function firstFile() {
    const firstFolderModel = firstModelIn(tree.value.top);
    const firstOutsideModel = tree.value.outside[0];

    return (firstFolderModel ?? firstOutsideModel)?.file ?? props.files[0] ?? null;
}

defineExpose({ reveal, firstFile });

function select(file) {
    emit("select", file);
}

const dragging = computed(() => dragged.value !== null);

const draggedFromFolder = computed(() => {
    const item = dragged.value;

    if (item?.model) return item.model.folderId !== "";
    if (item?.folder) return item.folder.parent_id !== "";

    return false;
});

function isDragged(thing) {
    const item = dragged.value;

    return item?.model === thing || item?.folder === thing;
}

function pressModel(event, model) {
    if (!props.canEdit || !model.canMove) return;

    startPress(event, {
        start: () => ({ item: { model }, label: model.title, count: 1 }),
        resolveTarget: (id) => {
            const folderId = id === TOP ? "" : id;

            if (folderId === model.folderId) return null;

            return { folderId };
        },
        drop: (item, target) => moveModel(item.model, target.folderId),
    });
}

function pressFolder(event, folder) {
    if (!props.canEdit) return;

    startPress(event, {
        start: () => ({ item: { folder }, label: folder.name, count: 1 }),
        resolveTarget: (id) => {
            const parentId = id === TOP ? "" : id;

            if (parentId === folder.parent_id) return null;
            if (parentId && isInsideFolder(props.folders, parentId, folder.id)) return null;

            return { parentId };
        },
        drop: (item, target) => moveFolder(item.folder, target.parentId),
    });
}

async function run(request) {
    saving.value = true;

    try {
        await request();
        emit("changed");

        return true;
    } catch (error) {
        alertStore.showError(extractErrorMessage(error));

        return false;
    } finally {
        saving.value = false;
    }
}

function moveModel(model, folderId) {
    const files = [{ name: model.file.name, filetype: model.file.type }];

    return run(() => collimatoService.moveDataModels(props.workspaceId, files, folderId));
}

function moveFolder(folder, parentId) {
    return run(() =>
        collimatoService.updateFolder(props.workspaceId, folder.id, { parent_id: parentId }),
    );
}

function newFolder(parent) {
    Object.assign(nameDialog, { open: true, name: "", folder: null, parent });
}

function renameFolder(folder) {
    Object.assign(nameDialog, { open: true, name: folder.name, folder, parent: null });
}

async function saveFolderName() {
    const name = nameDialog.name.trim();

    if (!name || saving.value) return;

    const request = nameDialog.folder
        ? () => collimatoService.updateFolder(props.workspaceId, nameDialog.folder.id, { name })
        : () => collimatoService.createFolder(props.workspaceId, name, nameDialog.parent?.id ?? "");

    if (await run(request)) {
        nameDialog.open = false;
    }
}

function deleteFolder(folder) {
    folderToDelete.value = folder;
}

async function confirmDeleteFolder() {
    const folder = folderToDelete.value;

    await run(() => collimatoService.deleteFolder(props.workspaceId, folder.id));
    folderToDelete.value = null;
}

provide("dataModelSidebar", {
    selectedFile: toRef(props, "selectedFile"),
    warningOf: (file) => props.warningOf(file),
    get canCreate() {
        return props.canCreate;
    },
    get canEdit() {
        return props.canEdit;
    },
    get canDeleteModels() {
        return props.canDelete;
    },
    isOpen,
    toggle,
    select,
    deleteModel: (file) => emit("delete", file),
    pressModel,
    pressFolder,
    isDragged,
    newFolder,
    renameFolder,
    deleteFolder,
});
</script>
