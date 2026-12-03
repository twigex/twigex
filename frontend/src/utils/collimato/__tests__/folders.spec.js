// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, it, expect } from "vitest";
import {
    filterTree,
    folderOptions,
    folderPaths,
    folderTree,
    isInsideFolder,
    modelCount,
} from "@/utils/collimato/folders.js";

const folders = [
    { id: "shop", parent_id: "", name: "Shop" },
    { id: "sales", parent_id: "shop", name: "Sales" },
    { id: "archive", parent_id: "", name: "Archive" },
    { id: "y2026", parent_id: "sales", name: "2026" },
];

function model(name, folderId, more = {}) {
    return { name, title: name, folderId, isView: false, ...more };
}

function names(nodes) {
    return nodes.map((node) => node.folder.name);
}

describe("folderPaths", () => {
    it("names each folder from the top", () => {
        const paths = folderPaths(folders);

        expect(paths.get("y2026")).toBe("Shop / Sales / 2026");
        expect(paths.get("archive")).toBe("Archive");
    });
});

describe("isInsideFolder", () => {
    it("finds a folder inside another at any depth, and the folder itself", () => {
        expect(isInsideFolder(folders, "y2026", "shop")).toBe(true);
        expect(isInsideFolder(folders, "shop", "shop")).toBe(true);
        expect(isInsideFolder(folders, "shop", "y2026")).toBe(false);
        expect(isInsideFolder(folders, "archive", "shop")).toBe(false);
    });
});

describe("folderTree", () => {
    it("puts folders into their parents and models into their folders", () => {
        const models = [
            model("orders", "sales"),
            model("overview", "sales", { isView: true }),
            model("loose", ""),
            model("lost", "deleted-folder"),
        ];

        const { top, outside } = folderTree(folders, models);

        expect(names(top)).toEqual(["Archive", "Shop"]);
        expect(names(top[1].children)).toEqual(["Sales"]);
        expect(top[1].children[0].models.map((m) => m.name)).toEqual(["overview", "orders"]);
        expect(outside.map((m) => m.name)).toEqual(["loose", "lost"]);
        expect(modelCount(top[1])).toBe(2);
    });
});

describe("filterTree", () => {
    const { top } = folderTree(folders, [model("orders", "y2026"), model("stock", "archive")]);

    it("keeps a folder whose name matches with everything in it", () => {
        const kept = filterTree(
            top,
            (folder) => folder.name === "Sales",
            () => false,
        );

        expect(names(kept)).toEqual(["Shop"]);
        expect(kept[0].children[0].children[0].models.map((m) => m.name)).toEqual(["orders"]);
    });

    it("keeps the folders leading to a model that matches", () => {
        const kept = filterTree(
            top,
            () => false,
            (m) => m.name === "stock",
        );

        expect(names(kept)).toEqual(["Archive"]);
    });
});

describe("folderOptions", () => {
    it("lists folders in tree order with their depth", () => {
        expect(folderOptions(folders).map((o) => `${o.depth}:${o.name}`)).toEqual([
            "0:Archive",
            "0:Shop",
            "1:Sales",
            "2:2026",
        ]);
    });
});
