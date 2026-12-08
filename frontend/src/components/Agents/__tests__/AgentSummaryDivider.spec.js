// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import AgentSummaryDivider from "@/components/Agents/AgentSummaryDivider.vue";

describe("AgentSummaryDivider", () => {
    it("shows the summary only once it is opened", async () => {
        const wrapper = mount(AgentSummaryDivider, { props: { text: "They asked about tasks." } });

        expect(wrapper.text()).toContain("Earlier messages summarized");
        expect(wrapper.text()).not.toContain("They asked about tasks.");

        await wrapper.find("button").trigger("click");

        expect(wrapper.text()).toContain("They asked about tasks.");
        expect(wrapper.find("button").attributes("aria-expanded")).toBe("true");
    });
});
