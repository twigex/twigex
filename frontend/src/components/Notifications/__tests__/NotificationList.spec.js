// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";
import "moment-timezone";
import { createPinia, setActivePinia } from "pinia";
import { useUserStore } from "@/store/user";
import NotificationList from "@/components/Notifications/NotificationList.vue";

vi.mock("@/services/userService", () => ({ default: {} }));

const now = Math.floor(Date.now() / 1000);

const missedCall = {
    id: "n-call",
    app: "chat",
    sender: "user-ben",
    created_at: now - 30,
    read_at: 0,
    details: { notificationType: "call_missed" },
};

const oldShare = {
    id: "n-share",
    app: "files",
    sender: "user-ben",
    created_at: now - 10 * 24 * 60 * 60,
    read_at: now,
    details: { notificationType: "file_share", filename: "Pricing page" },
};

function mountList(notifications) {
    return mount(NotificationList, {
        props: { notifications },
        global: { stubs: { UserAvatar: true } },
    });
}

beforeEach(() => {
    setActivePinia(createPinia());

    useUserStore().user = {
        id: "user-ben",
        name: "Ben",
        lastname: "Carter",
        timezone: { useAutomaticTimezone: true },
    };
});

describe("NotificationList", () => {
    it("puts today's notifications apart from earlier ones", () => {
        const wrapper = mountList([missedCall, oldShare]);

        const groups = wrapper.findAll("section");

        expect(groups.map((group) => group.find("h3").text())).toEqual(["Today", "Earlier"]);
        expect(groups[0].text()).toContain("Missed call");
        expect(groups[1].text()).toContain("Pricing page");
    });

    it("leaves out a group with nothing in it", () => {
        const wrapper = mountList([oldShare]);

        const titles = wrapper.findAll("h3").map((title) => title.text());

        expect(titles).toEqual(["Earlier"]);
    });

    it("marks unread notifications and offers to mark them read", () => {
        const wrapper = mountList([missedCall, oldShare]);

        const [unread, read] = wrapper.findAll("li");

        expect(unread.find(".bg-indigo-600").exists()).toBe(true);
        expect(unread.find('button[title="Mark as read"]').exists()).toBe(true);
        expect(read.find(".bg-indigo-600").exists()).toBe(false);
        expect(read.find('button[title="Mark as read"]').exists()).toBe(false);
    });

    it("passes the actions on without opening the notification", async () => {
        const wrapper = mountList([missedCall]);

        await wrapper.find('button[title="Mark as read"]').trigger("click");
        await wrapper.find('button[title="Delete"]').trigger("click");

        expect(wrapper.emitted("read")).toEqual([[missedCall]]);
        expect(wrapper.emitted("deleted")).toEqual([[missedCall]]);
        expect(wrapper.emitted("clicked")).toBeUndefined();
    });

    it("opens the notification when it is clicked", async () => {
        const wrapper = mountList([missedCall]);

        await wrapper.find("li").trigger("click");

        expect(wrapper.emitted("clicked")).toEqual([[missedCall]]);
    });
});
