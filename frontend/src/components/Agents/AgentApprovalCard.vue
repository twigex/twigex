<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <section
        class="mx-4 my-3 overflow-hidden rounded-lg bg-white shadow-sm ring-1 ring-gray-900/5"
        :aria-label="toolName"
    >
        <div class="flex items-start gap-x-3 border-b border-gray-200 px-4 py-4 sm:px-5">
            <div
                class="flex h-9 w-9 flex-none items-center justify-center rounded-full bg-amber-50 ring-1 ring-inset ring-amber-600/20"
            >
                <ShieldExclamationIcon class="h-5 w-5 text-amber-600" aria-hidden="true" />
            </div>

            <div class="min-w-0 flex-auto">
                <p class="text-xs leading-5 text-gray-500">
                    {{
                        t("agents.approval.asks", { agent: agentName || t("agents.message.agent") })
                    }}
                </p>
                <h3 class="truncate text-sm font-semibold leading-6 text-gray-900">
                    {{ toolName }}
                </h3>
            </div>

            <span
                v-if="total < 2"
                class="inline-flex flex-none items-center rounded-md bg-amber-50 px-2 py-1 text-xs font-medium text-amber-800 ring-1 ring-inset ring-amber-600/20"
            >
                {{ t("agents.approval.badge") }}
            </span>

            <nav
                v-else
                class="flex flex-none items-center gap-x-1"
                :aria-label="t('agents.approval.badge')"
            >
                <BaseButton
                    variant="ghost"
                    size="small"
                    :prepend-icon="ChevronLeftIcon"
                    :aria-label="t('agents.approval.previous')"
                    :title="t('agents.approval.previous')"
                    :is-disabled="position <= 1"
                    @click="emit('previous')"
                />
                <span
                    class="inline-flex items-center rounded-md bg-amber-50 px-2 py-1 text-xs font-medium tabular-nums text-amber-800 ring-1 ring-inset ring-amber-600/20"
                    aria-live="polite"
                >
                    {{ t("agents.approval.position", { position, total }) }}
                </span>
                <BaseButton
                    variant="ghost"
                    size="small"
                    :prepend-icon="ChevronRightIcon"
                    :aria-label="t('agents.approval.next')"
                    :title="t('agents.approval.next')"
                    :is-disabled="position >= total"
                    @click="emit('next')"
                />
            </nav>
        </div>

        <dl v-if="approval.details.length" class="divide-y divide-gray-100">
            <div
                v-for="detail in approval.details"
                :key="detail.field"
                class="px-4 py-3 sm:grid sm:grid-cols-3 sm:gap-4 sm:px-5"
            >
                <dt class="text-sm font-medium leading-6 text-gray-900">
                    {{ fieldLabel(detail.field) }}
                </dt>
                <dd
                    class="mt-1 max-h-48 overflow-y-auto whitespace-pre-wrap break-words text-sm leading-6 text-gray-700 sm:col-span-2 sm:mt-0"
                >
                    {{ fieldValue(detail) }}
                    <span
                        v-if="detail.not_found"
                        class="ml-1 inline-flex items-center rounded-md bg-red-50 px-1.5 py-0.5 text-xs font-medium text-red-700 ring-1 ring-inset ring-red-600/10"
                    >
                        {{ t("agents.approval.not_found") }}
                    </span>
                </dd>
            </div>
        </dl>

        <div
            class="flex flex-col gap-3 border-t border-gray-200 bg-gray-50 px-4 py-3 sm:flex-row sm:items-center sm:justify-between sm:px-5"
        >
            <p class="flex items-center gap-x-1.5 text-xs leading-5 text-gray-500">
                <InformationCircleIcon class="h-4 w-4 flex-none text-gray-400" aria-hidden="true" />
                {{ t("agents.approval.hint") }}
            </p>

            <div class="flex flex-wrap justify-end gap-2">
                <BaseButton
                    v-if="total > 1"
                    variant="secondary"
                    size="small"
                    :is-disabled="deciding"
                    @click="emit('approve-all')"
                >
                    {{ t("agents.approval.approve_all", { count: total }) }}
                </BaseButton>
                <BaseButton
                    variant="secondary"
                    size="small"
                    :is-disabled="deciding"
                    @click="emit('decline')"
                >
                    {{ t("agents.approval.decline") }}
                </BaseButton>
                <BaseButton size="small" :is-loading="deciding" @click="emit('approve')">
                    {{ t("agents.approval.approve") }}
                </BaseButton>
            </div>
        </div>
    </section>
</template>

<script setup>
import { computed } from "vue";
import {
    ChevronLeftIcon,
    ChevronRightIcon,
    InformationCircleIcon,
    ShieldExclamationIcon,
} from "@heroicons/vue/20/solid";
import BaseButton from "@/components/BaseButton.vue";
import { t } from "@/i18n";
import { useAgentToolLabels } from "@/composables/agents/useAgentToolLabels";

const props = defineProps({
    approval: {
        type: Object,
        required: true,
    },
    agentName: {
        type: String,
        default: "",
    },
    deciding: {
        type: Boolean,
        default: false,
    },
    position: {
        type: Number,
        default: 1,
    },
    total: {
        type: Number,
        default: 1,
    },
});

const emit = defineEmits(["approve", "decline", "previous", "next", "approve-all"]);

const { agentToolLabel } = useAgentToolLabels();

const toolName = computed(() => agentToolLabel(props.approval.tool_name));

function fieldLabel(field) {
    const key = `agents.approval.fields.${field}`;
    const label = t.value(key);

    if (label === key) {
        return field;
    }

    return label;
}

const yesNoFields = ["private", "with_subtasks", "link_both_ways"];
const cardinalities = ["one_to_one", "one_to_many", "many_to_one", "many_to_many"];

const chartTypeLabelKeys = {
    big_number: "collimato.charts.new_chart.types.big_number",
    line: "collimato.charts.new_chart.types.line_chart",
    bar: "collimato.charts.new_chart.types.bar_chart",
    time_bar: "collimato.charts.new_chart.types.time_bar_chart",
    pie: "collimato.charts.new_chart.types.pie_chart",
};

function fieldValue(detail) {
    const chartTypeKey = chartTypeLabelKeys[detail.value];

    if (detail.field === "chart_type" && chartTypeKey) {
        return t.value(chartTypeKey);
    }

    if (detail.field === "cardinality" && cardinalities.includes(detail.value)) {
        return t.value(`graph.ontology.cardinality.${detail.value}`);
    }

    if (detail.field === "assignee_id" && detail.value.toLowerCase() === "none") {
        return t.value("agents.approval.unassign");
    }

    // The server sends an empty list of people as "none", such as a meeting
    // whose invitees are all removed.
    if (detail.field.endsWith("_ids") && detail.value === "none") {
        return t.value("agents.approval.nobody");
    }

    if (!yesNoFields.includes(detail.field)) {
        return detail.value;
    }

    if (detail.value === "true") {
        return t.value("agents.approval.yes");
    }

    return t.value("agents.approval.no");
}
</script>
