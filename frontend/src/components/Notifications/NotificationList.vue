<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div class="space-y-3 text-left">
        <section v-for="group in groups" :key="group.key">
            <h3 class="px-3 pb-1 text-xs font-semibold uppercase tracking-wide text-gray-400">
                {{ group.title }}
            </h3>
            <ul role="list" class="space-y-0.5">
                <NotificationItem
                    v-for="notification in group.notifications"
                    :key="notification.id"
                    :notification="notification"
                    :now="now"
                    @notification-clicked="emit('clicked', notification)"
                    @notification-read="emit('read', notification)"
                    @notification-deleted="emit('deleted', notification)"
                />
            </ul>
        </section>
    </div>
</template>

<script setup>
import { computed } from "vue";
import { t } from "@/i18n/index";
import { useUserStore } from "@/store/user";
import { isSameDay } from "@/utils/relativeTime.js";
import NotificationItem from "./NotificationItem.vue";

const props = defineProps({
    notifications: {
        type: Array,
        required: true,
    },
});

const emit = defineEmits(["clicked", "read", "deleted"]);

const userStore = useUserStore();

// The list is mounted each time the bell opens, so the clock is read then.
const now = Math.floor(Date.now() / 1000);

const groups = computed(() => {
    const timeZone = userStore.getTimezone;

    const today = props.notifications.filter((notification) =>
        isSameDay(notification.created_at, now, timeZone),
    );
    const earlier = props.notifications.filter(
        (notification) => !isSameDay(notification.created_at, now, timeZone),
    );

    const all = [
        { key: "today", title: t.value("notifications.group.today"), notifications: today },
        { key: "earlier", title: t.value("notifications.group.earlier"), notifications: earlier },
    ];

    return all.filter((group) => group.notifications.length > 0);
});
</script>
