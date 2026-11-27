// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from "vitest";
import { mount } from "@vue/test-utils";
import { TrashIcon } from "@heroicons/vue/24/outline";
import BaseButton from "@/components/BaseButton.vue";

describe("BaseButton", () => {
    it("draws a ghost button without a background, ring or shadow", () => {
        const w = mount(BaseButton, {
            props: { variant: "ghost", prependIcon: TrashIcon },
            attrs: { "aria-label": "Delete" },
        });

        const classes = w.find("button").classes();

        expect(classes).toContain("text-gray-400");
        expect(classes).not.toContain("shadow-sm");
        expect(classes.some((name) => name.startsWith("ring-"))).toBe(false);
        expect(classes.some((name) => /^bg-(?!gray-100)/.test(name))).toBe(false);
    });

    it("shows a clear focus ring on a ghost button, even with its own colours", () => {
        const w = mount(BaseButton, {
            props: { variant: "ghost", color: "text-gray-400 hover:text-red-600" },
            slots: { default: "Delete" },
        });

        expect(w.find("button").classes()).toContain("focus-visible:outline-indigo-600");
    });

    it("keeps the shadow on the other variants", () => {
        const w = mount(BaseButton, {
            props: { variant: "secondary" },
            slots: { default: "Save" },
        });

        expect(w.find("button").classes()).toContain("shadow-sm");
    });

    it("fades a disabled ghost button and ignores clicks", async () => {
        const w = mount(BaseButton, {
            props: { variant: "ghost", isDisabled: true },
            slots: { default: "Next" },
        });

        await w.find("button").trigger("click");

        expect(w.find("button").classes()).toContain("opacity-50");
        expect(w.emitted("click")).toBeUndefined();
    });
});
