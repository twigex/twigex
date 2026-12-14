// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/twigex/twigex/model"
)

func userInTimezone(settings map[string]any) model.User {
	return model.User{ID: "user-a", Role: model.SystemUserRoleId, Timezone: settings}
}

func TestAgentUserLocationFollowsTheUsersSetting(t *testing.T) {
	tests := []struct {
		name     string
		settings map[string]any
		want     string
	}{
		{"automatic", map[string]any{"useAutomaticTimezone": true, "automaticTimezone": "Europe/Riga", "manualTimezone": "Asia/Almaty"}, "Europe/Riga"},
		{"automatic as text", map[string]any{"useAutomaticTimezone": "true", "automaticTimezone": "Europe/Riga"}, "Europe/Riga"},
		{"manual", map[string]any{"useAutomaticTimezone": false, "automaticTimezone": "Europe/Riga", "manualTimezone": "Asia/Almaty"}, "Asia/Almaty"},
		{"empty", map[string]any{"useAutomaticTimezone": true, "automaticTimezone": ""}, "UTC"},
		{"unknown zone", map[string]any{"useAutomaticTimezone": false, "manualTimezone": "Mars/Base"}, "UTC"},
		{"never set", nil, "UTC"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := agentUserLocation(userInTimezone(test.settings)).String()
			if got != test.want {
				t.Errorf("want %s, got %s", test.want, got)
			}
		})
	}
}

func TestTheBrowsersTimeZoneComesBeforeTheSavedOne(t *testing.T) {
	user := userInTimezone(map[string]any{"useAutomaticTimezone": false, "manualTimezone": "Asia/Almaty"})

	tests := []struct {
		name     string
		timezone string
		want     string
	}{
		{"sent by the browser", "Europe/Riga", "Europe/Riga"},
		{"not sent", "", "Asia/Almaty"},
		{"the server's own zone", "Local", "Asia/Almaty"},
		{"unknown zone", "Mars/Base", "Asia/Almaty"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctx := withAgentClock(context.Background(), agentClockFor(user, test.timezone, "24h"))

			got := agentClockOf(ctx, user).location.String()
			if got != test.want {
				t.Errorf("want %s, got %s", test.want, got)
			}
		})
	}
}

func TestToolTimesAreInTheUsersTimeZone(t *testing.T) {
	riga, err := time.LoadLocation("Europe/Riga")
	if err != nil {
		t.Skip("time zone data is not installed")
	}

	sent := time.Date(2026, time.November, 17, 12, 5, 0, 0, time.UTC)

	got := agentTimeFromMilliseconds(sent.UnixMilli(), riga)
	if got != "2026-11-17 14:05" {
		t.Errorf("want the local time, got %q", got)
	}
}

func TestTheAgentIsToldToUseTheTwelveHourClock(t *testing.T) {
	user := userInTimezone(nil)
	now := time.Date(2026, time.November, 17, 15, 5, 0, 0, time.UTC)

	note := agentCurrentTimeNote(agentClockFor(user, "UTC", "12h"), now)

	if !strings.Contains(note, "Tuesday 17 November 2026, 3:05 PM (UTC)") || !strings.Contains(note, "12-hour clock") {
		t.Errorf("want the time and the clock on 12 hours, got %q", note)
	}
}

func TestTheAgentIsToldTheUsersDateAndTime(t *testing.T) {
	user := userInTimezone(map[string]any{"useAutomaticTimezone": true, "automaticTimezone": "Europe/Riga"})
	now := time.Date(2026, time.November, 17, 12, 5, 0, 0, time.UTC)

	note := agentCurrentTimeNote(agentClockOf(context.Background(), user), now)

	if !strings.Contains(note, "Tuesday 17 November 2026, 14:05 (Europe/Riga)") {
		t.Errorf("want the local date and time, got %q", note)
	}
}
