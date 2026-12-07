// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, it, expect } from "vitest";
import { fieldTitleOf, fieldTitles, toDataModels } from "@/utils/collimato/dataModels.js";

describe("toDataModels", () => {
    it("lists datasets with their dimensions and totals, each field named by its key", () => {
        const fieldList = {
            datasets: [
                {
                    name: "orders",
                    title: "Orders",
                    isView: false,
                    reaches: ["stores"],
                    fields: [
                        {
                            key: "orders.country",
                            title: "Country",
                            fullTitle: "Orders Country",
                            kind: "dimension",
                            type: "string",
                        },
                        {
                            key: "orders.count",
                            title: "Orders",
                            fullTitle: "Orders Orders",
                            kind: "measure",
                            type: "number",
                            measureType: "count",
                        },
                    ],
                },
            ],
            modelErrors: [],
        };

        expect(toDataModels(fieldList)).toEqual([
            {
                name: "orders",
                table: "orders",
                title: "Orders",
                folder: "",
                isView: false,
                reaches: ["stores"],
                dimensions: [
                    {
                        name: "orders.country",
                        title: "Country",
                        fullTitle: "Orders Country",
                        type: "string",
                    },
                ],
                measures: [
                    {
                        name: "orders.count",
                        title: "Orders",
                        fullTitle: "Orders Orders",
                        type: "number",
                    },
                ],
            },
        ]);
    });

    it("names a dataset's folder by its path", () => {
        const fieldList = {
            datasets: [{ name: "orders", title: "Orders", folderId: "sales", fields: [] }],
        };
        const folders = [
            { id: "shop", parent_id: "", name: "Shop" },
            { id: "sales", parent_id: "shop", name: "Sales" },
        ];

        expect(toDataModels(fieldList, folders)[0].folder).toBe("Shop / Sales");
        expect(toDataModels(fieldList)[0].folder).toBe("");
    });
});

describe("fieldTitles", () => {
    const dataModels = [
        {
            name: "MPFsps_tc079",
            title: "Budget",
            dimensions: [{ name: "MPFsps_tc079.c46aa", title: "Category" }],
            measures: [{ name: "MPFsps_tc079.count", title: "Count" }],
        },
    ];

    it("names a field and its dataset by their titles", () => {
        const titles = fieldTitles(dataModels);

        expect(fieldTitleOf(titles, "MPFsps_tc079.c46aa")).toEqual({
            title: "Category",
            datasetTitle: "Budget",
        });
    });

    it("falls back to the key's parts for a field it does not know", () => {
        const titles = fieldTitles(dataModels);

        expect(fieldTitleOf(titles, "orders.revenue")).toEqual({
            title: "revenue",
            datasetTitle: "orders",
        });
    });
});
