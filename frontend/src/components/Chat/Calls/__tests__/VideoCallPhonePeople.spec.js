// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, it, expect, afterEach } from "vitest";
import { mount, flushPromises } from "@vue/test-utils";
import VideoCallPhonePeople from "@/components/Chat/Calls/VideoCallPhonePeople.vue";

globalThis.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

let wrapper;

function mountPeople(props = {}) {
    wrapper = mount(VideoCallPhonePeople, {
        props: {
            open: true,
            localIdentity: "me",
            participants: [
                { identity: "ben", name: "Ben Carter", isMicrophoneEnabled: false },
                { identity: "me", name: "Anna Admin", isMicrophoneEnabled: true },
                { identity: "guest-1", name: "Visitor", isMicrophoneEnabled: true },
            ],
            participantIsHost: (participant) => participant.identity === "me",
            ...props,
        },
        attachTo: document.body,
    });

    return wrapper;
}

function rows() {
    return [...document.querySelectorAll("li")].map((row) => row.textContent);
}

afterEach(() => {
    wrapper?.unmount();
});

describe("VideoCallPhonePeople", () => {
    it("lists me first, marks the host and shows who is muted", async () => {
        mountPeople();
        await flushPromises();

        const list = rows();

        expect(list[0]).toContain("Anna Admin (you)");
        expect(list[0]).toContain("Host");
        expect(list[1]).toContain("Ben Carter");
        expect(list[1]).toContain("Microphone off");
    });

    it("lets a host promote members but not guests or themselves", async () => {
        mountPeople({ canMakeHost: true });
        await flushPromises();

        const list = rows();

        expect(list[0]).not.toContain("Make host");
        expect(list[1]).toContain("Make host");
        expect(list[2]).not.toContain("Make host");
    });
});
