<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div v-if="loaded" class="flex h-full flex-col overflow-hidden">
        <div class="flex flex-1 flex-row justify-center overflow-y-auto p-2">
            <div class="w-full space-y-6 md:w-3/4">
                <div class="border-b border-gray-900/10 pb-6">
                    <div class="flex items-center gap-x-2">
                        <h2 class="text-base font-semibold leading-7 text-gray-900">
                            {{ t("settings.agents.title") }}
                        </h2>
                        <AgentExperimentalBadge />
                    </div>
                    <p class="mt-1 text-sm leading-6 text-gray-600">
                        {{ t("settings.agents.description") }}
                    </p>

                    <EnvManagedNotice v-if="switchLocked" class="mt-4" />

                    <BaseCheckbox
                        v-model="settings.new.enabled"
                        class="mt-6"
                        :label="t('settings.agents.enable')"
                        :description="t('settings.agents.enable_description')"
                        :disabled="switchLocked"
                    />
                </div>

                <div class="border-b border-gray-900/10 pb-6">
                    <h3 class="text-sm font-semibold leading-6 text-gray-900">
                        {{ t("settings.agents.access") }}
                    </h3>
                    <p class="mt-1 text-sm text-gray-600">
                        {{ t("settings.agents.access_description") }}
                    </p>

                    <EnvManagedNotice v-if="accessLocked" class="mt-4" />

                    <fieldset class="mt-4">
                        <legend class="text-sm font-medium leading-6 text-gray-900">
                            {{ t("settings.agents.use_access") }}
                        </legend>
                        <div class="mt-2 space-y-2">
                            <div
                                v-for="option in useAccessOptions"
                                :key="option.value"
                                class="flex items-center gap-x-3"
                            >
                                <input
                                    :id="`agents-use-${option.value}`"
                                    v-model="settings.new.use_access"
                                    :value="option.value"
                                    name="agents-use-access"
                                    type="radio"
                                    :disabled="accessLocked"
                                    :class="radioClass"
                                />
                                <label
                                    :for="`agents-use-${option.value}`"
                                    class="cursor-pointer text-sm leading-6 text-gray-900"
                                >
                                    {{ t(option.labelKey) }}
                                </label>
                            </div>
                        </div>

                        <div v-if="settings.new.use_access === agentAccess.Selected" class="mt-3">
                            <UserPicker
                                v-if="!accessLocked"
                                v-model="settings.new.allowed_users"
                                :autofocus="false"
                                :placeholder="t('settings.agents.allowed_users_placeholder')"
                            />
                            <p v-else class="text-sm text-gray-600">
                                {{ allowedUserNames }}
                            </p>
                        </div>
                    </fieldset>

                    <fieldset class="mt-6">
                        <legend class="text-sm font-medium leading-6 text-gray-900">
                            {{ t("settings.agents.create_access") }}
                        </legend>
                        <p class="text-sm text-gray-500">
                            {{ t("settings.agents.create_access_description") }}
                        </p>
                        <div class="mt-2 space-y-2">
                            <div
                                v-for="option in createAccessOptions"
                                :key="option.value"
                                class="flex items-center gap-x-3"
                            >
                                <input
                                    :id="`agents-create-${option.value}`"
                                    v-model="settings.new.create_access"
                                    :value="option.value"
                                    name="agents-create-access"
                                    type="radio"
                                    :disabled="accessLocked"
                                    :class="radioClass"
                                />
                                <label
                                    :for="`agents-create-${option.value}`"
                                    class="cursor-pointer text-sm leading-6 text-gray-900"
                                >
                                    {{ t(option.labelKey) }}
                                </label>
                            </div>
                        </div>
                    </fieldset>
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
                            :is-disabled="providersLocked"
                            @click="openProviderDialog(-1)"
                        >
                            {{ t("settings.agents.add_provider") }}
                        </BaseButton>
                    </div>

                    <EnvManagedNotice v-if="providersLocked" class="mt-4" />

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
                                <BaseButton
                                    variant="ghost"
                                    :prepend-icon="PencilSquareIcon"
                                    :is-disabled="providersLocked"
                                    :title="t('common.button.edit')"
                                    :aria-label="t('common.button.edit')"
                                    @click="openProviderDialog(index)"
                                />
                                <BaseButton
                                    variant="ghost"
                                    color="text-gray-400 hover:bg-gray-100 hover:text-red-600"
                                    :prepend-icon="TrashIcon"
                                    :is-disabled="providersLocked"
                                    :title="t('common.button.remove')"
                                    :aria-label="t('common.button.remove')"
                                    @click="removeProvider(index)"
                                />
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

                    <EnvManagedNotice v-if="limitsLocked" class="mt-4" />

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
                                :disabled="limitsLocked"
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
            <BaseButton :is-disabled="!changed || allLocked" :is-loading="saving" @click="save">
                {{ t("common.button.save") }}
            </BaseButton>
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
import BaseCheckbox from "@/components/BaseCheckbox.vue";
import EnvManagedNotice from "@/components/Settings/EnvManagedNotice.vue";
import AgentProviderDialog from "@/components/Settings/AgentProviderDialog.vue";
import UserPicker from "@/components/UserPicker.vue";
import AgentExperimentalBadge from "@/components/Agents/AgentExperimentalBadge.vue";
import { t } from "@/i18n";
import { useAlertStore } from "@/store/alerts";
import { useSettingsStore } from "@/store/settings";
import { extractErrorMessage } from "@/utils/errors";
import settingsService from "@/services/settingsService";
import configService from "@/services/configService";
import { agentAccess, agentProviderKinds } from "@/constants/agents";

const labelClass = "block text-sm font-medium leading-6 text-gray-900";
const inputClass =
    "mt-2 block w-full rounded-md border-0 py-1.5 text-sm text-gray-900 shadow-sm ring-1 ring-inset ring-gray-300 focus:ring-2 focus:ring-inset focus:ring-indigo-600 disabled:cursor-not-allowed disabled:bg-gray-50 disabled:text-gray-500";
const radioClass =
    "h-4 w-4 border-gray-300 text-indigo-600 focus:ring-indigo-600 disabled:cursor-not-allowed disabled:opacity-50";

const useAccessOptions = [
    { value: agentAccess.Admins, labelKey: "settings.agents.use_access_admins" },
    { value: agentAccess.Selected, labelKey: "settings.agents.use_access_selected" },
    { value: agentAccess.Everyone, labelKey: "settings.agents.use_access_everyone" },
];

const createAccessOptions = [
    { value: agentAccess.Admins, labelKey: "settings.agents.create_access_admins" },
    { value: agentAccess.Everyone, labelKey: "settings.agents.create_access_everyone" },
];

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

const switchLocked = computed(() => settings.new.switch_env_locked);
const providersLocked = computed(() => settings.new.providers_env_locked);
const limitsLocked = computed(() => settings.new.limits_env_locked);
const accessLocked = computed(() => settings.new.access_env_locked);

const allLocked = computed(() => {
    return switchLocked.value && providersLocked.value && limitsLocked.value && accessLocked.value;
});

const changed = computed(() => JSON.stringify(settings.old) !== JSON.stringify(settings.new));

const allowedUserNames = computed(() => {
    const names = settings.new.allowed_users.map((user) => `${user.name} ${user.lastname}`);

    return names.join(", ");
});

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

// The admin's own navigation follows the saved settings without a reload.
async function refreshClientConfig() {
    const response = await configService.config();

    settingsStore.setConfig(response.data);
}

async function load() {
    const response = await settingsService.getAgentSettings();

    settings.old = copy(response.data);
    settings.new = copy(response.data);
}

async function save() {
    saving.value = true;

    const allowedUserIds = settings.new.allowed_users.map((user) => user.id);
    const payload = { ...settings.new, allowed_user_ids: allowedUserIds };

    try {
        await settingsService.updateAgentSettings(payload);
    } catch (error) {
        alertStore.showError(extractErrorMessage(error));
        saving.value = false;

        return;
    }

    settings.old = copy(settings.new);
    alertStore.showSuccess(t.value("common.success.settings_updated"));

    try {
        await refreshClientConfig();
        await load();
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
