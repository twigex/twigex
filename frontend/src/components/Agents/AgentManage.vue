<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div class="flex h-full min-h-0 flex-col">
        <header class="h-14 shrink-0 border-b border-gray-200 bg-white">
            <AgentHeader :title="t('agents.manage.title')" />
        </header>

        <div class="min-h-0 flex-1 overflow-y-auto bg-white">
            <div class="mx-auto w-full max-w-3xl px-4 py-6 sm:px-6">
                <div class="sm:flex sm:items-center">
                    <div class="sm:flex-auto">
                        <h2 class="text-base font-semibold text-gray-900">
                            {{ t("agents.manage.title") }}
                        </h2>
                        <p class="mt-1 text-sm text-gray-500">
                            {{ t("agents.manage.description") }}
                        </p>
                    </div>
                    <div v-if="canCreateAgents" class="mt-4 sm:ml-16 sm:mt-0 sm:flex-none">
                        <BaseButton :prepend-icon="PlusIcon" @click="openNewAgent">
                            {{ t("agents.new_thread.create_agent") }}
                        </BaseButton>
                    </div>
                </div>

                <p
                    v-if="agentsLoaded && !agents.length"
                    class="mt-8 rounded-lg border border-dashed border-gray-300 px-6 py-10 text-center text-sm text-gray-500"
                >
                    {{ t("agents.manage.empty") }}
                </p>

                <ul v-else role="list" class="mt-6 divide-y divide-gray-100">
                    <li
                        v-for="agent in agents"
                        :key="agent.id"
                        class="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 py-4"
                    >
                        <div class="flex min-w-0 items-center gap-x-3">
                            <span class="size-9 flex-none">
                                <AgentAvatar />
                            </span>
                            <div class="min-w-0">
                                <div class="flex items-center gap-x-2">
                                    <p
                                        class="truncate text-sm font-semibold leading-6 text-gray-900"
                                    >
                                        {{ agent.name }}
                                    </p>
                                    <span
                                        v-if="agent.is_system"
                                        class="inline-flex flex-none items-center rounded-md bg-indigo-50 px-1.5 py-0.5 text-xs font-medium text-indigo-700 ring-1 ring-inset ring-indigo-700/10"
                                    >
                                        {{ t("agents.manage.system") }}
                                    </span>
                                    <span
                                        v-if="agent.available === false"
                                        class="inline-flex flex-none items-center rounded-md bg-amber-50 px-1.5 py-0.5 text-xs font-medium text-amber-800 ring-1 ring-inset ring-amber-600/20"
                                        :title="t('agents.manage.unavailable_help')"
                                    >
                                        {{ t("agents.manage.unavailable") }}
                                    </span>
                                </div>
                                <p
                                    class="mt-0.5 flex flex-wrap items-center gap-x-2 text-xs leading-5 text-gray-500"
                                >
                                    <span class="truncate">{{ agentModelLabel(agent) }}</span>
                                    <svg
                                        viewBox="0 0 2 2"
                                        class="size-0.5 fill-current"
                                        aria-hidden="true"
                                    >
                                        <circle cx="1" cy="1" r="1" />
                                    </svg>
                                    <span>{{ toolCountLabel(agent) }}</span>
                                </p>
                            </div>
                        </div>

                        <div class="flex flex-none items-center gap-x-2">
                            <BaseButton
                                v-if="agent.available !== false"
                                variant="secondary"
                                size="small"
                                @click="startChat(agent)"
                            >
                                {{ t("agents.manage.chat") }}
                            </BaseButton>
                            <template v-if="canEdit(agent)">
                                <BaseButton
                                    variant="secondary"
                                    size="small"
                                    @click="openEdit(agent)"
                                >
                                    {{ t("common.button.edit") }}
                                </BaseButton>
                                <BaseButton
                                    variant="ghost"
                                    color="text-gray-400 hover:bg-gray-100 hover:text-red-600"
                                    :prepend-icon="TrashIcon"
                                    :aria-label="t('agents.manage.delete', { agent: agent.name })"
                                    :title="t('agents.manage.delete', { agent: agent.name })"
                                    @click="agentToDelete = agent"
                                />
                            </template>
                        </div>
                    </li>
                </ul>
            </div>
        </div>

        <AgentEditDialog
            :open="editDialogOpen"
            :agent="agentToEdit"
            @saved="editDialogOpen = false"
            @close="editDialogOpen = false"
        />

        <ConfirmDialog
            :open="Boolean(agentToDelete)"
            :title="t('agents.manage.delete_title', { agent: agentToDelete?.name ?? '' })"
            :message="t('agents.manage.delete_message')"
            :confirm-label="t('common.button.delete')"
            @confirm="deleteAgent"
            @close="agentToDelete = null"
        />
    </div>
</template>

<script setup>
import { onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { storeToRefs } from "pinia";
import { PlusIcon, TrashIcon } from "@heroicons/vue/20/solid";
import BaseButton from "@/components/BaseButton.vue";
import ConfirmDialog from "@/components/ConfirmDialog.vue";
import AgentAvatar from "@/components/Agents/AgentAvatar.vue";
import AgentHeader from "@/components/Agents/AgentHeader.vue";
import AgentEditDialog from "@/components/Agents/AgentEditDialog.vue";
import { t } from "@/i18n";
import { useAgentsStore } from "@/store/agents";
import { agentModelLabel } from "@/utils/agents";
import { useUserStore } from "@/store/user";
import { useSettingsStore } from "@/store/settings";
import { systemRoles } from "@/constants/system";

const router = useRouter();
const agentsStore = useAgentsStore();
const userStore = useUserStore();
const { agents, agentsLoaded, toolChoices } = storeToRefs(agentsStore);
const { canCreateAgents } = storeToRefs(useSettingsStore());

const editDialogOpen = ref(false);
const agentToEdit = ref(null);
const agentToDelete = ref(null);

function canEdit(agent) {
    const user = userStore.user;

    if (!user) {
        return false;
    }

    if (agent.is_system) {
        return user.role === systemRoles.Admin;
    }

    return canCreateAgents.value && agent.created_by === user.id;
}

function enabledToolCount(agent) {
    const overrides = agent.tool_overrides || {};
    let count = 0;

    for (const tool of toolChoices.value) {
        const enabled = overrides[tool.name] ?? tool.on_by_default;

        if (enabled) {
            count++;
        }
    }

    return count;
}

function toolCountLabel(agent) {
    return t.value("agents.manage.tool_count", { count: enabledToolCount(agent) });
}

function openNewAgent() {
    agentToEdit.value = null;
    editDialogOpen.value = true;
}

function openEdit(agent) {
    agentToEdit.value = agent;
    editDialogOpen.value = true;
}

function startChat(agent) {
    router.push({ name: "chat-agents", query: { agent: agent.id } });
}

async function deleteAgent() {
    const agent = agentToDelete.value;

    agentToDelete.value = null;

    if (agent) {
        await agentsStore.deleteAgent(agent.id);
    }
}

onMounted(() => {
    agentsStore.loadAgents();
    agentsStore.loadProviderChoices();
    agentsStore.loadToolChoices();
});
</script>
