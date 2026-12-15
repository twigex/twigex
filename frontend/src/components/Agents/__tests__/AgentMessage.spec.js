// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";

vi.mock("@/composables/useDateOperations", () => ({
    default: () => ({
        getDateAndTime: () => "10:00",
    }),
}));

import AgentMessage from "@/components/Agents/AgentMessage.vue";

function toolCall(id, toolName, state) {
    return { id, toolName, state };
}

describe("AgentMessage", () => {
    beforeEach(() => {
        setActivePinia(createPinia());
        Element.prototype.scrollIntoView = vi.fn();
    });

    it("shows a tool used several times as one chip with a count", () => {
        const wrapper = mount(AgentMessage, {
            props: {
                toolCalls: [
                    toolCall("c1", "query_dataset", "done"),
                    toolCall("c2", "list_datasets", "done"),
                    toolCall("c3", "query_dataset", "done"),
                    toolCall("c4", "query_dataset", "done"),
                ],
            },
        });

        const chips = wrapper
            .findAll(".rounded-md.ring-1")
            .map((chip) => chip.text().replace(/\s+/g, " "));

        expect(chips).toEqual(["Used Query datasets ×3", "Used List datasets"]);
    });

    it("keeps calls with different outcomes apart", () => {
        const wrapper = mount(AgentMessage, {
            props: {
                toolCalls: [
                    toolCall("c1", "query_dataset", "done"),
                    toolCall("c2", "query_dataset", "failed"),
                    toolCall("c3", "query_dataset", "done"),
                ],
            },
        });

        const chips = wrapper
            .findAll(".rounded-md.ring-1")
            .map((chip) => chip.text().replace(/\s+/g, " "));

        expect(chips).toEqual(["Used Query datasets ×2", "Query datasets failed"]);
    });
    it("sends the changed text when an edit is saved", async () => {
        const wrapper = mount(AgentMessage, {
            props: { role: "user", text: "Hello", editable: true },
        });

        await wrapper.find("button[aria-label]").trigger("click");
        await wrapper.find("textarea").setValue("Hello again");
        await wrapper.find("textarea").trigger("keydown", { key: "Enter" });

        expect(wrapper.emitted("edit")).toEqual([["Hello again"]]);
        expect(wrapper.find("textarea").exists()).toBe(false);
    });

    it("closes the edit box when the message can no longer be edited", async () => {
        const wrapper = mount(AgentMessage, {
            props: { role: "user", text: "Hello", editable: true },
        });

        await wrapper.find("button[aria-label]").trigger("click");
        await wrapper.setProps({ editable: false });

        expect(wrapper.find("textarea").exists()).toBe(false);
    });

    it("offers no edit on a message that cannot be edited", () => {
        const wrapper = mount(AgentMessage, {
            props: { role: "user", text: "Hello" },
        });

        expect(wrapper.find("button[aria-label]").exists()).toBe(false);
    });
});
