<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div class="flex h-full min-h-0 flex-col">
        <header class="h-14 shrink-0 border-b border-gray-200 bg-white">
            <AgentHeader
                :title="t('agents.navigation.new_thread')"
                :agent-name="selectedAgentName"
            />
        </header>

        <div class="min-h-0 flex-1 overflow-y-auto bg-white">
            <div class="flex min-h-full flex-col justify-end">
                <AgentConversationStart :agent-name="selectedAgentName">
                    <div
                        v-if="usableAgents.length"
                        class="mt-6 flex w-full max-w-sm items-end gap-x-2"
                    >
                        <BaseSelect
                            v-model="selectedAgentId"
                            class="flex-1 text-left"
                            :label="t('agents.new_thread.agent')"
                            :options="agentOptions"
                        />
                        <BaseButton
                            v-if="canCreateAgents"
                            variant="secondary"
                            class="shrink-0"
                            :prepend-icon="PlusIcon"
                            :title="t('agents.new_thread.create_agent')"
                            :aria-label="t('agents.new_thread.create_agent')"
                            @click="editDialogOpen = true"
                        />
                    </div>

                    <p v-else-if="!canCreateAgents" class="mt-2 max-w-sm text-sm text-gray-500">
                        {{ t("agents.new_thread.no_agents_available") }}
                    </p>

                    <template v-else>
                        <p class="mt-2 max-w-sm text-sm text-gray-500">
                            {{ t("agents.new_thread.no_agents") }}
                        </p>
                        <BaseButton
                            class="mt-6"
                            :prepend-icon="PlusIcon"
                            @click="editDialogOpen = true"
                        >
                            {{ t("agents.new_thread.create_agent") }}
                        </BaseButton>
                    </template>
                </AgentConversationStart>
            </div>
        </div>

        <div class="shrink-0 border-t border-gray-200 bg-white">
            <div class="px-4 pb-4 pt-2">
                <AgentComposer
                    ref="composer"
                    :placeholder="t('agents.composer.placeholder', { agent: selectedAgentName })"
                    :model="selectedAgentModel"
                    :disabled="starting || !selectedAgentId"
                    autofocus
                    @send="startThread"
                />
            </div>
        </div>

        <AgentEditDialog
            :open="editDialogOpen"
            @saved="selectNewAgent"
            @close="editDialogOpen = false"
        />
    </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { storeToRefs } from "pinia";
import { PlusIcon } from "@heroicons/vue/24/outline";
import BaseButton from "@/components/BaseButton.vue";
import BaseSelect from "@/components/BaseSelect.vue";
import AgentHeader from "@/components/Agents/AgentHeader.vue";
import AgentConversationStart from "@/components/Agents/AgentConversationStart.vue";
import AgentComposer from "@/components/Agents/AgentComposer.vue";
import AgentEditDialog from "@/components/Agents/AgentEditDialog.vue";
import { t } from "@/i18n";
import { agentModelLabel } from "@/utils/agents";
import { useAgentsStore } from "@/store/agents";
import { useSettingsStore } from "@/store/settings";

const route = useRoute();
const router = useRouter();
const agentsStore = useAgentsStore();
const { agents } = storeToRefs(agentsStore);
const { canCreateAgents } = storeToRefs(useSettingsStore());

const selectedAgentId = ref("");
const starting = ref(false);
const editDialogOpen = ref(false);
const composer = ref(null);

// An agent whose model the admin removed cannot reply, so it is not offered.
const usableAgents = computed(() => {
    return agents.value.filter((agent) => agent.available !== false);
});

const agentOptions = computed(() => {
    return usableAgents.value.map((agent) => {
        let label = agent.name;

        if (agent.is_system) {
            label = `${agent.name} (${t.value("agents.badge.system")})`;
        }

        return { value: agent.id, label };
    });
});

const selectedAgentName = computed(() => {
    const agent = agentsStore.agentById(selectedAgentId.value);

    return agent?.name || "";
});

const selectedAgentModel = computed(() => {
    const agent = agentsStore.agentById(selectedAgentId.value);

    return agentModelLabel(agent);
});

async function startThread(text) {
    if (!selectedAgentId.value) {
        return;
    }

    starting.value = true;

    const thread = await agentsStore.startThread(selectedAgentId.value, text);

    starting.value = false;

    if (!thread) {
        composer.value?.restore(text);

        return;
    }

    router.push({ name: "chat-agents", params: { threadId: thread.id } });
}

function selectNewAgent(agent) {
    editDialogOpen.value = false;
    selectedAgentId.value = agent.id;
}

watch(
    usableAgents,
    (list) => {
        if (selectedAgentId.value || !list.length) {
            return;
        }

        const requested = list.find((agent) => agent.id === route.query.agent);

        selectedAgentId.value = requested?.id || list[0].id;
    },
    { immediate: true },
);

onMounted(() => {
    agentsStore.closeThread();
    agentsStore.loadAgents();
});

onUnmounted(() => {
    agentsStore.cancelPendingStart();
});
</script>
