// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from "vitest";
import router from "@/router";
import ChatLayout from "@/views/Chat/ChatLayout.vue";

function chatLayoutOf(location) {
    const resolved = router.resolve(location);

    return resolved.matched.find((record) => record.components?.default === ChatLayout);
}

describe("chat pages", () => {
    it("share one layout, so the sidebar stays as it was between them", () => {
        const pages = [
            { name: "messages", params: { chatId: "channel-a" } },
            { name: "chat-agents", params: { threadId: "thread-a" } },
            { name: "chat-agents-manage" },
            { name: "meeting", params: { id: "meeting-a" } },
        ];

        for (const page of pages) {
            expect(chatLayoutOf(page), page.name).toBeDefined();
        }
    });

    it("keep their addresses", () => {
        expect(router.resolve({ name: "messages", params: { chatId: "c1" } }).path).toBe(
            "/chat/c1/messages",
        );
        expect(router.resolve({ name: "chat-agents", params: { threadId: "t1" } }).path).toBe(
            "/chat/agents/t1",
        );
        expect(router.resolve({ name: "meeting", params: { id: "m1" } }).path).toBe("/meeting/m1");
        expect(router.resolve("/chat/agents").name).toBe("chat-agents");
        expect(router.resolve("/chat/agents/manage").name).toBe("chat-agents-manage");
        expect(router.resolve("/chat").name).toBe("chat");
    });

    it("show chat as the open section", () => {
        const meeting = router.resolve({ name: "meeting", params: { id: "m1" } });

        expect(meeting.meta.section).toBe("chat");
    });
});
