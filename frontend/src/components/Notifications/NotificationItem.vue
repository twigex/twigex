<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <li
        class="group relative flex cursor-pointer gap-x-3 rounded-md px-3 py-2.5 hover:bg-gray-50"
        @click="emits('notificationClicked')"
    >
        <div class="flex-none pt-0.5">
            <UserCircleIcon v-if="actorless" class="h-8 w-8 text-gray-400" />
            <div v-else class="h-8 w-8">
                <UserAvatar :user-id="notification.sender" />
            </div>
        </div>

        <div class="min-w-0 flex-auto">
            <p
                v-if="!actorless"
                class="truncate text-sm leading-6"
                :class="unread ? 'font-semibold text-gray-900' : 'font-medium text-gray-700'"
            >
                {{ senderName }}
            </p>
            <p
                class="flex items-start gap-x-1.5 text-xs leading-5"
                :class="missedCall ? 'font-medium text-red-600' : 'text-gray-600'"
            >
                <component
                    :is="typeIcon"
                    class="mt-0.5 h-4 w-4 shrink-0"
                    :class="missedCall ? '' : 'text-gray-400'"
                    aria-hidden="true"
                />
                <span class="line-clamp-2">{{ message }}</span>
            </p>
        </div>

        <div class="flex shrink-0 flex-col items-end gap-y-1.5 sm:min-w-14">
            <time
                class="whitespace-nowrap text-xs leading-6 text-gray-500 sm:group-hover:invisible sm:group-focus-within:invisible"
                :title="fullDate"
            >
                {{ when }}
            </time>
            <span
                v-if="unread"
                class="h-2 w-2 rounded-full bg-indigo-600 sm:group-hover:invisible sm:group-focus-within:invisible"
            >
                <span class="sr-only">{{ t("notifications.unread") }}</span>
            </span>

            <div
                class="flex items-center gap-x-1 sm:absolute sm:right-3 sm:top-2.5 sm:hidden sm:group-hover:flex sm:group-focus-within:flex"
            >
                <button
                    v-if="unread"
                    type="button"
                    class="rounded p-1 text-gray-400 hover:bg-gray-200 hover:text-gray-700"
                    :title="t('notifications.mark_as_read')"
                    @click.stop="emits('notificationRead')"
                >
                    <span class="sr-only">{{ t("notifications.mark_as_read") }}</span>
                    <CheckIcon class="h-4 w-4" aria-hidden="true" />
                </button>
                <button
                    type="button"
                    class="rounded p-1 text-gray-400 hover:bg-gray-200 hover:text-red-600"
                    :title="t('common.button.delete')"
                    @click.stop="emits('notificationDeleted')"
                >
                    <span class="sr-only">{{ t("common.button.delete") }}</span>
                    <TrashIcon class="h-4 w-4" aria-hidden="true" />
                </button>
            </div>
        </div>
    </li>
</template>

<script setup>
import { computed } from "vue";
import {
    ArrowDownTrayIcon,
    ArrowPathIcon,
    ArrowUpTrayIcon,
    ArrowUturnLeftIcon,
    AtSymbolIcon,
    BellIcon,
    CalendarDaysIcon,
    ChatBubbleLeftIcon,
    CheckIcon,
    DocumentPlusIcon,
    LinkIcon,
    PencilIcon,
    PhoneArrowDownLeftIcon,
    PlusCircleIcon,
    ShareIcon,
    TrashIcon,
    UserCircleIcon,
    UserPlusIcon,
    XCircleIcon,
} from "@heroicons/vue/20/solid";
import { t, currentLocale } from "@/i18n/index";
import UserAvatar from "@/components/UserAvatar.vue";
import { useUser } from "@/composables/useUser";
import { useUserStore } from "@/store/user";
import useDateOperations from "@/composables/useDateOperations.js";
import constructNotificationMessage, { actorlessNotifications } from "@/utils/notifications.js";
import { relativeTime } from "@/utils/relativeTime.js";

const props = defineProps({
    notification: {
        type: Object,
        required: true,
    },
    now: {
        type: Number,
        required: true,
    },
});

const emits = defineEmits(["notificationClicked", "notificationRead", "notificationDeleted"]);

const typeIcons = {
    file_create: DocumentPlusIcon,
    file_share: ShareIcon,
    file_upload: ArrowUpTrayIcon,
    file_rename: PencilIcon,
    file_delete: TrashIcon,
    file_restore: ArrowUturnLeftIcon,
    file_comment: ChatBubbleLeftIcon,
    file_download: ArrowDownTrayIcon,
    file_public_download: LinkIcon,
    task_created: PlusCircleIcon,
    task_assigned: UserPlusIcon,
    task_status_changed: ArrowPathIcon,
    task_comment: ChatBubbleLeftIcon,
    task_deleted: TrashIcon,
    project_invite: UserPlusIcon,
    project_deleted: TrashIcon,
    meeting_scheduled: CalendarDaysIcon,
    meeting_updated: CalendarDaysIcon,
    meeting_cancelled: XCircleIcon,
    post_mention: AtSymbolIcon,
    call_missed: PhoneArrowDownLeftIcon,
};

const userStore = useUserStore();
const sender = useUser(() => props.notification.sender);

const notificationType = computed(() => props.notification.details?.notificationType);

const senderName = computed(() => {
    if (!sender.value) return "";

    return `${sender.value.name ?? ""} ${sender.value.lastname ?? ""}`.trim();
});

const actorless = computed(() => actorlessNotifications.has(notificationType.value));
const missedCall = computed(() => notificationType.value === "call_missed");
const unread = computed(() => !props.notification.read_at);
const typeIcon = computed(() => typeIcons[notificationType.value] ?? BellIcon);
const message = computed(() => constructNotificationMessage(props.notification));

const when = computed(() =>
    relativeTime(props.notification.created_at, {
        now: props.now,
        timeZone: userStore.getTimezone,
        locale: currentLocale.value,
    }),
);

const fullDate = computed(() => useDateOperations().getDateAndTime(props.notification.created_at));
</script>
