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
        scrollable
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
                        <li v-for="listedModel in shownModels" :key="listedModel.name">
                            <label
                                class="flex cursor-pointer items-center gap-x-2 px-3 py-1 text-sm text-gray-900 hover:bg-gray-50"
                            >
                                <input
                                    type="checkbox"
                                    :checked="modelList.includes(listedModel.name)"
                                    class="h-4 w-4 rounded border-gray-300 text-indigo-600 focus:ring-indigo-600"
                                    @change="toggleModel(listedModel.name)"
                                />
                                <span class="min-w-0 flex-1 truncate font-mono">{{
                                    listedModel.name
                                }}</span>
                                <span
                                    v-if="listedModel.context_tokens"
                                    class="flex-none text-xs text-gray-500"
                                >
                                    {{
                                        t("settings.agents.provider.model_context", {
                                            count: listedModel.context_tokens.toLocaleString(),
                                        })
                                    }}
                                </span>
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

            <fieldset v-if="modelList.length" class="sm:col-span-2">
                <legend :class="labelClass">
                    {{ t("settings.agents.provider.context_tokens") }}
                </legend>
                <p class="mt-1 text-xs text-gray-500">{{ contextTokensHelp }}</p>

                <div class="mt-2 space-y-2">
                    <div
                        v-for="(modelName, index) in modelList"
                        :key="modelName"
                        class="flex items-center gap-x-3"
                    >
                        <label
                            :for="`provider-context-tokens-${index}`"
                            class="min-w-0 flex-1 truncate font-mono text-sm text-gray-700"
                            :title="modelName"
                        >
                            {{ modelName }}
                        </label>
                        <input
                            :id="`provider-context-tokens-${index}`"
                            v-model="form.modelContextTokens[modelName]"
                            type="number"
                            :min="contextTokensMin"
                            :max="contextTokensMax"
                            step="1"
                            :placeholder="sizePlaceholder(modelName)"
                            :class="sizeInputClass"
                        />
                    </div>
                </div>
            </fieldset>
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

const sizeInputClass =
    "block w-52 flex-none rounded-md border-0 py-1.5 text-sm text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 placeholder:text-gray-400 focus:ring-2 focus:ring-inset focus:ring-indigo-600";

const defaultBaseURLs = {
    [agentProviderKinds.OpenRouter]: "https://openrouter.ai/api/v1",
    [agentProviderKinds.OpenAI]: "https://api.openai.com/v1",
    [agentProviderKinds.OpenAICompatible]: "http://localhost:11434/v1",
    [agentProviderKinds.Anthropic]: "https://api.anthropic.com/",
};

// The same limits and defaults as the server uses.
const contextTokensMin = 2048;
const contextTokensMax = 10000000;
const cloudContextTokens = 128000;
const localContextTokens = 32000;

const form = ref(emptyForm());
const availableModels = ref([]);
const modelsLoaded = ref(false);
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

const defaultContextTokens = computed(() => {
    if (form.value.kind === agentProviderKinds.OpenAICompatible) {
        return localContextTokens;
    }

    return cloudContextTokens;
});

const contextTokensHelp = computed(() => {
    const help = t.value("settings.agents.provider.context_tokens_help", {
        count: defaultContextTokens.value.toLocaleString(),
    });

    if (form.value.kind === agentProviderKinds.OpenAICompatible) {
        return help + " " + t.value("settings.agents.provider.context_tokens_local_help");
    }

    return help;
});

// The sizes set for the listed models. A model left empty is not in it, so
// it uses the size it reports, and a model taken off the list loses its size.
const modelContextTokens = computed(() => {
    const sizes = {};

    for (const modelName of modelList.value) {
        const text = String(form.value.modelContextTokens[modelName] ?? "").trim();

        if (text !== "") {
            sizes[modelName] = Number(text);
        }
    }

    return sizes;
});

const contextTokensValid = computed(() => {
    for (const tokens of Object.values(modelContextTokens.value)) {
        const inRange = tokens >= contextTokensMin && tokens <= contextTokensMax;

        if (!Number.isInteger(tokens) || !inRange) {
            return false;
        }
    }

    return true;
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

    return availableModels.value.filter((listedModel) => {
        return listedModel.name.toLowerCase().includes(search);
    });
});

// The size each loaded model reports, by name. It is known only once the
// models are loaded from the provider.
const reportedSizes = computed(() => {
    const sizes = {};

    for (const listedModel of availableModels.value) {
        if (listedModel.context_tokens) {
            sizes[listedModel.name] = listedModel.context_tokens;
        }
    }

    return sizes;
});

function sizePlaceholder(modelName) {
    if (!modelsLoaded.value) {
        return "";
    }

    const reported = reportedSizes.value[modelName];

    if (reported) {
        return t.value("settings.agents.provider.context_tokens_reported", {
            count: reported.toLocaleString(),
        });
    }

    return t.value("settings.agents.provider.context_tokens_not_reported", {
        count: defaultContextTokens.value.toLocaleString(),
    });
}

const canSave = computed(() => {
    if (form.value.name.trim() === "" || modelList.value.length === 0) {
        return false;
    }

    if (needsBaseURL.value && form.value.baseURL.trim() === "") {
        return false;
    }

    return contextTokensValid.value;
});

function emptyForm() {
    return {
        name: "",
        kind: agentProviderKinds.OpenRouter,
        baseURL: "",
        apiKey: "",
        models: "",
        modelContextTokens: {},
    };
}

function formFromProvider(provider) {
    return {
        name: provider.name,
        kind: provider.kind,
        baseURL: provider.base_url,
        apiKey: provider.api_key,
        models: provider.models.join("\n"),
        modelContextTokens: textSizes(provider.model_context_tokens),
    };
}

function textSizes(sizes) {
    const texts = {};

    for (const [modelName, tokens] of Object.entries(sizes || {})) {
        texts[modelName] = String(tokens);
    }

    return texts;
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
        modelsLoaded.value = true;
        modelSearch.value = "";
    } catch (error) {
        availableModels.value = [];
        modelsLoaded.value = false;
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
        model_context_tokens: modelContextTokens.value,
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
        modelsLoaded.value = false;
        modelSearch.value = "";
        loadError.value = "";
    },
);
</script>
