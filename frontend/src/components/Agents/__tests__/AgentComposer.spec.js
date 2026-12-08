// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import AgentComposer from "@/components/Agents/AgentComposer.vue";

describe("AgentComposer", () => {
    it("shows a summary in progress next to the model, with a moving bar", () => {
        const wrapper = mount(AgentComposer, {
            props: {
                model: "claude-opus-5-5",
                replying: true,
                summarizing: true,
                summarized: true,
            },
        });

        expect(wrapper.text()).toContain("Summarizing conversation…");
        expect(wrapper.text()).not.toContain("Summarized");
        expect(wrapper.find('[role="progressbar"]').exists()).toBe(true);
    });

    it("says the conversation is summarized once the summary is saved", () => {
        const wrapper = mount(AgentComposer, {
            props: { model: "claude-opus-5-5", summarized: true },
        });

        expect(wrapper.text()).toContain("Summarized");
        expect(wrapper.find('[role="progressbar"]').exists()).toBe(false);
    });

    it("shows neither for a conversation that was never summarized", () => {
        const wrapper = mount(AgentComposer, { props: { model: "claude-opus-5-5" } });

        expect(wrapper.text()).not.toContain("Summar");
    });
});
