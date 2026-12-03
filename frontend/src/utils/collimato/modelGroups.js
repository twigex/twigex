// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { t } from "@/i18n/index";

export const GROUP_VIEWS = "views";
export const GROUP_FOLDER = "folder";
export const GROUP_DATASETS = "datasets";

function byTitle(first, second) {
    const firstTitle = first.title || first.name;
    const secondTitle = second.title || second.name;

    return firstTitle.localeCompare(secondTitle);
}

export function viewsFirstByTitle(first, second) {
    if (first.isView !== second.isView) {
        return first.isView ? -1 : 1;
    }

    return byTitle(first, second);
}

// groupDataModels sorts datasets and views into the groups a picker shows
// them in: views without a folder first, then each folder by its path, then
// datasets without a folder. Each model has a name, title, folder (its
// folder's path, or empty) and isView.
export function groupDataModels(models) {
    const views = [];
    const folders = new Map();
    const datasets = [];

    for (const model of models) {
        if (model.folder) {
            if (!folders.has(model.folder)) {
                folders.set(model.folder, {
                    kind: GROUP_FOLDER,
                    key: `folder:${model.folder}`,
                    label: model.folder,
                    models: [],
                });
            }

            folders.get(model.folder).models.push(model);
        } else if (model.isView) {
            views.push(model);
        } else {
            datasets.push(model);
        }
    }

    const groups = [];

    if (views.length > 0) {
        groups.push({ kind: GROUP_VIEWS, key: GROUP_VIEWS, label: "", models: views });
    }

    const sortedFolders = [...folders.values()].sort((first, second) =>
        first.label.localeCompare(second.label),
    );

    groups.push(...sortedFolders);

    if (datasets.length > 0) {
        groups.push({ kind: GROUP_DATASETS, key: GROUP_DATASETS, label: "", models: datasets });
    }

    for (const group of groups) {
        group.models.sort(viewsFirstByTitle);
    }

    return groups;
}

export function groupTitle(group) {
    if (group.kind === GROUP_VIEWS) {
        return t.value("collimato.model_groups.views");
    }

    if (group.kind === GROUP_DATASETS) {
        return t.value("collimato.model_groups.datasets");
    }

    return group.label;
}

export function modelMatches(model, search) {
    const wanted = search.trim().toLowerCase();

    if (!wanted) {
        return true;
    }

    const texts = [model.title, model.name, model.folder];

    return texts.some((text) => (text ?? "").toLowerCase().includes(wanted));
}

function plainWords(text) {
    return text
        .toLowerCase()
        .replace(/[_\s]+/g, " ")
        .trim();
}

// showsName says whether a list should show a model's name under its title:
// only when the title does not already say it, as "Store Regions" says
// store_regions.
export function showsName(model) {
    if (!model.title) {
        return false;
    }

    return plainWords(model.title) !== plainWords(model.name);
}
