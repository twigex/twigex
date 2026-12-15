// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { nextTick, ref } from "vue";
import { useRoute } from "vue-router";
import { t } from "@/i18n/index.js";
import { useCollimatoStore } from "@/store/collimato";
import { useAlertStore } from "@/store/alerts";
import collimatoService from "@/services/collimatoService.js";
import { extractErrorMessage } from "@/utils/errors";
import { GridStack } from "gridstack";
import "gridstack/dist/gridstack.min.css";

// A fixed row height, close to what a laptop screen gave before. Rows as tall as
// the columns are wide made charts taller than the window on wide screens.
const ROW_HEIGHT_PX = 80;

const NEW_WIDGET_SIZE = { w: 4, h: 4 };

export function useDashboardGrid({
    dashboard,
    charts,
    availableCharts,
    widgets,
    loaded,
    loadMapLayer,
    loadChartData,
}) {
    const route = useRoute();
    const collimatoStore = useCollimatoStore();
    const alertStore = useAlertStore();

    const edit = ref(false);
    const saving = ref(false);
    const layoutBeforeEdit = ref(null);

    let grid = null;
    let listDragCancelled = false;

    function loadGrid() {
        grid = GridStack.init({
            cellHeight: ROW_HEIGHT_PX,
            resizable: { handles: "all" },
            animate: true,
            float: true,
            disableDrag: !edit.value,
            disableResize: !edit.value,
            acceptWidgets: (element) => canDropChart(element.dataset.chartId),
        });

        const myEvent = new Event("widget_resize");

        grid.on("drag", () => window.dispatchEvent(myEvent));
        grid.on("dropped", (event, previousNode, droppedNode) => dropChart(droppedNode));

        // Shrinking a widget shortens the grid, so the browser scrolls the panel
        // by itself, and gridstack adds that scroll to the resize. The grid keeps
        // its height until the resize ends.
        grid.on("resizestart", () => {
            grid.opts.minRow = grid.getRow();
        });

        grid.on("resizestop", () => {
            grid.opts.minRow = 0;

            grid.batchUpdate();
            grid.commit();

            window.dispatchEvent(myEvent);
        });

        loaded.value = true;
    }

    function resizeWidget() {
        window.dispatchEvent(new Event("widget_resize"));
    }

    function canDropChart(chartId) {
        if (!chartId) {
            return false;
        }

        const onDashboard = charts.value.some((chart) => chart.id === chartId);

        return !onDashboard;
    }

    // Gridstack drops a copy of the list card where it was let go; the chart
    // takes its place, at the same spot.
    function dropChart(droppedNode) {
        const chartId = droppedNode.el.dataset.chartId;
        const position = {
            x: droppedNode.x,
            y: droppedNode.y,
            w: droppedNode.w,
            h: droppedNode.h,
        };

        grid.removeWidget(droppedNode.el, true, false);

        if (listDragCancelled) {
            return;
        }

        const chart = availableCharts.value.find((available) => available.id === chartId);

        if (chart) {
            addWidget(chart, position);
        }
    }

    function cancelListDragOnEscape(event) {
        if (event.key !== "Escape") {
            return;
        }

        listDragCancelled = true;

        // Gridstack has no way to cancel a drag from outside the grid, so the
        // drag ends as if the mouse were let go, and the drop is thrown away.
        document.dispatchEvent(new MouseEvent("mouseup"));
    }

    function startListDrag() {
        listDragCancelled = false;

        window.addEventListener("keydown", cancelListDragOnEscape, true);
    }

    function stopListDrag() {
        window.removeEventListener("keydown", cancelListDragOnEscape, true);
    }

    async function setupDragFromList() {
        await nextTick();

        GridStack.setupDragIn(".dashboard-chart-source", {
            appendTo: "body",
            helper: "clone",
            start: startListDrag,
            stop: stopListDrag,
        });
    }

    function addWidget(item, position = { x: 0, y: 0, ...NEW_WIDGET_SIZE }) {
        item.position = position;
        charts.value.push(item);

        nextTick(() => {
            const lastWidgetIndex = charts.value.length - 1;

            if (widgets.value[lastWidgetIndex]) {
                const newWidgetEl = widgets.value[lastWidgetIndex].$el;

                grid.addWidget(
                    newWidgetEl,
                    item.position.x,
                    item.position.y,
                    item.position.w,
                    item.position.h,
                );

                if (item.chart_type === "map") {
                    item.configuration.layers.forEach((layer) => {
                        loadMapLayer(layer, lastWidgetIndex, item);
                    });
                } else {
                    loadChartData(item, lastWidgetIndex);
                }
            }
        });
    }

    function removeWidget(item) {
        const chartIndex = charts.value.findIndex((c) => c.id === item.id);

        if (chartIndex !== -1) {
            grid.removeWidget(widgets.value[chartIndex].$el);
            charts.value.splice(chartIndex, 1);
        }
    }

    function setEditing(on) {
        edit.value = on;
        grid.enableMove(on);
        grid.enableResize(on);

        if (on) {
            setupDragFromList();
        }

        setTimeout(() => resizeWidget(), 300);
    }

    function startEdit() {
        if (!collimatoStore.hasPermissionToEditDashboards) {
            alertStore.showError(t.value("collimato.dashboard.error.no_permission_edit"));

            return;
        }

        layoutBeforeEdit.value = charts.value.map((chart) => ({
            chart: chart,
            position: { ...chart.position },
        }));

        setEditing(true);
    }

    async function saveLayout() {
        saving.value = true;

        try {
            await collimatoService.updateDashboardCharts(
                route.params.workspaceId,
                dashboard.value.id,
                {
                    charts: charts.value.map((chart) => ({
                        id: chart.id,
                        position: { ...chart.position },
                    })),
                },
            );

            layoutBeforeEdit.value = null;
            setEditing(false);
        } catch (error) {
            alertStore.showError(extractErrorMessage(error));
        } finally {
            saving.value = false;
        }
    }

    async function cancelEdit() {
        const snapshot = layoutBeforeEdit.value ?? [];

        const kept = snapshot.map((entry) => entry.chart);

        widgets.value.forEach((widget, index) => {
            if (!kept.includes(charts.value[index]) && widget.$el.gridstackNode) {
                grid.removeWidget(widget.$el, false);
            }
        });

        snapshot.forEach((entry) => Object.assign(entry.chart.position, entry.position));
        charts.value = kept;

        await nextTick();

        grid.batchUpdate();

        widgets.value.forEach((widget, index) => {
            const element = widget.$el;
            const position = charts.value[index].position;

            if (!element.gridstackNode) {
                grid.makeWidget(element);
            }

            grid.update(element, {
                x: position.x,
                y: position.y,
                w: position.w,
                h: position.h,
            });
        });

        grid.commit();

        layoutBeforeEdit.value = null;
        setEditing(false);
    }

    return {
        edit,
        newWidgetSize: NEW_WIDGET_SIZE,
        saving,
        loadGrid,
        resizeWidget,
        addWidget,
        removeWidget,
        startEdit,
        saveLayout,
        cancelEdit,
    };
}
