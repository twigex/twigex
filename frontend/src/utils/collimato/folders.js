// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { viewsFirstByTitle } from "@/utils/collimato/modelGroups.js";

function byName(first, second) {
    return first.name.localeCompare(second.name);
}

// folderPaths names each folder by its path from the top, such as
// "Marketing / Campaigns", by id.
export function folderPaths(folders) {
    const byId = new Map(folders.map((folder) => [folder.id, folder]));
    const paths = new Map();

    for (const folder of folders) {
        const names = [];
        const seen = new Set();
        let current = folder;

        while (current && !seen.has(current.id)) {
            names.unshift(current.name);
            seen.add(current.id);
            current = byId.get(current.parent_id);
        }

        paths.set(folder.id, names.join(" / "));
    }

    return paths;
}

// isInsideFolder says whether a folder is the other folder or inside it, at
// any depth.
export function isInsideFolder(folders, folderId, otherId) {
    const byId = new Map(folders.map((folder) => [folder.id, folder]));
    const seen = new Set();
    let current = folderId;

    while (current && !seen.has(current)) {
        if (current === otherId) {
            return true;
        }

        seen.add(current);
        current = byId.get(current)?.parent_id;
    }

    return false;
}

// folderTree puts the models into their folders, and the folders into their
// parents. Each node has its folder, its child nodes and its models. Models
// without a folder, or in one that no longer exists, are left out of the tree.
export function folderTree(folders, models) {
    const nodes = new Map();

    for (const folder of folders) {
        nodes.set(folder.id, { folder, children: [], models: [] });
    }

    const top = [];

    for (const node of nodes.values()) {
        const parent = nodes.get(node.folder.parent_id);

        if (parent) {
            parent.children.push(node);
        } else {
            top.push(node);
        }
    }

    const outside = [];

    for (const model of models) {
        const node = nodes.get(model.folderId);

        if (node) {
            node.models.push(model);
        } else {
            outside.push(model);
        }
    }

    for (const node of nodes.values()) {
        node.children.sort((first, second) => byName(first.folder, second.folder));
        node.models.sort(viewsFirstByTitle);
    }

    top.sort((first, second) => byName(first.folder, second.folder));
    outside.sort(viewsFirstByTitle);

    return { top, outside };
}

export function modelCount(node) {
    let count = node.models.length;

    for (const child of node.children) {
        count += modelCount(child);
    }

    return count;
}

// filterTree keeps the folders whose name matches, with everything in them,
// and the folders holding a model that matches, with only those models.
export function filterTree(nodes, folderMatches, modelMatches) {
    const kept = [];

    for (const node of nodes) {
        if (folderMatches(node.folder)) {
            kept.push(node);

            continue;
        }

        const children = filterTree(node.children, folderMatches, modelMatches);
        const models = node.models.filter(modelMatches);

        if (children.length > 0 || models.length > 0) {
            kept.push({ ...node, children, models });
        }
    }

    return kept;
}

export function folderOptions(folders) {
    const { top } = folderTree(folders, []);
    const options = [];

    function add(nodes, depth) {
        for (const node of nodes) {
            options.push({ id: node.folder.id, name: node.folder.name, depth });
            add(node.children, depth + 1);
        }
    }

    add(top, 0);

    return options;
}
