// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, it, expect } from "vitest";
import { isSameDay, relativeTime } from "@/utils/relativeTime.js";

// 16 Dec 2026, 12:00 in Riga (10:00 UTC).
const now = Date.UTC(2026, 11, 16, 10, 0) / 1000;
const options = { now, timeZone: "Europe/Riga", locale: "en" };

const MINUTE = 60;
const HOUR = 60 * MINUTE;

describe("relativeTime", () => {
    it("says now for the last minute", () => {
        expect(relativeTime(now - 20, options)).toBe("now");
    });

    it("counts minutes within the hour", () => {
        expect(relativeTime(now - 5 * MINUTE, options)).toBe("5 min. ago");
    });

    it("counts hours earlier the same day", () => {
        expect(relativeTime(now - 3 * HOUR, options)).toBe("3 hr. ago");
    });

    it("says yesterday for the day before", () => {
        expect(relativeTime(now - 14 * HOUR, options)).toBe("yesterday");
    });

    it("shows a short date for older ones", () => {
        expect(relativeTime(now - 5 * 24 * HOUR, options)).toBe("Dec 11");
    });

    it("adds the year once it is not this year", () => {
        const lastYear = Date.UTC(2025, 10, 3, 10, 0) / 1000;

        expect(relativeTime(lastYear, options)).toBe("Nov 3, 2025");
    });

    it("follows the user's time zone for what counts as today", () => {
        const justAfterMidnightInRiga = Date.UTC(2026, 11, 15, 22, 30) / 1000;

        expect(isSameDay(justAfterMidnightInRiga, now, "Europe/Riga")).toBe(true);
        expect(isSameDay(justAfterMidnightInRiga, now, "UTC")).toBe(false);
    });
});
