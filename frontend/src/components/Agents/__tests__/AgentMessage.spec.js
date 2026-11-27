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
});
