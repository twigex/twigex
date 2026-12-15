// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it, vi } from "vitest";
import { createPinia, setActivePinia } from "pinia";
import { nextTick, ref } from "vue";

const fakeGrid = {
    opts: { minRow: 0 },
    handlers: {},
    rows: 21,
    on(name, handler) {
        this.handlers[name] = handler;
    },
    getRow() {
        return Math.max(this.rows, this.opts.minRow);
    },
    batchUpdate: vi.fn(),
    commit: vi.fn(),
    removeWidget: vi.fn(),
    enableMove: vi.fn(),
    enableResize: vi.fn(),
};

const gridOptions = {};
const listDragOptions = {};

vi.mock("gridstack", () => ({
    GridStack: {
        init: (options) => {
            Object.assign(gridOptions, options);

            return fakeGrid;
        },
        setupDragIn: (selector, options) => Object.assign(listDragOptions, options),
    },
}));

vi.mock("vue-router", () => ({
    useRoute: () => ({ params: {} }),
}));

import { useDashboardGrid } from "@/composables/collimato/useDashboardGrid";
import { useCollimatoStore } from "@/store/collimato";

function startGrid({ charts = ref([]), availableCharts = ref([]) } = {}) {
    const grid = useDashboardGrid({
        dashboard: ref(null),
        charts,
        availableCharts,
        widgets: ref([]),
        loaded: ref(false),
        loadMapLayer: vi.fn(),
        loadChartData: vi.fn(),
    });

    grid.loadGrid();

    return grid;
}

describe("useDashboardGrid resizing", () => {
    beforeEach(() => {
        setActivePinia(createPinia());
        fakeGrid.opts.minRow = 0;
        fakeGrid.rows = 21;
        vi.clearAllMocks();
    });

    it("keeps the grid's rows while a widget is resized, so the panel does not scroll", () => {
        startGrid();

        fakeGrid.handlers.resizestart();
        fakeGrid.rows = 17;

        expect(fakeGrid.getRow()).toBe(21);
    });

    it("lets the grid shrink to its widgets once the resize ends", () => {
        startGrid();

        fakeGrid.handlers.resizestart();
        fakeGrid.rows = 17;
        fakeGrid.handlers.resizestop();

        expect(fakeGrid.getRow()).toBe(17);
        expect(fakeGrid.commit).toHaveBeenCalled();
    });
});

describe("useDashboardGrid dropping a chart from the list", () => {
    beforeEach(() => {
        setActivePinia(createPinia());
        vi.clearAllMocks();
    });

    function listCard(chartId) {
        return { dataset: { chartId } };
    }

    it("places the chart where the card was dropped", () => {
        const charts = ref([]);
        const sales = { id: "sales", configuration: {} };
        const card = listCard("sales");

        startGrid({ charts, availableCharts: ref([sales]) });
        fakeGrid.handlers.dropped({}, undefined, { el: card, x: 2, y: 5, w: 3, h: 2 });

        expect(fakeGrid.removeWidget).toHaveBeenCalledWith(card, true, false);
        expect(charts.value).toEqual([sales]);
        expect(sales.position).toEqual({ x: 2, y: 5, w: 3, h: 2 });
    });

    it("throws the drop away when Escape is pressed while dragging", async () => {
        const charts = ref([]);
        const sales = { id: "sales", configuration: {} };
        const card = listCard("sales");

        useCollimatoStore().user = { permissions: ["edit_dashboards"] };

        const grid = startGrid({ charts, availableCharts: ref([sales]) });

        grid.startEdit();
        await nextTick();
        await nextTick();

        listDragOptions.start();
        window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
        listDragOptions.stop();
        fakeGrid.handlers.dropped({}, undefined, { el: card, x: 2, y: 5, w: 4, h: 4 });

        expect(fakeGrid.removeWidget).toHaveBeenCalledWith(card, true, false);
        expect(charts.value).toEqual([]);
    });

    it("does not accept a chart that is already on the dashboard", () => {
        const charts = ref([{ id: "sales" }]);

        startGrid({ charts });

        expect(gridOptions.acceptWidgets(listCard("sales"))).toBe(false);
        expect(gridOptions.acceptWidgets(listCard("orders"))).toBe(true);
    });
});
