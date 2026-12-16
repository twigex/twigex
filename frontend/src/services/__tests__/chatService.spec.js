// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, it, expect, vi, afterEach } from "vitest";
import chatService from "@/services/chatService";

afterEach(() => {
    vi.unstubAllGlobals();
    document.cookie = "tw_csrf=; expires=Thu, 01 Jan 1970 00:00:00 GMT";
});

describe("chatService.endCallOnPageLeave", () => {
    it("sends the end-call request as a keepalive fetch that outlives the page", () => {
        const fetchMock = vi.fn(() => Promise.resolve(new Response(null)));

        vi.stubGlobal("fetch", fetchMock);
        document.cookie = "tw_csrf=token-123";

        chatService.endCallOnPageLeave("channel-1");

        expect(fetchMock).toHaveBeenCalledTimes(1);

        const [url, options] = fetchMock.mock.calls[0];

        expect(url).toBe("/api/channels/channel-1/call/end");
        expect(options.method).toBe("POST");
        expect(options.keepalive).toBe(true);
        expect(options.headers["X-CSRF-TOKEN"]).toBe("token-123");
    });
});
