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
                    <div v-if="agents.length" class="mt-6 flex w-full max-w-sm items-end gap-x-2">
                        <BaseSelect
                            v-model="selectedAgentId"
                            class="flex-1 text-left"
                            :label="t('agents.new_thread.agent')"
                            :options="agentOptions"
                        />
                        <button
                            type="button"
                            :title="t('agents.new_thread.create_agent')"
                            :aria-label="t('agents.new_thread.create_agent')"
                            class="flex size-9 shrink-0 items-center justify-center rounded-md text-gray-400 ring-1 ring-inset ring-gray-300 hover:bg-gray-50 hover:text-indigo-600"
                            @click="editDialogOpen = true"
                        >
                            <PlusIcon class="size-5" aria-hidden="true" />
                        </button>
                    </div>

                    <template v-else>
                        <p class="mt-2 max-w-sm text-sm text-gray-500">
                            {{ t("agents.new_thread.no_agents") }}
                        </p>
                        <button
                            type="button"
                            class="mt-6 inline-flex items-center gap-x-1.5 rounded-md bg-indigo-600 px-4 py-2 text-sm font-semibold text-white shadow-sm transition-colors hover:bg-indigo-500 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-indigo-600"
                            @click="editDialogOpen = true"
                        >
                            <PlusIcon class="-ml-0.5 size-5" aria-hidden="true" />
                            {{ t("agents.new_thread.create_agent") }}
                        </button>
                    </template>
                </AgentConversationStart>
            </div>
        </div>

        <div class="shrink-0 border-t border-gray-200 bg-white">
            <div class="px-4 pb-4 pt-2">
                <AgentComposer
                    :placeholder="t('agents.composer.placeholder', { agent: selectedAgentName })"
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
import { computed, onMounted, ref, watch } from "vue";
import { useRouter } from "vue-router";
import { storeToRefs } from "pinia";
import { PlusIcon } from "@heroicons/vue/24/outline";
import BaseSelect from "@/components/BaseSelect.vue";
import AgentHeader from "@/components/Agents/AgentHeader.vue";
import AgentConversationStart from "@/components/Agents/AgentConversationStart.vue";
import AgentComposer from "@/components/Agents/AgentComposer.vue";
import AgentEditDialog from "@/components/Agents/AgentEditDialog.vue";
import { t } from "@/i18n";
import { useAgentsStore } from "@/store/agents";

const router = useRouter();
const agentsStore = useAgentsStore();
const { agents } = storeToRefs(agentsStore);

const selectedAgentId = ref("");
const starting = ref(false);
const editDialogOpen = ref(false);

const agentOptions = computed(() => {
    return agents.value.map((agent) => {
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

async function startThread(text) {
    if (!selectedAgentId.value) {
        return;
    }

    starting.value = true;

    const thread = await agentsStore.startThread(selectedAgentId.value, text);

    starting.value = false;

    if (thread) {
        router.push({ name: "chat-agents", params: { threadId: thread.id } });
    }
}

function selectNewAgent(agent) {
    editDialogOpen.value = false;
    selectedAgentId.value = agent.id;
}

watch(
    agents,
    (list) => {
        if (!selectedAgentId.value && list.length) {
            selectedAgentId.value = list[0].id;
        }
    },
    { immediate: true },
);

onMounted(() => {
    agentsStore.closeThread();
    agentsStore.loadAgents();
});
</script>
