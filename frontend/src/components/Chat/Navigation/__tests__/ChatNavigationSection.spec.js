// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import { HashtagIcon } from "@heroicons/vue/20/solid";
import ChatNavigationSection from "@/components/Chat/Navigation/ChatNavigationSection.vue";

function mountSection(props = {}) {
    return mount(ChatNavigationSection, {
        props: { name: "channels", title: "Channels", icon: HashtagIcon, ...props },
        slots: {
            default: "<p class='content'>general</p>",
            actions: "<button class='add'>+</button>",
        },
    });
}

function heading(wrapper) {
    return wrapper.find("button[aria-expanded]");
}

function panelShown(wrapper) {
    return wrapper.find("#chat-nav-channels").element.style.display !== "none";
}

beforeEach(() => {
    localStorage.clear();
});

describe("ChatNavigationSection", () => {
    it("starts open and folds on click", async () => {
        const wrapper = mountSection();

        expect(heading(wrapper).attributes("aria-expanded")).toBe("true");
        expect(panelShown(wrapper)).toBe(true);

        await heading(wrapper).trigger("click");

        expect(heading(wrapper).attributes("aria-expanded")).toBe("false");
        expect(panelShown(wrapper)).toBe(false);
    });

    it("remembers a folded section the next time it is shown", async () => {
        const first = mountSection();

        await heading(first).trigger("click");
        first.unmount();

        const second = mountSection();

        expect(heading(second).attributes("aria-expanded")).toBe("false");
    });

    it("remembers each section on its own", async () => {
        const channels = mountSection();

        await heading(channels).trigger("click");

        const messages = mountSection({ name: "direct_messages", title: "Direct messages" });

        expect(heading(messages).attributes("aria-expanded")).toBe("true");
    });

    it("can start folded", () => {
        const wrapper = mountSection({ defaultOpen: false });

        expect(heading(wrapper).attributes("aria-expanded")).toBe("false");
    });

    it("shows how many items and unread messages a folded section holds", async () => {
        const wrapper = mountSection({ count: 8, badge: 14 });

        expect(wrapper.text()).not.toContain("8");
        expect(wrapper.text()).not.toContain("14");

        await heading(wrapper).trigger("click");

        expect(heading(wrapper).text()).toContain("8");
        expect(wrapper.find(".bg-red-500").text()).toBe("14");
    });

    it("keeps its actions within reach when folded, shown on hover", async () => {
        const wrapper = mountSection();
        const actions = () => wrapper.find(".add").element.parentElement;

        expect(actions().className).toContain("flex");
        expect(actions().className).not.toContain("hidden");

        await heading(wrapper).trigger("click");

        expect(wrapper.find(".add").exists()).toBe(true);
        expect(actions().className).toContain("hidden group-hover:flex");
    });

    it("keeps a large count short", async () => {
        const wrapper = mountSection({ count: 120 });

        await heading(wrapper).trigger("click");

        expect(heading(wrapper).text()).toContain("99+");
    });
});
