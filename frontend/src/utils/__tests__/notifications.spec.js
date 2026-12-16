// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { beforeEach, describe, it, expect } from "vitest";
import { setActivePinia, createPinia } from "pinia";
import { useUserStore } from "@/store/user";
import constructNotificationMessage, { postNotificationText } from "@/utils/notifications.js";

describe("postNotificationText", () => {
    it("prefixes the sender's handle", () => {
        expect(postNotificationText("ada.abele", "ping")).toBe("@ada.abele: ping");
    });

    it("omits the prefix rather than naming an unresolved sender", () => {
        for (const handle of [undefined, null, ""]) {
            expect(postNotificationText(handle, "ping")).toBe("ping");
        }
    });

    it("never invents a stand-in handle", () => {
        expect(postNotificationText(undefined, "ping")).not.toContain("@");
    });
});

describe("missed call notification", () => {
    const missedCall = {
        app: "chat",
        sender: "user-caller",
        details: { notificationType: "call_missed" },
    };

    beforeEach(() => {
        setActivePinia(createPinia());
        useUserStore().user = { id: "user-caller", name: "Anna", lastname: "Ozola" };
    });

    it("names the caller where no name is shown above it", () => {
        expect(constructNotificationMessage(missedCall, true)).toBe("Missed call from Anna Ozola");
    });

    it("does not repeat the caller under their name in the bell", () => {
        expect(constructNotificationMessage(missedCall)).toBe("Missed call");
    });
});
