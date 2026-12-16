<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div class="flex items-center justify-center gap-4">
        <button
            type="button"
            :aria-label="t('calls.controls.microphone')"
            :aria-pressed="!muted"
            :class="[roundButton, muted ? 'bg-red-600' : 'bg-white/15']"
            @click="muted ? emit('unmute') : emit('mute')"
        >
            <MicrophoneIcon v-if="!muted" class="h-6 w-6" aria-hidden="true" />
            <span v-else class="relative h-6 w-6">
                <MicrophoneIcon class="h-6 w-6" aria-hidden="true" />
                <SlashIcon
                    class="absolute inset-0 h-6 w-6 -rotate-[20deg] scale-x-[-1]"
                    aria-hidden="true"
                />
            </span>
        </button>

        <button
            type="button"
            :aria-label="t('calls.controls.camera')"
            :aria-pressed="videoOn"
            :class="[roundButton, videoOn ? 'bg-white/15' : 'bg-red-600']"
            @click="emit('toggleCamera')"
        >
            <VideoCameraIcon v-if="videoOn" class="h-6 w-6" aria-hidden="true" />
            <VideoCameraSlashIcon v-else class="h-6 w-6" aria-hidden="true" />
        </button>

        <button
            v-if="cameraDevices.length > 1"
            type="button"
            :aria-label="t('calls.controls.flip_camera')"
            :disabled="!videoOn"
            :class="[roundButton, 'bg-white/15 disabled:opacity-40']"
            @click="emit('flipCamera')"
        >
            <ArrowPathIcon class="h-6 w-6" aria-hidden="true" />
        </button>

        <button
            type="button"
            :aria-label="t('calls.controls.more')"
            :class="[roundButton, 'bg-white/15']"
            @click="openSheet"
        >
            <EllipsisHorizontalIcon class="h-6 w-6" aria-hidden="true" />
        </button>

        <button
            type="button"
            :aria-label="t('calls.controls.leave')"
            :class="[roundButton, 'bg-red-600']"
            @click="emit('leave')"
        >
            <PhoneXMarkIcon class="h-6 w-6" aria-hidden="true" />
        </button>
    </div>

    <BottomSheet :open="sheetOpen" :title="t('calls.controls.more')" @close="closeSheet">
        <section v-if="cameraDevices.length > 1" class="py-2">
            <h3 :class="sheetHeading">{{ t("calls.controls.camera") }}</h3>
            <button
                v-for="camera in cameraDevices"
                :key="camera.deviceId"
                type="button"
                :class="sheetRow"
                @click="chooseCamera(camera)"
            >
                <span class="truncate">{{ camera.label }}</span>
                <CheckIcon
                    v-if="activeCameraDevice?.deviceId === camera.deviceId"
                    class="h-5 w-5 shrink-0 text-indigo-400"
                    aria-hidden="true"
                />
            </button>
        </section>

        <section v-if="audioInputDevices.length > 1" class="py-2">
            <h3 :class="sheetHeading">{{ t("calls.controls.microphone") }}</h3>
            <button
                v-for="microphone in audioInputDevices"
                :key="microphone.deviceId"
                type="button"
                :class="sheetRow"
                @click="chooseMicrophone(microphone)"
            >
                <span class="truncate">{{ microphone.label }}</span>
                <CheckIcon
                    v-if="activeAudioDevice?.deviceId === microphone.deviceId"
                    class="h-5 w-5 shrink-0 text-indigo-400"
                    aria-hidden="true"
                />
            </button>
        </section>

        <section class="border-t border-white/10 py-2">
            <label :class="sheetRow">
                <span>{{ t("calls.controls.mirror") }}</span>
                <input
                    v-model="settings.mirrorVideo"
                    type="checkbox"
                    class="h-5 w-5 rounded border-gray-600 bg-gray-800 text-indigo-600 focus:ring-indigo-500 focus:ring-offset-gray-900"
                />
            </label>

            <button
                v-if="canPictureInPicture"
                type="button"
                :class="sheetRow"
                @click="runAndClose('pictureInPicture')"
            >
                <span>{{ t("calls.controls.picture_in_picture") }}</span>
                <RectangleStackIcon class="h-5 w-5 text-gray-400" aria-hidden="true" />
            </button>
        </section>
    </BottomSheet>
</template>

<script setup>
import { ref } from "vue";
import { t } from "@/i18n";
import BottomSheet from "@/components/BottomSheet.vue";
import { CheckIcon } from "@heroicons/vue/20/solid";
import {
    ArrowPathIcon,
    EllipsisHorizontalIcon,
    MicrophoneIcon,
    PhoneXMarkIcon,
    RectangleStackIcon,
    SlashIcon,
    VideoCameraIcon,
    VideoCameraSlashIcon,
} from "@heroicons/vue/24/outline";

defineProps({
    settings: {
        type: Object,
        required: true,
    },
    videoOn: {
        type: Boolean,
        default: false,
    },
    muted: {
        type: Boolean,
        default: false,
    },
    cameraDevices: {
        type: Array,
        default: () => [],
    },
    audioInputDevices: {
        type: Array,
        default: () => [],
    },
    activeCameraDevice: {
        type: Object,
        default: null,
    },
    activeAudioDevice: {
        type: Object,
        default: null,
    },
    canPictureInPicture: {
        type: Boolean,
        default: false,
    },
});

const emit = defineEmits([
    "toggleCamera",
    "flipCamera",
    "selectCamera",
    "mute",
    "unmute",
    "selectMicrophone",
    "pictureInPicture",
    "leave",
    "sheet",
]);

const roundButton =
    "flex h-14 w-14 items-center justify-center rounded-full text-white focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-indigo-500";

const sheetHeading = "px-2 pb-1 text-xs font-semibold uppercase text-gray-400";

const sheetRow =
    "flex w-full cursor-pointer items-center justify-between gap-3 rounded-lg px-2 py-3 text-left text-base text-gray-100 active:bg-white/10";

const sheetOpen = ref(false);

function openSheet() {
    sheetOpen.value = true;
    emit("sheet", true);
}

function closeSheet() {
    sheetOpen.value = false;
    emit("sheet", false);
}

function runAndClose(event) {
    closeSheet();
    emit(event);
}

function chooseCamera(camera) {
    closeSheet();
    emit("selectCamera", camera);
}

function chooseMicrophone(microphone) {
    closeSheet();
    emit("selectMicrophone", microphone);
}
</script>
