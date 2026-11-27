<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <SidebarLayout :title="t('main.sections.chat')">
        <template #sidebar="{ mini }">
            <ChatNavigation :mini="mini" />
        </template>

        <div v-if="settingsStore.canUseAgents" class="flex h-full w-full flex-row">
            <div class="flex w-full min-w-0 bg-white">
                <div class="flex h-full min-h-0 w-full flex-col bg-white text-gray-800">
                    <AgentManage v-if="route.name === 'chat-agents-manage'" />
                    <AgentConversation
                        v-else-if="route.params.threadId"
                        :thread-id="route.params.threadId"
                    />
                    <AgentNewThread v-else />
                </div>
            </div>
        </div>

        <ChannelDialogs />
    </SidebarLayout>
</template>

<script setup>
import { watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import SidebarLayout from "@/components/Navigation/SidebarLayout.vue";
import ChatNavigation from "@/components/Chat/Navigation/ChatNavigation.vue";
import ChannelDialogs from "@/components/Chat/Dialogs/ChannelDialogs.vue";
import AgentManage from "@/components/Agents/AgentManage.vue";
import AgentConversation from "@/components/Agents/AgentConversation.vue";
import AgentNewThread from "@/components/Agents/AgentNewThread.vue";
import { t } from "@/i18n";
import { useSettingsStore } from "@/store/settings";

const route = useRoute();
const router = useRouter();
const settingsStore = useSettingsStore();

watch(
    () => [settingsStore.config, settingsStore.canUseAgents],
    ([config, canUseAgents]) => {
        if (config && !canUseAgents) {
            router.replace({ name: "messages" });
        }
    },
    { immediate: true },
);
</script>
