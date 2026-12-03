// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, it, expect } from "vitest";
import { groupDataModels, modelMatches, showsName } from "@/utils/collimato/modelGroups.js";

function dataset(name, title, more = {}) {
    return { name, title, folder: "", isView: false, ...more };
}

function view(name, title, more = {}) {
    return { name, title, folder: "", isView: true, ...more };
}

function groupsOf(models) {
    return groupDataModels(models).map((group) => ({
        kind: group.kind,
        label: group.label,
        names: group.models.map((model) => model.name),
    }));
}

describe("groupDataModels", () => {
    it("lists views, then each folder by its path, then datasets", () => {
        const models = [
            dataset("t3f2", "Tasks", { folder: "Projects / Marketing" }),
            dataset("orders", "Orders"),
            view("overview", "Project overview", { folder: "Projects / Marketing" }),
            view("sales", "Sales"),
            dataset("ad_hoc", "Ad hoc"),
            dataset("countries", "Countries", { folder: "Reference" }),
        ];

        expect(groupsOf(models)).toEqual([
            { kind: "views", label: "", names: ["sales"] },
            { kind: "folder", label: "Projects / Marketing", names: ["overview", "t3f2"] },
            { kind: "folder", label: "Reference", names: ["countries"] },
            { kind: "datasets", label: "", names: ["ad_hoc", "orders"] },
        ]);
    });
});

describe("modelMatches", () => {
    const tasks = dataset("AbCd_t3f2", "Tasks", { folder: "Marketing" });

    it("finds a model by its title, name or folder", () => {
        expect(modelMatches(tasks, "task")).toBe(true);
        expect(modelMatches(tasks, "t3f2")).toBe(true);
        expect(modelMatches(tasks, " market ")).toBe(true);
        expect(modelMatches(tasks, "sales")).toBe(false);
        expect(modelMatches(tasks, "")).toBe(true);
    });
});

describe("showsName", () => {
    it("shows the name only when the title does not already say it", () => {
        expect(showsName(dataset("AbCd_t3f2", "Tasks"))).toBe(true);
        expect(showsName(dataset("store_regions", "Store Regions"))).toBe(false);
        expect(showsName(dataset("orders", ""))).toBe(false);
    });
});
