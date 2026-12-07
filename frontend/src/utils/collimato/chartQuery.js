// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { hasTimeAxis } from "@/utils/collimato/charts/chartTypes.js";

export const MAX_QUERY_LIMIT = 50000;

export const ORDER_OPTIONS = ["asc", "desc", "none"];
export const ORDER_NONE = "none";

export function mergeFilters(filters) {
    const merged = [];

    filters.forEach((filter) => {
        const values = Array.isArray(filter.value) ? [...filter.value] : [filter.value];

        const existing = merged.find(
            (f) => f.member == filter.member && f.operator == filter.operator,
        );

        if (existing) {
            existing.values.push(...values);

            return;
        }

        merged.push({
            member: filter.member,
            operator: filter.operator,
            values: values,
        });
    });

    return merged;
}

export function buildQuery({
    measures = [],
    dimensions = [],
    orders = [],
    filters = [],
    time = {},
    chartType = "",
}) {
    const query = {
        measures: measures.map((field) => field.name),
        dimensions: dimensions.map((field) => field.name),
        filters: mergeFilters(filters),
        timeDimensions: [],
        order: orders
            .filter((entry) => entry.direction != ORDER_NONE)
            .map((entry) => [entry.name, entry.direction]),
        limit: MAX_QUERY_LIMIT,
    };

    if (time.dimension && hasTimeAxis(chartType)) {
        query.timeDimensions.push({
            dimension: time.dimension.name,
            dateRange: time.dateRange != "custom" ? time.dateRange : [time.startTime, time.endTime],
            granularity: time.granularity ? time.granularity : null,
        });
    }

    return query;
}

// joinableDataModels are the chosen model and the ones its joins reach: a
// query follows joins only in the direction they were made, so a dataset
// that only joins to the chosen one cannot be read with it.
export function joinableDataModels(dataModels, selectedModel) {
    if (!selectedModel) {
        return [];
    }

    const reached = selectedModel.reaches ?? [];
    const reachedModels = dataModels.filter((model) => reached.includes(model.table));

    return [selectedModel, ...reachedModels];
}
