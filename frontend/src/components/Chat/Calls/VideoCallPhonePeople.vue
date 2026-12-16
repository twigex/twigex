<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <BottomSheet :open="open" :title="t('calls.controls.people')" show-title @close="emit('close')">
        <button
            v-if="canInvite"
            type="button"
            class="flex w-full items-center gap-3 rounded-lg px-2 py-3 text-left text-base text-indigo-300 active:bg-white/10"
            @click="emit('invite')"
        >
            <span class="flex h-10 w-10 items-center justify-center rounded-full bg-indigo-500/20">
                <UserPlusIcon class="h-5 w-5" aria-hidden="true" />
            </span>
            {{ t("calls.controls.invite") }}
        </button>

        <ul role="list">
            <li
                v-for="person in peopleList()"
                :key="person.identity"
                class="flex items-center gap-3 rounded-lg px-2 py-2"
            >
                <span
                    :class="[
                        person.colorClass,
                        'flex h-10 w-10 shrink-0 items-center justify-center rounded-full text-sm font-medium text-white',
                    ]"
                    aria-hidden="true"
                >
                    {{ person.initials }}
                </span>

                <div class="min-w-0 flex-1">
                    <p class="truncate text-base">
                        {{
                            person.isYou
                                ? t("calls.people.you", { name: person.name })
                                : person.name
                        }}
                    </p>
                    <p v-if="person.isHost" class="flex items-center gap-1 text-xs text-amber-300">
                        <StarIcon class="h-3 w-3" aria-hidden="true" />
                        {{ t("calls.people.host") }}
                    </p>
                </div>

                <span class="relative h-5 w-5 shrink-0 text-gray-300">
                    <MicrophoneIcon class="h-5 w-5" aria-hidden="true" />
                    <SlashIcon
                        v-if="person.muted"
                        class="absolute inset-0 h-5 w-5 -rotate-[20deg] scale-x-[-1] text-red-400"
                        aria-hidden="true"
                    />
                    <span class="sr-only">
                        {{ person.muted ? t("calls.people.muted") : t("calls.people.unmuted") }}
                    </span>
                </span>

                <button
                    v-if="canMakeHost && !person.isYou && !person.isHost && !person.isGuest"
                    type="button"
                    class="shrink-0 rounded-full bg-white/10 px-3 py-1.5 text-xs font-medium text-white active:bg-white/20"
                    @click="emit('makeHost', person.participant)"
                >
                    {{ t("meetings.host.make_host") }}
                </button>
            </li>
        </ul>
    </BottomSheet>
</template>

<script setup>
import { t } from "@/i18n";
import BottomSheet from "@/components/BottomSheet.vue";
import { colorClassFor, initialsFor } from "@/utils/avatar";
import { MicrophoneIcon, SlashIcon, UserPlusIcon } from "@heroicons/vue/24/outline";
import { StarIcon } from "@heroicons/vue/24/solid";

const props = defineProps({
    open: {
        type: Boolean,
        default: false,
    },
    participants: {
        type: Array,
        default: () => [],
    },
    localIdentity: {
        type: String,
        default: "",
    },
    participantIsHost: {
        type: Function,
        required: true,
    },
    canMakeHost: {
        type: Boolean,
        default: false,
    },
    canInvite: {
        type: Boolean,
        default: false,
    },
});

const emit = defineEmits(["close", "invite", "makeHost"]);

// Mute state lives in LiveKit outside Vue, so it is read again each time the list renders.
function peopleList() {
    const list = props.participants.map((participant) => {
        const name = participant.name || participant.identity;

        return {
            participant,
            identity: participant.identity,
            name,
            initials: initialsFor(name),
            colorClass: colorClassFor(participant.identity),
            isYou: participant.identity === props.localIdentity,
            isHost: props.participantIsHost(participant),
            isGuest: participant.identity.startsWith("guest-"),
            muted: !participant.isMicrophoneEnabled,
        };
    });

    return list.sort((first, second) => Number(second.isYou) - Number(first.isYou));
}
</script>
