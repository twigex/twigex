// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import AgentApprovalCard from "@/components/Agents/AgentApprovalCard.vue";

function approval(details) {
    return {
        tool_call_id: "call-1",
        tool_name: "post_message",
        details,
    };
}

describe("AgentApprovalCard", () => {
    it("shows what the agent wants to do", () => {
        const wrapper = mount(AgentApprovalCard, {
            props: {
                agentName: "Report writer",
                approval: approval([
                    { field: "channel_id", value: "sales", not_found: false },
                    { field: "text", value: "Weekly summary", not_found: false },
                ]),
            },
        });

        expect(wrapper.text()).toContain("Report writer asks to:");
        expect(wrapper.text()).toContain("Post and reply to messages");
        expect(wrapper.text()).toContain("Channel");
        expect(wrapper.text()).toContain("sales");
        expect(wrapper.text()).toContain("Weekly summary");
        expect(wrapper.text()).not.toContain("not found");
    });

    it("says when something could not be found", () => {
        const wrapper = mount(AgentApprovalCard, {
            props: {
                approval: approval([{ field: "channel_id", value: "ch-1", not_found: true }]),
            },
        });

        expect(wrapper.text()).toContain("not found");
    });

    it("shows yes or no only for the private field", () => {
        const wrapper = mount(AgentApprovalCard, {
            props: {
                approval: approval([
                    { field: "private", value: "true", not_found: false },
                    { field: "text", value: "true", not_found: false },
                ]),
            },
        });

        const values = wrapper.findAll("dd").map((item) => item.text());

        expect(values).toEqual(["Yes", "true"]);
    });

    it("shows yes or no for whether a new table has subtasks", () => {
        const wrapper = mount(AgentApprovalCard, {
            props: {
                approval: {
                    tool_call_id: "call-1",
                    tool_name: "create_table",
                    details: [
                        { field: "name", value: "Leads", not_found: false },
                        { field: "with_subtasks", value: "false", not_found: false },
                    ],
                },
            },
        });

        expect(wrapper.text()).toContain("Create tables");
        expect(wrapper.text()).toContain("Subtasks");
        expect(wrapper.findAll("dd").map((item) => item.text())).toEqual(["Leads", "No"]);
    });

    it("names the chart type a new chart will have", () => {
        const wrapper = mount(AgentApprovalCard, {
            props: {
                approval: {
                    tool_call_id: "call-1",
                    tool_name: "create_chart",
                    details: [
                        { field: "name", value: "Orders by status", not_found: false },
                        { field: "chart_type", value: "bar", not_found: false },
                        { field: "measures", value: "orders.count", not_found: false },
                    ],
                },
            },
        });

        expect(wrapper.text()).toContain("Create charts");
        expect(wrapper.text()).toContain("Chart type");
        expect(wrapper.findAll("dd").map((item) => item.text())).toEqual([
            "Orders by status",
            "Bar Chart",
            "orders.count",
        ]);
    });

    it("sends the decision", async () => {
        const wrapper = mount(AgentApprovalCard, {
            props: { approval: approval([]) },
        });

        const buttons = wrapper.findAll("button");

        await buttons[0].trigger("click");
        await buttons[1].trigger("click");

        expect(wrapper.emitted("decline")).toHaveLength(1);
        expect(wrapper.emitted("approve")).toHaveLength(1);
    });

    it("cannot be decided twice while a decision is being sent", () => {
        const wrapper = mount(AgentApprovalCard, {
            props: { approval: approval([]), deciding: true },
        });

        const buttons = wrapper.findAll("button");

        expect(buttons[0].attributes("disabled")).toBeDefined();
        expect(buttons[1].attributes("disabled")).toBeDefined();
    });

    it("lets the user move between several requests", async () => {
        const wrapper = mount(AgentApprovalCard, {
            props: {
                approval: approval([]),
                position: 1,
                total: 3,
            },
        });

        const previous = wrapper.find('button[aria-label="Previous request"]');
        const next = wrapper.find('button[aria-label="Next request"]');

        expect(wrapper.text()).toContain("1 of 3");
        expect(wrapper.text()).not.toContain("Needs approval");
        expect(previous.attributes("disabled")).toBeDefined();
        expect(next.attributes("disabled")).toBeUndefined();

        await next.trigger("click");

        expect(wrapper.emitted("next")).toHaveLength(1);
        expect(wrapper.text()).toContain("Approve all (3)");
    });

    it("shows no pager for a single request", () => {
        const wrapper = mount(AgentApprovalCard, {
            props: { approval: approval([]) },
        });

        expect(wrapper.text()).toContain("Needs approval");
        expect(wrapper.find('button[aria-label="Next request"]').exists()).toBe(false);
        expect(wrapper.text()).not.toContain("Approve all");
    });

    it("shows unassigning a task in words", () => {
        const wrapper = mount(AgentApprovalCard, {
            props: {
                approval: approval([{ field: "assignee_id", value: "none", not_found: false }]),
            },
        });

        expect(wrapper.find("dd").text()).toBe("Nobody (unassign)");
    });

    it("shows a relation's cardinality in words", () => {
        const wrapper = mount(AgentApprovalCard, {
            props: {
                approval: approval([
                    { field: "cardinality", value: "many_to_one", not_found: false },
                ]),
            },
        });

        expect(wrapper.find("dd").text()).toBe("Many to one");
    });
});
