// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, it, expect, afterEach, vi } from "vitest";
import { mount } from "@vue/test-utils";
import VideoCallPhoneTopBar from "@/components/Chat/Calls/VideoCallPhoneTopBar.vue";

afterEach(() => {
    vi.useRealTimers();
});

describe("VideoCallPhoneTopBar", () => {
    it("shows the call name, how long it has run and how many people are in it", () => {
        vi.useFakeTimers();
        vi.setSystemTime(new Date(2026, 0, 1, 12, 0, 0));

        const startedAt = Date.now() - 65 * 1000;

        const wrapper = mount(VideoCallPhoneTopBar, {
            props: { title: "Weekly sync", startedAt, peopleCount: 4 },
        });

        expect(wrapper.text()).toContain("Weekly sync");
        expect(wrapper.text()).toContain("01:05");
        expect(wrapper.text()).toContain("4");
    });

    it("offers the layout switch only when asked to", async () => {
        const wrapper = mount(VideoCallPhoneTopBar, {
            props: { startedAt: Date.now(), canMinimize: true },
        });

        expect(wrapper.find('button[aria-label="Speaker view"]').exists()).toBe(false);

        await wrapper.setProps({ canSwitchLayout: true });
        await wrapper.find('button[aria-label="Speaker view"]').trigger("click");
        await wrapper.find('button[aria-label="Minimize"]').trigger("click");

        expect(wrapper.emitted("switchLayout")).toHaveLength(1);
        expect(wrapper.emitted("minimize")).toHaveLength(1);
    });
});
