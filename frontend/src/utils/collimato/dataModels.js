// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { folderPaths } from "@/utils/collimato/folders.js";

function fieldsOfKind(dataset, kind) {
    return dataset.fields
        .filter((field) => field.kind === kind)
        .map((field) => ({
            name: field.key,
            title: field.title,
            fullTitle: field.fullTitle,
            type: field.type,
        }));
}

// toDataModels lists the server's field list the way the chart, dashboard and
// role screens use it: each dataset or view by name (also as table), its title,
// its folder's path from the workspace's folders, the datasets its joins reach,
// and its dimensions and measures, each field named by its key.
export function toDataModels(fieldList, folders = []) {
    const paths = folderPaths(folders);

    return fieldList.datasets.map((dataset) => ({
        name: dataset.name,
        table: dataset.name,
        title: dataset.title,
        folder: paths.get(dataset.folderId) ?? "",
        isView: dataset.isView,
        reaches: dataset.reaches ?? [],
        dimensions: fieldsOfKind(dataset, "dimension"),
        measures: fieldsOfKind(dataset, "measure"),
    }));
}

// fieldTitles finds each field's title and its dataset's title by the field's
// key, so a chosen field shows as people named it, not as its internal key.
export function fieldTitles(dataModels) {
    const titles = new Map();

    for (const dataModel of dataModels ?? []) {
        const fields = (dataModel.dimensions ?? []).concat(dataModel.measures ?? []);

        for (const field of fields) {
            titles.set(field.name, {
                title: field.title || field.name.split(".").at(-1),
                datasetTitle: dataModel.title || dataModel.name || dataModel.table,
            });
        }
    }

    return titles;
}

// fieldTitleOf gives a field's titles, or its key's parts when the field is
// not in the list, such as one a dataset no longer has.
export function fieldTitleOf(titles, key) {
    const known = titles.get(key);

    if (known) return known;

    const [datasetName, ...rest] = String(key).split(".");

    return { title: rest.join(".") || datasetName, datasetTitle: datasetName };
}
