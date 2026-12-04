// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { drillDownKeyFor } from "@/utils/collimato/charts/chartTypes.js";
import { labelOf } from "@/utils/collimato/charts/chartLabels.js";
import { yesNoLabel } from "@/utils/collimato/yesNo.js";

//Returns values for drillDownValues for options in axisSeriesChart without empty value translation
function valuesOfRaw(item, dimensions) {
    return dimensions.map((dimension) => item[dimension] ?? null);
}

export function recordDrillDownValues(known, label, item, dimensions) {
    if (!Object.hasOwn(known, label)) {
        known[label] = {};
    }

    const entry = known[label];
    const values = valuesOfRaw(item, dimensions);

    dimensions.forEach((dimension, index) => {
        const value = values[index];

        if (!entry[dimension]) {
            entry[dimension] = [];
        }

        if (!entry[dimension].includes(value)) {
            entry[dimension].push(value);
        }
    });
}

function drillDownFilter(member, values) {
    const hasNull = values.includes(null);
    const withoutNull = values.filter((value) => value !== null);
    const named = withoutNull.map((value) => String(value));

    const equals = { member: member, operator: "equals", values: named };
    const notSet = { member: member, operator: "notSet" };

    if (!hasNull) {
        return equals;
    }

    if (named.length === 0) {
        return notSet;
    }

    return { or: [notSet, equals] };
}

export function drillDownFilters(clicked) {
    const filters = [];

    if (!clicked) {
        return filters;
    }

    Object.keys(clicked).forEach((member) => {
        const values = clicked[member];

        filters.push(drillDownFilter(member, values));
    });

    return filters;
}

export function filterMembers(filter) {
    if (filter.or) {
        return filter.or.flatMap((inner) => filterMembers(inner));
    }

    if (!filter.member) {
        return [];
    }

    return [filter.member];
}

export function filterValues(filter) {
    if (filter.operator === "notSet") {
        return [null];
    }

    if (filter.or) {
        return filter.or.flatMap((inner) => filterValues(inner));
    }

    if (!filter.values) {
        return [];
    }

    return filter.values;
}

export function drillDownValuesFor(chartType, option, params) {
    const key = drillDownKeyFor(chartType);

    if (!option || !option.drillDownValues) {
        return {};
    }

    const known = option.drillDownValues[key];

    if (!known) {
        return {};
    }

    const label = params[key];

    if (!Object.hasOwn(known, label)) {
        return {};
    }

    return known[label];
}

function breadcrumbName(dimensions, chartName, fieldTitles) {
    if (dimensions.length === 0) {
        return chartName;
    }

    const names = dimensions.map(
        (dimension) => fieldTitles.get(dimension)?.title ?? dimension.split(".").at(-1),
    );

    return names.join(", ");
}

function filtersAddedSince(previous, query) {
    const before = (previous?.filters ?? []).map((filter) => JSON.stringify(filter));

    return (query.filters ?? []).filter((filter) => !before.includes(JSON.stringify(filter)));
}

// A drill-down filter holds its values as text, so a yes/no field's "true" is
// named as Yes by knowing the field is yes/no.
function filterLabels(filter, yesNoFields) {
    const isYesNo = filterMembers(filter).some((member) => yesNoFields.has(member));

    return filterValues(filter).map((value) => {
        if (isYesNo && value !== null) {
            return yesNoLabel(value);
        }

        return labelOf(value);
    });
}

function breadcrumbValue(filters, yesNoFields) {
    const labels = filters.flatMap((filter) => filterLabels(filter, yesNoFields));
    const unique = [];

    labels.forEach((label) => {
        if (!unique.includes(label)) {
            unique.push(label);
        }
    });

    return unique.join(", ");
}

// fieldTitles, from fieldTitles in dataModels.js, names each step's fields as
// people named them; without it, by the field's own name.
export function drillDownBreadcrumbs(
    trail,
    chartName,
    yesNoFields = new Set(),
    fieldTitles = new Map(),
) {
    return trail.map((query, index) => {
        const previous = trail[index - 1];
        const added = filtersAddedSince(previous, query);

        return {
            query: query,
            name: breadcrumbName(query.dimensions ?? [], chartName, fieldTitles),
            value: breadcrumbValue(added, yesNoFields),
        };
    });
}
