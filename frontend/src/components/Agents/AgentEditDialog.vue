<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <FormDialog
        :open="open"
        :title="agent ? t('agents.form.edit_title') : t('agents.form.new_title')"
        :confirm-label="agent ? t('common.button.save') : t('common.button.create')"
        :confirm-disabled="!canSave"
        :loading="saving"
        width="sm:max-w-2xl"
        scrollable
        @confirm="save"
        @close="emit('close')"
    >
        <fieldset class="flex flex-col gap-y-5" :disabled="loadingChoices">
            <div>
                <label for="agent-name" :class="labelClass">{{ t("agents.form.name") }}</label>
                <input id="agent-name" v-model="form.name" type="text" :class="inputClass" />
            </div>

            <div>
                <label for="agent-instructions" :class="labelClass">
                    {{ t("agents.form.instructions") }}
                </label>
                <textarea
                    id="agent-instructions"
                    v-model="form.instructions"
                    rows="5"
                    :class="inputClass"
                ></textarea>
                <p class="mt-1 text-xs text-gray-500">{{ t("agents.form.instructions_help") }}</p>
            </div>

            <BaseSelect
                v-if="modelOptions.length"
                v-model="form.modelChoice"
                :label="t('agents.form.model')"
                :options="modelOptions"
            />
            <p v-else class="text-sm text-gray-500">{{ t("agents.form.no_models") }}</p>
            <p
                v-if="modelUnavailable"
                class="-mt-3 rounded-md bg-amber-50 px-3 py-2 text-xs text-amber-800"
            >
                {{ t("agents.form.model_unavailable", { model: agent.model }) }}
            </p>

            <fieldset v-if="readTools.length">
                <legend :class="labelClass">{{ t("agents.form.read_tools") }}</legend>
                <p class="mt-1 text-xs text-gray-500">{{ t("agents.form.tools_help") }}</p>
                <div class="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <BaseCheckbox
                        v-for="tool in readTools"
                        :key="tool.name"
                        v-model="form.toolStates[tool.name]"
                        :label="agentToolLabel(tool.name)"
                    />
                </div>
            </fieldset>

            <fieldset v-if="writeTools.length">
                <legend :class="labelClass">{{ t("agents.form.write_tools") }}</legend>
                <p class="mt-1 rounded-md bg-amber-50 px-3 py-2 text-xs text-amber-800">
                    {{ t("agents.form.write_tools_help") }}
                </p>
                <div class="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-2">
                    <BaseCheckbox
                        v-for="tool in writeTools"
                        :key="tool.name"
                        v-model="form.toolStates[tool.name]"
                        :label="agentToolLabel(tool.name)"
                    />
                </div>
            </fieldset>

            <BaseCheckbox
                v-if="isAdmin"
                v-model="form.isSystem"
                :label="t('agents.form.is_system')"
            />

            <fieldset v-if="isAdmin">
                <legend :class="labelClass">{{ t("agents.form.limits") }}</legend>
                <p class="mt-1 text-xs text-gray-500">{{ t("agents.form.limits_help") }}</p>
                <div class="mt-3 grid grid-cols-1 gap-3 sm:grid-cols-3">
                    <div v-for="limit in limitFields" :key="limit.key">
                        <label
                            :for="`agent-limit-${limit.key}`"
                            class="block text-xs text-gray-700"
                        >
                            {{ t(limit.label) }}
                        </label>
                        <input
                            :id="`agent-limit-${limit.key}`"
                            v-model="form.limits[limit.key]"
                            type="number"
                            min="1"
                            :placeholder="t('agents.form.limit_for_all')"
                            :class="inputClass"
                        />
                    </div>
                </div>
            </fieldset>
        </fieldset>
    </FormDialog>
</template>

<script setup>
import { computed, ref, watch } from "vue";
import { storeToRefs } from "pinia";
import FormDialog from "@/components/FormDialog.vue";
import BaseSelect from "@/components/BaseSelect.vue";
import BaseCheckbox from "@/components/BaseCheckbox.vue";
import { t } from "@/i18n";
import { useAgentsStore } from "@/store/agents";
import { useUserStore } from "@/store/user";
import { systemRoles } from "@/constants/system";
import { useAgentToolLabels } from "@/composables/agents/useAgentToolLabels";

const props = defineProps({
    open: {
        type: Boolean,
        default: false,
    },
    agent: {
        type: Object,
        default: null,
    },
});

const emit = defineEmits(["saved", "close"]);

const agentsStore = useAgentsStore();
const userStore = useUserStore();
const { agentToolLabel } = useAgentToolLabels();
const { providerChoices, toolChoices } = storeToRefs(agentsStore);

const labelClass = "block text-sm font-medium leading-6 text-gray-900";
const inputClass =
    "mt-2 block w-full rounded-md border-0 py-1.5 text-sm text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-indigo-600";

const limitFields = [
    { key: "max_steps", label: "agents.form.limit_steps" },
    { key: "max_tokens", label: "agents.form.limit_tokens" },
    { key: "timeout_seconds", label: "agents.form.limit_seconds" },
];

const form = ref(emptyForm());
const saving = ref(false);
const loadingChoices = ref(false);
const modelUnavailable = ref(false);

const isAdmin = computed(() => userStore.user?.role === systemRoles.Admin);

const modelOptions = computed(() => {
    const options = [];

    for (const provider of providerChoices.value) {
        for (const modelName of provider.models) {
            options.push({
                value: modelChoiceValue(provider.id, modelName),
                label: `${provider.name} · ${modelName}`,
            });
        }
    }

    return options;
});

const readTools = computed(() => {
    return toolChoices.value.filter((tool) => !tool.changes_data);
});

const writeTools = computed(() => {
    return toolChoices.value.filter((tool) => tool.changes_data);
});

const canSave = computed(() => {
    return !loadingChoices.value && form.value.name.trim() !== "" && form.value.modelChoice !== "";
});

function emptyForm() {
    return {
        name: "",
        instructions: "",
        modelChoice: "",
        toolStates: {},
        isSystem: false,
        limits: limitsForm(null),
    };
}

function limitsForm(limits) {
    const values = {};

    for (const limit of limitFields) {
        const value = limits?.[limit.key] || 0;

        values[limit.key] = value > 0 ? value : "";
    }

    return values;
}

function limitsInput() {
    const values = {};

    for (const limit of limitFields) {
        values[limit.key] = Math.trunc(Number(form.value.limits[limit.key])) || 0;
    }

    return values;
}

function toolStatesFor(agent) {
    const states = {};
    const overrides = agent?.tool_overrides || {};

    for (const tool of toolChoices.value) {
        states[tool.name] = overrides[tool.name] ?? tool.on_by_default;
    }

    return states;
}

function formFor(agent) {
    if (!agent) {
        const newForm = emptyForm();

        if (modelOptions.value.length) {
            newForm.modelChoice = modelOptions.value[0].value;
        }

        return newForm;
    }

    const modelChoice = modelChoiceValue(agent.provider_id, agent.model);
    const modelOffered = modelOptions.value.some((option) => option.value === modelChoice);

    return {
        name: agent.name,
        instructions: agent.instructions || "",
        modelChoice: modelOffered ? modelChoice : "",
        toolStates: {},
        isSystem: agent.is_system,
        limits: limitsForm(agent.limits),
    };
}

function toolOverrides() {
    const overrides = {};

    for (const tool of toolChoices.value) {
        const enabled = form.value.toolStates[tool.name];

        if (enabled !== tool.on_by_default) {
            overrides[tool.name] = enabled;
        }
    }

    return overrides;
}

function modelChoiceValue(providerId, modelName) {
    return JSON.stringify([providerId, modelName]);
}

async function save() {
    const [providerId, modelName] = JSON.parse(form.value.modelChoice);

    const input = {
        name: form.value.name.trim(),
        instructions: form.value.instructions.trim(),
        provider_id: providerId,
        model: modelName,
        tool_overrides: toolOverrides(),
        is_system: form.value.isSystem,
        limits: limitsInput(),
    };

    saving.value = true;

    let saved;

    if (props.agent) {
        saved = await agentsStore.updateAgent(props.agent.id, input);
    } else {
        saved = await agentsStore.createAgent(input);
    }

    saving.value = false;

    if (saved) {
        emit("saved", saved);
    }
}

watch(
    () => props.open,
    async (isOpen) => {
        if (!isOpen) {
            return;
        }

        form.value = emptyForm();
        modelUnavailable.value = false;

        // The form is filled once the choices are in, so nothing typed before
        // is lost.
        loadingChoices.value = true;

        await agentsStore.loadProviderChoices();
        await agentsStore.loadToolChoices();

        loadingChoices.value = false;

        form.value = formFor(props.agent);
        form.value.toolStates = toolStatesFor(props.agent);
        modelUnavailable.value = Boolean(props.agent) && form.value.modelChoice === "";
    },
);
</script>
