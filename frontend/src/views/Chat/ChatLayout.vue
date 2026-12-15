<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <SidebarLayout :title="t('main.sections.chat')">
        <template #sidebar="{ mini }">
            <ChatNavigation :mini="mini" />
        </template>

        <RouterView />
    </SidebarLayout>
</template>

<script setup>
import { RouterView } from "vue-router";
import SidebarLayout from "@/components/Navigation/SidebarLayout.vue";
import ChatNavigation from "@/components/Chat/Navigation/ChatNavigation.vue";
import { t } from "@/i18n/index.js";
</script>
