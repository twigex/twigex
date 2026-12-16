// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, it, expect, beforeEach } from "vitest";
import { mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import VideoCallPhoneStage from "@/components/Chat/Calls/VideoCallPhoneStage.vue";

const VideoTileStub = {
    props: { participant: Object, compact: Boolean },
    template: `<div class="tile" :data-identity="participant.identity" :data-compact="String(Boolean(compact))" />`,
};

function person(identity) {
    return { identity };
}

const me = person("me");

function mountStage(participants, extra = {}) {
    return mount(VideoCallPhoneStage, {
        props: {
            room: { localParticipant: me },
            participants,
            settings: { mirrorVideo: true },
            participantIsHost: () => false,
            ...extra,
        },
        global: {
            stubs: {
                VideoTile: VideoTileStub,
                ShareScreenTile: true,
                Teleport: true,
            },
        },
    });
}

function tileOrder(wrapper) {
    return wrapper.findAll(".tile").map((tile) => tile.attributes("data-identity"));
}

beforeEach(() => {
    setActivePinia(createPinia());
});

describe("VideoCallPhoneStage", () => {
    it("fills the screen with my own camera while I am alone", () => {
        const wrapper = mountStage([me]);

        expect(tileOrder(wrapper)).toEqual(["me"]);
    });

    it("shows the other person full screen and me as a small picture in a call for two", () => {
        const wrapper = mountStage([me, person("ben")]);

        const tiles = wrapper.findAll(".tile");

        expect(tiles[0].attributes("data-identity")).toBe("ben");
        expect(tiles[0].attributes("data-compact")).toBe("false");
        expect(tiles[1].attributes("data-identity")).toBe("me");
        expect(tiles[1].attributes("data-compact")).toBe("true");
    });

    it("swaps the big and small pictures when my picture is tapped", async () => {
        const wrapper = mountStage([me, person("ben")]);

        await wrapper.find('[role="button"]').trigger("pointerdown");
        window.dispatchEvent(new MouseEvent("pointerup"));
        await wrapper.vm.$nextTick();

        expect(tileOrder(wrapper)).toEqual(["me", "ben"]);
    });

    it("keeps me as a small picture and pages the others in fours in a group call", () => {
        const people = [me, ...["a", "b", "c", "d", "e"].map(person)];

        const wrapper = mountStage(people);

        expect(wrapper.findAll(".snap-center")).toHaveLength(2);
        expect(tileOrder(wrapper)).toEqual(["a", "b", "c", "d", "e", "me"]);
    });

    it("moves whoever is speaking onto the first page", () => {
        const speaker = person("f");
        const people = [me, ...["a", "b", "c", "d", "e"].map(person), speaker];

        const wrapper = mountStage(people, { activeSpeaker: speaker });

        expect(tileOrder(wrapper).slice(0, 4)).toEqual(["a", "b", "c", "f"]);
    });

    it("shows the last person who spoke big in speaker view, with the rest in a strip", async () => {
        const people = [me, ...["a", "b", "c"].map(person)];

        const wrapper = mountStage(people, { layout: "speaker" });

        await wrapper.setProps({ activeSpeaker: people[2] });
        await wrapper.setProps({ activeSpeaker: me });

        expect(tileOrder(wrapper)).toEqual(["b", "a", "c", "me"]);
    });

    it("puts a shared screen below a strip of people", () => {
        const wrapper = mountStage([me, person("ben")], { sharedView: true });

        expect(wrapper.find("#share-tile").exists()).toBe(true);
        expect(tileOrder(wrapper)).toEqual(["me", "ben"]);
    });

    it("gives a shared screen the whole screen when the phone is sideways", () => {
        const wrapper = mountStage([me, person("ben")], { sharedView: true, landscape: true });

        expect(wrapper.find("#share-tile").exists()).toBe(true);
        expect(tileOrder(wrapper)).toEqual([]);
    });

    it("tells the call when the stage is tapped, but not when my picture is", async () => {
        const wrapper = mountStage([me, person("ben")]);

        await wrapper.find('[role="button"]').trigger("click");

        expect(wrapper.emitted("tap")).toBeUndefined();

        await wrapper.trigger("click");

        expect(wrapper.emitted("tap")).toHaveLength(1);
    });
});
