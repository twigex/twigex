<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <FormDialog
        :open="open"
        :title="t('agents.form.new_title')"
        :confirm-label="t('common.button.create')"
        :confirm-disabled="!canSave"
        :loading="saving"
        width="sm:max-w-xl"
        @confirm="save"
        @close="emit('close')"
    >
        <div class="flex flex-col gap-y-5">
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

            <BaseCheckbox
                v-if="isAdmin"
                v-model="form.isSystem"
                :label="t('agents.form.is_system')"
            />
        </div>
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

const props = defineProps({
    open: {
        type: Boolean,
        default: false,
    },
});

const emit = defineEmits(["saved", "close"]);

const agentsStore = useAgentsStore();
const userStore = useUserStore();
const { providerChoices } = storeToRefs(agentsStore);

const labelClass = "block text-sm font-medium leading-6 text-gray-900";
const inputClass =
    "mt-2 block w-full rounded-md border-0 py-1.5 text-sm text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-indigo-600";

const form = ref(emptyForm());
const saving = ref(false);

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

const canSave = computed(() => {
    return form.value.name.trim() !== "" && form.value.modelChoice !== "";
});

function emptyForm() {
    return {
        name: "",
        instructions: "",
        modelChoice: "",
        isSystem: false,
    };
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
        tool_overrides: {},
        is_system: form.value.isSystem,
    };

    saving.value = true;
    const agent = await agentsStore.createAgent(input);

    saving.value = false;

    if (agent) {
        emit("saved", agent);
    }
}

watch(
    () => props.open,
    async (isOpen) => {
        if (!isOpen) {
            return;
        }

        form.value = emptyForm();
        await agentsStore.loadProviderChoices();

        if (modelOptions.value.length) {
            form.value.modelChoice = modelOptions.value[0].value;
        }
    },
);
</script>
