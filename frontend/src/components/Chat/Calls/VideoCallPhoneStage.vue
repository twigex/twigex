<!--
Copyright (c) 2022 Twigex, SIA.
SPDX-License-Identifier: AGPL-3.0-only
-->

<template>
    <div ref="stage" class="relative min-h-0 flex-1 overflow-hidden" @click="emit('tap')">
        <Teleport to="#video-minimized-root" v-if="channelsStore.isMinimized">
            <div class="relative h-full w-full">
                <button
                    class="absolute left-1 top-1 z-50 rounded bg-black/50 p-1.5 hover:bg-black/70"
                    @click="channelsStore.isMinimized = false"
                    @pointerdown.stop
                >
                    <ArrowTopRightOnSquareIcon class="h-4 w-4 text-white" />
                </button>
                <VideoTile
                    v-if="activeSpeaker"
                    :key="activeSpeaker.identity"
                    :participant="activeSpeaker"
                    :mirror-video="settings.mirrorVideo"
                    :is-host="participantIsHost(activeSpeaker)"
                    :guest-token="guestToken"
                    compact
                />
            </div>
        </Teleport>

        <div
            v-if="sharedView"
            :class="['flex h-full w-full', landscape ? '' : `flex-col ${barInsets}`]"
        >
            <div
                v-if="!landscape"
                class="hide-scrollbar flex shrink-0 gap-2 overflow-x-auto px-2 pb-2"
            >
                <div
                    v-for="participant in participants"
                    :key="participant.identity"
                    class="relative h-20 w-28 shrink-0 overflow-hidden rounded-xl bg-gray-800 ring-1 ring-white/5"
                >
                    <VideoTile
                        :participant="participant"
                        :mirror-video="settings.mirrorVideo"
                        :is-host="participantIsHost(participant)"
                        :guest-token="guestToken"
                        compact
                        @share="emit('share', $event)"
                        @stop-share="emit('stopShare', $event)"
                    />
                    <span :class="stripNameClass">{{ participantName(participant) }}</span>
                </div>
            </div>

            <div class="min-h-0 flex-1 bg-gray-900">
                <ShareScreenTile id="share-tile" />
            </div>
        </div>

        <div v-else-if="others.length === 0" class="h-full w-full">
            <VideoTile
                v-if="room?.localParticipant"
                :participant="room.localParticipant"
                :mirror-video="settings.mirrorVideo"
                :is-host="participantIsHost(room.localParticipant)"
                :guest-token="guestToken"
                @share="emit('share', $event)"
                @stop-share="emit('stopShare', $event)"
            />
        </div>

        <div
            v-else-if="others.length === 1 || layout === 'speaker'"
            :class="['flex h-full w-full', featuredLayoutClass]"
        >
            <div class="relative min-h-0 min-w-0 flex-1">
                <VideoTile
                    :key="bigParticipant.identity"
                    :participant="bigParticipant"
                    :mirror-video="settings.mirrorVideo"
                    :is-host="participantIsHost(bigParticipant)"
                    :guest-token="guestToken"
                    :hide-labels="barsVisible && stripParticipants.length === 0"
                    @share="emit('share', $event)"
                    @stop-share="emit('stopShare', $event)"
                />
            </div>

            <div
                v-if="stripParticipants.length > 0"
                :class="[
                    'hide-scrollbar flex shrink-0 gap-2 p-2',
                    landscape ? 'w-32 flex-col overflow-y-auto' : 'overflow-x-auto',
                ]"
            >
                <div
                    v-for="participant in stripParticipants"
                    :key="participant.identity"
                    class="relative h-20 w-28 shrink-0 overflow-hidden rounded-xl bg-gray-800 ring-1 ring-white/5"
                >
                    <VideoTile
                        :participant="participant"
                        :mirror-video="settings.mirrorVideo"
                        :is-host="participantIsHost(participant)"
                        :guest-token="guestToken"
                        compact
                    />
                    <span :class="stripNameClass">{{ participantName(participant) }}</span>
                </div>
            </div>
        </div>

        <template v-else>
            <div
                ref="pager"
                :class="[
                    'hide-scrollbar flex h-full w-full snap-x snap-mandatory overflow-x-auto',
                    barInsets,
                ]"
                @scroll="onPagerScroll"
            >
                <div
                    v-for="(page, pageIndex) in pages"
                    :key="pageIndex"
                    :class="[
                        'grid h-full w-full shrink-0 snap-center gap-2 px-2',
                        gridShape(page.length),
                    ]"
                >
                    <div
                        v-for="(participant, tileIndex) in page"
                        :key="participant.identity"
                        :class="[
                            'overflow-hidden rounded-2xl bg-gray-800 ring-1 ring-white/5',
                            !landscape && page.length === 3 && tileIndex === 2 ? 'col-span-2' : '',
                        ]"
                    >
                        <VideoTile
                            :participant="participant"
                            :mirror-video="settings.mirrorVideo"
                            :is-host="participantIsHost(participant)"
                            :guest-token="guestToken"
                            few-icons
                            @share="emit('share', $event)"
                            @stop-share="emit('stopShare', $event)"
                        />
                    </div>
                </div>
            </div>

            <div
                v-if="pages.length > 1"
                :class="[
                    'pointer-events-none absolute inset-x-0 flex justify-center gap-1.5',
                    landscape ? 'bottom-3' : 'bottom-[6.25rem]',
                ]"
                aria-hidden="true"
            >
                <span
                    v-for="(page, pageIndex) in pages"
                    :key="pageIndex"
                    :class="[
                        'h-1.5 w-1.5 rounded-full',
                        pageIndex === currentPage ? 'bg-white' : 'bg-white/40',
                    ]"
                />
            </div>
        </template>

        <div
            v-if="smallParticipant"
            role="button"
            tabindex="0"
            :aria-label="canSwap ? t('calls.controls.swap') : undefined"
            :class="[
                'absolute z-10 touch-none overflow-hidden rounded-xl bg-gray-800 shadow-2xl ring-1 ring-white/20',
                landscape ? 'aspect-[4/3] w-24' : 'aspect-[3/4] w-28',
                dragging ? '' : 'transition-[left,top] duration-200 ease-out',
            ]"
            :style="{ left: `${selfViewPosition.x}px`, top: `${selfViewPosition.y}px` }"
            @pointerdown="startSelfViewDrag"
            @click.stop
            @keydown.enter="swap"
        >
            <VideoTile
                :key="smallParticipant.identity"
                :participant="smallParticipant"
                :mirror-video="settings.mirrorVideo"
                :is-host="participantIsHost(smallParticipant)"
                :guest-token="guestToken"
                compact
            />
        </div>
    </div>
</template>

<script setup>
import { computed, ref, watch, onMounted, onUnmounted } from "vue";
import { t } from "@/i18n";
import VideoTile from "@/components/Chat/Calls/VideoTile.vue";
import ShareScreenTile from "@/components/Chat/Calls/ShareScreenTile.vue";
import { useChannelsStore } from "@/store/channels";
import { ArrowTopRightOnSquareIcon } from "@heroicons/vue/24/outline";

const PAGE_SIZE = 4;
const SELF_VIEW_WIDTH = 112;
const LANDSCAPE_SELF_VIEW_WIDTH = 96;
const SELF_VIEW_MARGIN = 12;
const TOP_BAR_SPACE = 72;
const LANDSCAPE_TOP_BAR_SPACE = 64;
const CONTROLS_SPACE = 112;
const TAP_DISTANCE = 6;

const props = defineProps({
    room: {
        type: Object,
        default: null,
    },
    participants: {
        type: Array,
        default: () => [],
    },
    activeSpeaker: {
        type: Object,
        default: null,
    },
    sharedView: {
        type: Boolean,
        default: false,
    },
    settings: {
        type: Object,
        required: true,
    },
    guestToken: {
        type: String,
        default: "",
    },
    participantIsHost: {
        type: Function,
        required: true,
    },
    layout: {
        type: String,
        default: "grid",
    },
    landscape: {
        type: Boolean,
        default: false,
    },
    barsVisible: {
        type: Boolean,
        default: false,
    },
});

const emit = defineEmits(["share", "stopShare", "tap"]);

const channelsStore = useChannelsStore();

const barInsets = computed(() => {
    if (props.landscape) {
        return "py-2";
    }

    return "pt-[calc(4.5rem+env(safe-area-inset-top))] pb-28";
});

const stripNameClass =
    "pointer-events-none absolute inset-x-1 bottom-1 truncate rounded bg-black/50 px-1.5 py-0.5 text-xs text-white";

function participantName(participant) {
    return participant.name || participant.identity;
}

const stage = ref(null);
const pager = ref(null);
const currentPage = ref(0);
const swapped = ref(false);

const me = computed(() => props.room?.localParticipant ?? null);

const others = computed(() => {
    const localIdentity = me.value?.identity;

    return props.participants.filter((participant) => participant.identity !== localIdentity);
});

const lastRemoteSpeaker = ref(null);

watch(
    () => props.activeSpeaker,
    (speaker) => {
        const isRemote = others.value.some(
            (participant) => participant.identity === speaker?.identity,
        );

        if (isRemote) {
            lastRemoteSpeaker.value = speaker;
        }
    },
);

// When I am the one talking, keep showing whoever spoke before me rather than my own camera.
const featured = computed(() => {
    const stillHere = others.value.find(
        (participant) => participant.identity === lastRemoteSpeaker.value?.identity,
    );

    return stillHere ?? others.value[0] ?? null;
});

const isFeaturedLayout = computed(() => {
    if (props.sharedView || others.value.length === 0) {
        return false;
    }

    return others.value.length === 1 || props.layout === "speaker";
});

const canSwap = computed(() => isFeaturedLayout.value);

const bigParticipant = computed(() => (swapped.value ? me.value : featured.value));

const smallParticipant = computed(() => {
    if (props.sharedView || others.value.length === 0 || !me.value) {
        return null;
    }

    if (canSwap.value && swapped.value) {
        return featured.value;
    }

    return me.value;
});

const stripParticipants = computed(() => {
    if (others.value.length === 1) {
        return [];
    }

    return others.value.filter((participant) => participant.identity !== featured.value?.identity);
});

const featuredLayoutClass = computed(() => {
    if (stripParticipants.value.length === 0) {
        return "";
    }

    if (props.landscape) {
        return "flex-row pb-24";
    }

    return `flex-col ${barInsets.value}`;
});

watch(canSwap, (allowed) => {
    if (!allowed) {
        swapped.value = false;
    }
});

function swap() {
    if (canSwap.value) {
        swapped.value = !swapped.value;
    }
}

// Whoever is speaking stays on the first page, so a swipe is never needed to see them.
const orderedOthers = computed(() => {
    const list = [...others.value];
    const speakerIndex = list.findIndex(
        (participant) => participant.identity === props.activeSpeaker?.identity,
    );

    if (speakerIndex < PAGE_SIZE) {
        return list;
    }

    const [speaker] = list.splice(speakerIndex, 1);

    list.splice(PAGE_SIZE - 1, 0, speaker);

    return list;
});

const pages = computed(() => {
    const result = [];

    for (let start = 0; start < orderedOthers.value.length; start += PAGE_SIZE) {
        result.push(orderedOthers.value.slice(start, start + PAGE_SIZE));
    }

    return result;
});

function gridShape(count) {
    if (count === 1) {
        return "grid-cols-1 grid-rows-1";
    }

    if (props.landscape && count === 2) {
        return "grid-cols-2 grid-rows-1";
    }

    if (props.landscape && count === 3) {
        return "grid-cols-3 grid-rows-1";
    }

    return count === 2 ? "grid-cols-1 grid-rows-2" : "grid-cols-2 grid-rows-2";
}

function onPagerScroll() {
    const element = pager.value;

    if (!element || element.clientWidth === 0) {
        return;
    }

    currentPage.value = Math.round(element.scrollLeft / element.clientWidth);
}

const stageSize = ref({ width: 0, height: 0 });
const selfViewCorner = ref({ right: true, bottom: false });
const dragPosition = ref(null);
const dragging = computed(() => dragPosition.value !== null);

function measureStage() {
    const bounds = stage.value?.getBoundingClientRect();

    stageSize.value = { width: bounds?.width ?? 0, height: bounds?.height ?? 0 };
    onPagerScroll();
}

function selfViewSize() {
    if (props.landscape) {
        return {
            width: LANDSCAPE_SELF_VIEW_WIDTH,
            height: (LANDSCAPE_SELF_VIEW_WIDTH * 3) / 4,
            top: LANDSCAPE_TOP_BAR_SPACE,
        };
    }

    return {
        width: SELF_VIEW_WIDTH,
        height: (SELF_VIEW_WIDTH * 4) / 3,
        top: TOP_BAR_SPACE,
    };
}

function selfViewLimits() {
    const size = selfViewSize();
    const right = stageSize.value.width - size.width - SELF_VIEW_MARGIN;
    const bottom = stageSize.value.height - size.height - CONTROLS_SPACE;

    return {
        left: SELF_VIEW_MARGIN,
        right: Math.max(SELF_VIEW_MARGIN, right),
        top: size.top,
        bottom: Math.max(size.top, bottom),
    };
}

const selfViewPosition = computed(() => {
    if (dragPosition.value) {
        return dragPosition.value;
    }

    const limits = selfViewLimits();

    return {
        x: selfViewCorner.value.right ? limits.right : limits.left,
        y: selfViewCorner.value.bottom ? limits.bottom : limits.top,
    };
});

function clamp(value, low, high) {
    return Math.min(Math.max(value, low), high);
}

function startSelfViewDrag(event) {
    const start = { ...selfViewPosition.value };
    const pointerStart = { x: event.clientX, y: event.clientY };
    let moved = false;

    function move(moveEvent) {
        const deltaX = moveEvent.clientX - pointerStart.x;
        const deltaY = moveEvent.clientY - pointerStart.y;

        if (Math.hypot(deltaX, deltaY) > TAP_DISTANCE) {
            moved = true;
        }

        if (!moved) {
            return;
        }

        const limits = selfViewLimits();

        dragPosition.value = {
            x: clamp(start.x + deltaX, limits.left, limits.right),
            y: clamp(start.y + deltaY, limits.top, limits.bottom),
        };
    }

    function stop() {
        window.removeEventListener("pointermove", move);
        window.removeEventListener("pointerup", stop);
        window.removeEventListener("pointercancel", stop);

        if (!moved) {
            swap();

            return;
        }

        const limits = selfViewLimits();
        const middleX = (limits.left + limits.right) / 2;
        const middleY = (limits.top + limits.bottom) / 2;

        selfViewCorner.value = {
            right: dragPosition.value.x > middleX,
            bottom: dragPosition.value.y > middleY,
        };
        dragPosition.value = null;
    }

    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", stop);
    window.addEventListener("pointercancel", stop);
}

onMounted(() => {
    measureStage();
    window.addEventListener("resize", measureStage);
});

onUnmounted(() => {
    window.removeEventListener("resize", measureStage);
});
</script>

<style scoped>
.hide-scrollbar {
    scrollbar-width: none;
}
.hide-scrollbar::-webkit-scrollbar {
    display: none;
}
</style>
