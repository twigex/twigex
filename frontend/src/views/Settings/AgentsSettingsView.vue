<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div v-if="loaded" class="flex h-full flex-col overflow-hidden">
        <div class="flex flex-1 flex-row justify-center overflow-y-auto p-2">
            <div class="w-full space-y-6 md:w-3/4">
                <div class="border-b border-gray-900/10 pb-6">
                    <h2 class="text-base font-semibold leading-7 text-gray-900">
                        {{ t("settings.agents.title") }}
                    </h2>
                    <p class="mt-1 text-sm leading-6 text-gray-600">
                        {{ t("settings.agents.description") }}
                    </p>

                    <EnvManagedNotice v-if="locked" class="mt-4" />

                    <div class="relative mt-6 flex gap-x-3">
                        <div class="flex h-6 items-center">
                            <input
                                id="agents-enable"
                                v-model="settings.new.enabled"
                                type="checkbox"
                                :disabled="locked"
                                class="h-4 w-4 rounded border-gray-300 text-indigo-600 focus:ring-indigo-600 disabled:cursor-not-allowed disabled:opacity-50"
                            />
                        </div>
                        <div class="text-sm leading-6">
                            <label
                                for="agents-enable"
                                class="cursor-pointer font-medium text-gray-900"
                            >
                                {{ t("settings.agents.enable") }}
                            </label>
                            <p class="text-gray-500">
                                {{ t("settings.agents.enable_description") }}
                            </p>
                        </div>
                    </div>
                </div>

                <div class="border-b border-gray-900/10 pb-6">
                    <div class="flex items-start justify-between gap-x-4">
                        <div>
                            <h3 class="text-sm font-semibold leading-6 text-gray-900">
                                {{ t("settings.agents.providers") }}
                            </h3>
                            <p class="mt-1 text-sm text-gray-600">
                                {{ t("settings.agents.providers_description") }}
                            </p>
                        </div>
                        <BaseButton
                            variant="secondary"
                            size="small"
                            :prepend-icon="PlusIcon"
                            :is-disabled="locked"
                            @click="openProviderDialog(-1)"
                        >
                            {{ t("settings.agents.add_provider") }}
                        </BaseButton>
                    </div>

                    <p
                        v-if="!settings.new.providers.length"
                        class="mt-4 rounded-md border border-dashed border-gray-300 px-4 py-6 text-center text-sm text-gray-500"
                    >
                        {{ t("settings.agents.no_providers") }}
                    </p>

                    <ul
                        v-else
                        role="list"
                        class="mt-4 divide-y divide-gray-100 rounded-md border border-gray-200"
                    >
                        <li
                            v-for="(provider, index) in settings.new.providers"
                            :key="provider.id || `new-${index}`"
                            class="flex items-center justify-between gap-x-4 px-4 py-3"
                        >
                            <div class="min-w-0">
                                <p class="truncate text-sm font-medium text-gray-900">
                                    {{ provider.name }}
                                </p>
                                <p class="truncate text-xs text-gray-500">
                                    {{ kindLabel(provider.kind) }} ·
                                    {{ provider.models.join(", ") }}
                                </p>
                            </div>
                            <div class="flex shrink-0 items-center gap-x-1">
                                <button
                                    type="button"
                                    :disabled="locked"
                                    :title="t('common.button.edit')"
                                    :aria-label="t('common.button.edit')"
                                    class="rounded-md p-1.5 text-gray-400 hover:bg-gray-100 hover:text-gray-600 disabled:cursor-not-allowed disabled:opacity-50"
                                    @click="openProviderDialog(index)"
                                >
                                    <PencilSquareIcon class="size-5" aria-hidden="true" />
                                </button>
                                <button
                                    type="button"
                                    :disabled="locked"
                                    :title="t('common.button.remove')"
                                    :aria-label="t('common.button.remove')"
                                    class="rounded-md p-1.5 text-gray-400 hover:bg-gray-100 hover:text-red-600 disabled:cursor-not-allowed disabled:opacity-50"
                                    @click="removeProvider(index)"
                                >
                                    <TrashIcon class="size-5" aria-hidden="true" />
                                </button>
                            </div>
                        </li>
                    </ul>
                </div>

                <div class="pb-6">
                    <h3 class="text-sm font-semibold leading-6 text-gray-900">
                        {{ t("settings.agents.limits") }}
                    </h3>
                    <p class="mt-1 text-sm text-gray-600">
                        {{ t("settings.agents.limits_description") }}
                    </p>

                    <div class="mt-4 grid grid-cols-1 gap-x-6 gap-y-4 sm:grid-cols-3">
                        <div v-for="limit in limitFields" :key="limit.field">
                            <label :for="`agents-${limit.field}`" :class="labelClass">
                                {{ t(limit.labelKey) }}
                            </label>
                            <input
                                :id="`agents-${limit.field}`"
                                v-model.number="settings.new[limit.field]"
                                type="number"
                                :min="limit.min"
                                :max="limit.max"
                                :disabled="locked"
                                :class="inputClass"
                            />
                            <p class="mt-1 text-xs text-gray-500">
                                {{
                                    t("settings.agents.limit_range", {
                                        min: limit.min,
                                        max: limit.max,
                                    })
                                }}
                            </p>
                        </div>
                    </div>
                </div>
            </div>
        </div>

        <div class="flex shrink-0 items-center justify-end gap-x-3 border-t bg-gray-50 px-6 py-4">
            <button
                :disabled="!changed || locked || saving"
                class="rounded-md bg-indigo-600 px-3 py-2 text-sm font-semibold text-white shadow-sm hover:bg-indigo-500 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600 disabled:cursor-not-allowed disabled:opacity-50"
                @click="save"
            >
                {{ t("common.button.save") }}
            </button>
        </div>

        <AgentProviderDialog
            :open="providerDialogOpen"
            :provider="editedProvider"
            @save="saveProvider"
            @close="providerDialogOpen = false"
        />
    </div>
</template>

<script setup>
import { computed, onMounted, reactive, ref } from "vue";
import { PencilSquareIcon, PlusIcon, TrashIcon } from "@heroicons/vue/24/outline";
import BaseButton from "@/components/BaseButton.vue";
import EnvManagedNotice from "@/components/Settings/EnvManagedNotice.vue";
import AgentProviderDialog from "@/components/Settings/AgentProviderDialog.vue";
import { t } from "@/i18n";
import { useAlertStore } from "@/store/alerts";
import { useSettingsStore } from "@/store/settings";
import { extractErrorMessage } from "@/utils/errors";
import settingsService from "@/services/settingsService";
import { agentProviderKinds, agentsFeatureFlag } from "@/constants/agents";

const labelClass = "block text-sm font-medium leading-6 text-gray-900";
const inputClass =
    "mt-2 block w-full rounded-md border-0 py-1.5 text-sm text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 focus:ring-2 focus:ring-inset focus:ring-indigo-600 disabled:cursor-not-allowed disabled:bg-gray-50 disabled:text-gray-500";

const limitFields = [
    {
        field: "max_steps_per_reply",
        labelKey: "settings.agents.max_steps",
        min: 1,
        max: 50,
    },
    {
        field: "max_tokens_per_reply",
        labelKey: "settings.agents.max_tokens",
        min: 1000,
        max: 10000000,
    },
    {
        field: "reply_timeout_seconds",
        labelKey: "settings.agents.timeout",
        min: 10,
        max: 3600,
    },
];

const kindLabelKeys = {
    [agentProviderKinds.OpenRouter]: "settings.agents.kind.openrouter",
    [agentProviderKinds.OpenAI]: "settings.agents.kind.openai",
    [agentProviderKinds.OpenAICompatible]: "settings.agents.kind.openai_compatible",
    [agentProviderKinds.Anthropic]: "settings.agents.kind.anthropic",
};

const alertStore = useAlertStore();
const settingsStore = useSettingsStore();

const loaded = ref(false);
const saving = ref(false);
const settings = reactive({ old: null, new: null });
const providerDialogOpen = ref(false);
const editedIndex = ref(-1);

const locked = computed(() => settings.new.env_locked);

const changed = computed(() => JSON.stringify(settings.old) !== JSON.stringify(settings.new));

const editedProvider = computed(() => {
    if (editedIndex.value < 0) {
        return null;
    }

    return settings.new.providers[editedIndex.value];
});

function kindLabel(kind) {
    const key = kindLabelKeys[kind];

    if (!key) {
        return kind;
    }

    return t.value(key);
}

function copy(value) {
    return JSON.parse(JSON.stringify(value));
}

function openProviderDialog(index) {
    editedIndex.value = index;
    providerDialogOpen.value = true;
}

function saveProvider(provider) {
    if (editedIndex.value < 0) {
        settings.new.providers.push(provider);
    } else {
        settings.new.providers[editedIndex.value] = provider;
    }

    providerDialogOpen.value = false;
}

function removeProvider(index) {
    settings.new.providers.splice(index, 1);
}

function showAgentsInThisBrowser(enabled) {
    const flags = settingsStore.config?.FeatureFlags;

    if (flags) {
        flags[agentsFeatureFlag] = enabled;
    }
}

async function load() {
    const response = await settingsService.getAgentSettings();

    settings.old = copy(response.data);
    settings.new = copy(response.data);
}

async function save() {
    saving.value = true;

    try {
        await settingsService.updateAgentSettings(settings.new);
        showAgentsInThisBrowser(settings.new.enabled);
        await load();
        alertStore.showSuccess(t.value("common.success.settings_updated"));
    } catch (error) {
        alertStore.showError(extractErrorMessage(error));
    } finally {
        saving.value = false;
    }
}

onMounted(async () => {
    try {
        await load();
        loaded.value = true;
    } catch (error) {
        alertStore.showError(extractErrorMessage(error));
    }
});
</script>
