<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <FormDialog
        :open="open"
        :title="
            editing
                ? t('settings.agents.provider.edit_title')
                : t('settings.agents.provider.new_title')
        "
        :confirm-label="editing ? t('common.button.save') : t('common.button.add')"
        :confirm-disabled="!canSave"
        width="sm:max-w-xl"
        @confirm="save"
        @close="emit('close')"
    >
        <div class="grid grid-cols-1 gap-x-4 gap-y-5 sm:grid-cols-2">
            <div>
                <label for="provider-name" :class="labelClass">
                    {{ t("settings.agents.provider.name") }}
                </label>
                <input id="provider-name" v-model="form.name" type="text" :class="inputClass" />
            </div>

            <BaseSelect
                v-model="form.kind"
                :label="t('settings.agents.provider.kind')"
                :options="kindOptions"
            />

            <div class="sm:col-span-2">
                <label for="provider-base-url" :class="labelClass">
                    {{ t("settings.agents.provider.base_url") }}
                </label>
                <input
                    id="provider-base-url"
                    v-model="form.baseURL"
                    type="url"
                    :placeholder="baseURLPlaceholder"
                    :class="inputClass"
                />
                <p class="mt-1 text-xs text-gray-500">{{ baseURLHelp }}</p>
            </div>

            <div class="sm:col-span-2">
                <label for="provider-api-key" :class="labelClass">
                    {{ t("settings.agents.provider.api_key") }}
                </label>
                <input
                    id="provider-api-key"
                    v-model="form.apiKey"
                    type="password"
                    autocomplete="new-password"
                    :class="inputClass"
                />
                <p class="mt-1 text-xs text-gray-500">
                    {{ t("settings.agents.provider.api_key_help") }}
                </p>
            </div>

            <div class="sm:col-span-2">
                <div class="flex items-center justify-between gap-x-4">
                    <label for="provider-models" :class="labelClass">
                        {{ t("settings.agents.provider.models") }}
                    </label>
                    <BaseButton
                        variant="secondary"
                        size="small"
                        :is-loading="loadingModels"
                        :is-disabled="!canLoadModels"
                        @click="loadModels"
                    >
                        {{ t("settings.agents.provider.load_models") }}
                    </BaseButton>
                </div>

                <p v-if="loadError" class="mt-2 text-sm text-red-600" role="alert">
                    {{ loadError }}
                </p>

                <div
                    v-if="availableModels.length"
                    class="mt-2 rounded-md ring-1 ring-inset ring-gray-300"
                >
                    <input
                        v-model="modelSearch"
                        type="search"
                        :placeholder="
                            t('settings.agents.provider.search_models', {
                                count: availableModels.length,
                            })
                        "
                        :aria-label="
                            t('settings.agents.provider.search_models', {
                                count: availableModels.length,
                            })
                        "
                        class="block w-full rounded-t-md border-0 border-b border-gray-200 py-1.5 text-sm text-gray-900 placeholder:text-gray-400 focus:ring-0"
                    />
                    <ul role="list" class="max-h-48 overflow-y-auto py-1">
                        <li v-for="modelName in shownModels" :key="modelName">
                            <label
                                class="flex cursor-pointer items-center gap-x-2 px-3 py-1 text-sm text-gray-900 hover:bg-gray-50"
                            >
                                <input
                                    type="checkbox"
                                    :checked="modelList.includes(modelName)"
                                    class="h-4 w-4 rounded border-gray-300 text-indigo-600 focus:ring-indigo-600"
                                    @change="toggleModel(modelName)"
                                />
                                <span class="truncate font-mono">{{ modelName }}</span>
                            </label>
                        </li>
                        <li v-if="!shownModels.length" class="px-3 py-2 text-sm text-gray-500">
                            {{ t("settings.agents.provider.no_models_found") }}
                        </li>
                    </ul>
                </div>

                <textarea
                    id="provider-models"
                    v-model="form.models"
                    rows="4"
                    :placeholder="t('settings.agents.provider.models_placeholder')"
                    :class="[inputClass, 'font-mono']"
                ></textarea>
                <p class="mt-1 text-xs text-gray-500">
                    {{ t("settings.agents.provider.models_help") }}
                </p>
            </div>
        </div>
    </FormDialog>
</template>

<script setup>
import { computed, ref, watch } from "vue";
import FormDialog from "@/components/FormDialog.vue";
import BaseSelect from "@/components/BaseSelect.vue";
import BaseButton from "@/components/BaseButton.vue";
import { t } from "@/i18n";
import { agentProviderKinds } from "@/constants/agents";
import settingsService from "@/services/settingsService";
import { extractErrorMessage } from "@/utils/errors";

const props = defineProps({
    open: {
        type: Boolean,
        default: false,
    },
    provider: {
        type: Object,
        default: null,
    },
});

const emit = defineEmits(["save", "close"]);

const labelClass = "block text-sm font-medium leading-6 text-gray-900";
const inputClass =
    "mt-2 block w-full rounded-md border-0 py-1.5 text-sm text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-indigo-600";

const defaultBaseURLs = {
    [agentProviderKinds.OpenRouter]: "https://openrouter.ai/api/v1",
    [agentProviderKinds.OpenAI]: "https://api.openai.com/v1",
    [agentProviderKinds.OpenAICompatible]: "http://localhost:11434/v1",
    [agentProviderKinds.Anthropic]: "https://api.anthropic.com/",
};

const form = ref(emptyForm());
const availableModels = ref([]);
const modelSearch = ref("");
const loadingModels = ref(false);
const loadError = ref("");

const editing = computed(() => props.provider !== null);

const kindOptions = computed(() => {
    return [
        { value: agentProviderKinds.OpenRouter, label: t.value("settings.agents.kind.openrouter") },
        { value: agentProviderKinds.OpenAI, label: t.value("settings.agents.kind.openai") },
        { value: agentProviderKinds.Anthropic, label: t.value("settings.agents.kind.anthropic") },
        {
            value: agentProviderKinds.OpenAICompatible,
            label: t.value("settings.agents.kind.openai_compatible"),
        },
    ];
});

const needsBaseURL = computed(() => form.value.kind === agentProviderKinds.OpenAICompatible);

const baseURLPlaceholder = computed(() => defaultBaseURLs[form.value.kind] || "");

const baseURLHelp = computed(() => {
    if (needsBaseURL.value) {
        return t.value("settings.agents.provider.base_url_required");
    }

    return t.value("settings.agents.provider.base_url_optional");
});

const modelList = computed(() => {
    const lines = form.value.models.split("\n");
    const models = [];

    for (const line of lines) {
        const modelName = line.trim();

        if (modelName && !models.includes(modelName)) {
            models.push(modelName);
        }
    }

    return models;
});

const canLoadModels = computed(() => {
    if (needsBaseURL.value) {
        return form.value.baseURL.trim() !== "";
    }

    return true;
});

const shownModels = computed(() => {
    const search = modelSearch.value.trim().toLowerCase();

    if (!search) {
        return availableModels.value;
    }

    return availableModels.value.filter((modelName) => {
        return modelName.toLowerCase().includes(search);
    });
});

const canSave = computed(() => {
    if (form.value.name.trim() === "" || modelList.value.length === 0) {
        return false;
    }

    if (needsBaseURL.value && form.value.baseURL.trim() === "") {
        return false;
    }

    return true;
});

function emptyForm() {
    return {
        name: "",
        kind: agentProviderKinds.OpenRouter,
        baseURL: "",
        apiKey: "",
        models: "",
    };
}

function formFromProvider(provider) {
    return {
        name: provider.name,
        kind: provider.kind,
        baseURL: provider.base_url,
        apiKey: provider.api_key,
        models: provider.models.join("\n"),
    };
}

async function loadModels() {
    loadingModels.value = true;
    loadError.value = "";

    const provider = {
        id: props.provider?.id || "",
        kind: form.value.kind,
        base_url: form.value.baseURL.trim(),
        api_key: form.value.apiKey,
    };

    try {
        const response = await settingsService.listAgentProviderModels(provider);

        availableModels.value = response.data.models;
        modelSearch.value = "";
    } catch (error) {
        availableModels.value = [];
        loadError.value = extractErrorMessage(error);
    } finally {
        loadingModels.value = false;
    }
}

function toggleModel(modelName) {
    let models = [...modelList.value];

    if (models.includes(modelName)) {
        models = models.filter((name) => name !== modelName);
    } else {
        models.push(modelName);
    }

    form.value.models = models.join("\n");
}

function save() {
    const provider = {
        id: props.provider?.id || "",
        name: form.value.name.trim(),
        kind: form.value.kind,
        base_url: form.value.baseURL.trim(),
        api_key: form.value.apiKey,
        models: modelList.value,
    };

    emit("save", provider);
}

watch(
    () => props.open,
    (isOpen) => {
        if (!isOpen) {
            return;
        }

        if (props.provider) {
            form.value = formFromProvider(props.provider);
        } else {
            form.value = emptyForm();
        }

        availableModels.value = [];
        modelSearch.value = "";
        loadError.value = "";
    },
);
</script>
