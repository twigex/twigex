<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <span
        class="inline-flex flex-none items-center rounded-md bg-amber-50 px-1.5 py-0.5 text-xs font-medium leading-4 text-amber-700 ring-1 ring-inset ring-amber-600/20"
        :title="t('agents.experimental_hint')"
    >
        {{ t("agents.experimental") }}
    </span>
</template>

<script setup>
import { t } from "@/i18n";
</script>
