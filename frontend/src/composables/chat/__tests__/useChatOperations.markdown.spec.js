// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, it, expect, beforeEach } from "vitest";
import { setActivePinia, createPinia } from "pinia";
import useChatOperations from "@/composables/chat/useChatOperations";

let renderMarkdown;

function emptyLinesIn(html) {
    const container = document.createElement("div");

    container.innerHTML = html;

    const spacers = [...container.querySelectorAll(":scope > .md-blank-lines")];

    return spacers.map((spacer) => spacer.querySelectorAll("br").length);
}

beforeEach(() => {
    setActivePinia(createPinia());
    ({ renderMarkdown } = useChatOperations());
});

describe("renderMarkdown blank lines", () => {
    it("keeps a single newline as a line break, with no empty line", () => {
        const html = renderMarkdown("Checking files\nThen tasks");

        expect(html).toContain("Checking files<br>Then tasks");
        expect(emptyLinesIn(html)).toEqual([]);
    });

    it("draws each blank line between paragraphs as one empty line", () => {
        expect(emptyLinesIn(renderMarkdown("Checking files\n\nThen tasks"))).toEqual([1]);
        expect(emptyLinesIn(renderMarkdown("Checking files\n\n\n\nThen tasks"))).toEqual([3]);
    });

    it("draws blank lines around a list too", () => {
        const html = renderMarkdown("Found:\n\n- one\n- two\n\nDone");

        expect(emptyLinesIn(html)).toEqual([1, 1]);
    });

    it("leaves blank lines inside a code block as they are", () => {
        const html = renderMarkdown("```\nfirst\n\n\nsecond\n```");

        expect(html).toContain("first\n\n\nsecond");
        expect(html).not.toContain(" ");
    });

    it("reads Windows line endings the same way", () => {
        expect(emptyLinesIn(renderMarkdown("Checking files\r\n\r\nThen tasks"))).toEqual([1]);
    });

    it("drops blank lines at the start and end of a message", () => {
        expect(emptyLinesIn(renderMarkdown("\n\nChecking files\n\n\n"))).toEqual([]);
    });

    it("keeps spaces at the start of a line as text, not code", () => {
        const html = renderMarkdown("\n    indented line\nText\n        more indented");

        expect(html).not.toContain("<pre");
        expect(html).toContain("    indented line<br>Text<br>        more indented");
    });

    it("still makes code from a fenced block, keeping its indent", () => {
        const html = renderMarkdown("```\n    indented code\n```");

        expect(html).toContain("<pre");
        expect(html).toContain("    indented code");
    });

    it("still nests an indented list item", () => {
        const html = renderMarkdown("- item\n    - nested item");

        expect(html).toContain("<li>item<ul>");
    });
});
