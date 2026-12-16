// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, it, expect, afterEach } from "vitest";
import { mount } from "@vue/test-utils";
import VideoCallPhoneControls from "@/components/Chat/Calls/VideoCallPhoneControls.vue";

globalThis.ResizeObserver = class {
    observe() {}
    unobserve() {}
    disconnect() {}
};

const frontCamera = { deviceId: "front", label: "Front camera" };
const backCamera = { deviceId: "back", label: "Back camera" };

let wrapper;

function mountControls(props = {}) {
    wrapper = mount(VideoCallPhoneControls, {
        props: {
            settings: { mirrorVideo: true },
            videoOn: true,
            cameraDevices: [frontCamera],
            activeCameraDevice: frontCamera,
            ...props,
        },
        attachTo: document.body,
    });

    return wrapper;
}

function button(label) {
    return wrapper.find(`button[aria-label="${label}"]`);
}

afterEach(() => {
    wrapper?.unmount();
});

describe("VideoCallPhoneControls", () => {
    it("offers mic, camera, more and leave, without screen sharing", () => {
        mountControls();

        expect(button("Microphone").exists()).toBe(true);
        expect(button("Camera").exists()).toBe(true);
        expect(button("More options").exists()).toBe(true);
        expect(button("Leave call").exists()).toBe(true);
        expect(wrapper.text()).not.toContain("Share screen");
    });

    it("offers to switch camera only when the phone has more than one", async () => {
        mountControls();

        expect(button("Switch camera").exists()).toBe(false);

        await wrapper.setProps({ cameraDevices: [frontCamera, backCamera] });
        await button("Switch camera").trigger("click");

        expect(wrapper.emitted("flipCamera")).toHaveLength(1);
    });

    it("mutes and unmutes from the microphone button", async () => {
        mountControls({ muted: false });

        await button("Microphone").trigger("click");

        expect(wrapper.emitted("mute")).toHaveLength(1);

        await wrapper.setProps({ muted: true });
        await button("Microphone").trigger("click");

        expect(wrapper.emitted("unmute")).toHaveLength(1);
    });

    it("opens a sheet with the cameras and closes it after one is picked", async () => {
        mountControls({ cameraDevices: [frontCamera, backCamera] });

        await button("More options").trigger("click");

        expect(wrapper.emitted("sheet")[0]).toEqual([true]);

        const backRow = [...document.querySelectorAll("button")].find((element) =>
            element.textContent.includes("Back camera"),
        );

        backRow.click();
        await wrapper.vm.$nextTick();

        expect(wrapper.emitted("selectCamera")[0]).toEqual([backCamera]);
        expect(wrapper.emitted("sheet")[1]).toEqual([false]);
    });
});
