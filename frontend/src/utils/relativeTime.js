// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

const MINUTE = 60;
const HOUR = 60 * MINUTE;
const DAY = 24 * HOUR;

const dayFormatters = new Map();

function calendarDay(seconds, timeZone) {
    if (!dayFormatters.has(timeZone)) {
        const formatter = new Intl.DateTimeFormat("en-CA", {
            timeZone,
            year: "numeric",
            month: "2-digit",
            day: "2-digit",
        });

        dayFormatters.set(timeZone, formatter);
    }

    return dayFormatters.get(timeZone).format(new Date(seconds * 1000));
}

function calendarYear(seconds, timeZone) {
    return calendarDay(seconds, timeZone).slice(0, 4);
}

export function isSameDay(firstSeconds, secondSeconds, timeZone) {
    return calendarDay(firstSeconds, timeZone) === calendarDay(secondSeconds, timeZone);
}

export function relativeTime(seconds, { now, timeZone, locale }) {
    const elapsed = now - seconds;
    const relative = new Intl.RelativeTimeFormat(locale, { numeric: "auto", style: "short" });

    if (elapsed < MINUTE) {
        return relative.format(0, "second");
    }

    if (elapsed < HOUR) {
        const minutes = Math.floor(elapsed / MINUTE);

        return relative.format(-minutes, "minute");
    }

    if (isSameDay(seconds, now, timeZone)) {
        const hours = Math.floor(elapsed / HOUR);

        return relative.format(-hours, "hour");
    }

    if (isSameDay(seconds, now - DAY, timeZone)) {
        return relative.format(-1, "day");
    }

    const sameYear = calendarYear(seconds, timeZone) === calendarYear(now, timeZone);

    const date = new Intl.DateTimeFormat(locale, {
        timeZone,
        day: "numeric",
        month: "short",
        year: sameYear ? undefined : "numeric",
    });

    return date.format(new Date(seconds * 1000));
}
