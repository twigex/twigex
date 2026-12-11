// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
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

func TestTheAgentIsToldTheUsersDateAndTime(t *testing.T) {
	user := userInTimezone(map[string]any{"useAutomaticTimezone": true, "automaticTimezone": "Europe/Riga"})
	now := time.Date(2026, time.November, 17, 12, 5, 0, 0, time.UTC)

	note := agentCurrentTimeNote(user, now)

	if !strings.Contains(note, "Tuesday 17 November 2026, 14:05 (Europe/Riga)") {
		t.Errorf("want the local date and time, got %q", note)
	}
}

func TestMeetingStartIsReadInTheUsersTimezone(t *testing.T) {
	riga, err := time.LoadLocation("Europe/Riga")
	if err != nil {
		t.Skip("time zone data is not installed")
	}

	now := time.Date(2026, time.November, 17, 12, 0, 0, 0, time.UTC)

	start, err := readAgentMeetingStart("2026-11-18 10:00", riga, now)
	if err != nil {
		t.Fatalf("readAgentMeetingStart: %v", err)
	}

	want := time.Date(2026, time.November, 18, 8, 0, 0, 0, time.UTC).Unix()
	if start != want {
		t.Errorf("want %d, got %d", want, start)
	}
}

func TestMeetingStartMustBeAFutureTime(t *testing.T) {
	now := time.Date(2026, time.November, 17, 12, 0, 0, 0, time.UTC)

	tests := []string{"2026-11-17 11:00", "2026-11-17 12:00", "tomorrow at ten", "2026-11-18"}

	for _, text := range tests {
		_, err := readAgentMeetingStart(text, time.UTC, now)
		if err == nil {
			t.Errorf("want %q refused", text)
		}
	}
}

func TestMeetingDurationStaysWithinADay(t *testing.T) {
	duration, err := readAgentMeetingDuration(0, 45)
	if err != nil || duration != 45 {
		t.Errorf("want the fallback 45, got %d, %v", duration, err)
	}

	for _, minutes := range []int{-5, 1441} {
		_, err := readAgentMeetingDuration(minutes, 60)
		if err == nil {
			t.Errorf("want %d minutes refused", minutes)
		}
	}
}

func TestMeetingToolsNeedChatAccess(t *testing.T) {
	a, _ := newToolTestApp()

	tools := []agentFuncTool{
		a.listMyMeetingsTool(),
		a.scheduleMeetingTool(),
		a.updateMeetingTool(),
		a.cancelMeetingTool(),
	}

	for _, tool := range tools {
		_, err := tool.Run(context.Background(), chatReader(), `{"meeting_id":"m1"}`)
		if !errors.Is(err, errAgentToolNoPermission) {
			t.Errorf("%s: want no chat access, got %v", tool.Definition().Name, err)
		}
	}
}

func TestScheduleMeetingRefusesAPastStartBeforeSaving(t *testing.T) {
	a, _ := newToolTestApp(viewChannels)

	_, err := a.scheduleMeetingTool().Run(context.Background(), chatReader(), `{"channel_id":"team","title":"Sync","start":"2020-01-01 10:00"}`)
	if err == nil || !strings.Contains(err.Error(), "future") {
		t.Fatalf("want a past start refused, got %v", err)
	}
}

func TestUpdateMeetingNeedsSomethingToChange(t *testing.T) {
	a, _ := newToolTestApp(viewChannels)

	_, err := a.updateMeetingTool().Run(context.Background(), chatReader(), `{"meeting_id":"m1"}`)
	if err == nil || !strings.Contains(err.Error(), "at least one") {
		t.Fatalf("want a request for a change, got %v", err)
	}
}

func TestMeetingToolsThatChangeDataWaitForApproval(t *testing.T) {
	a, _ := newToolTestApp()

	for _, entry := range a.agentMeetingTools() {
		name := entry.tool.Definition().Name
		readOnly := name == "list_my_meetings"

		if entry.changesData == readOnly {
			t.Errorf("%s: want changesData %v", name, !readOnly)
		}
	}
}

func TestScheduleMeetingRefusesADirectMessage(t *testing.T) {
	a, _ := newToolTestApp(viewChannels)

	channels := a.Store.Channels.(*fakeToolChannelStore)
	channels.channels["dm"] = model.Channel{
		ID:             "dm",
		Type:           model.ChannelTypeDirect,
		ChannelMembers: []model.ChannelMember{{UserID: "user-a"}, {UserID: "user-b"}},
	}

	_, err := a.scheduleMeetingTool().Run(context.Background(), chatReader(), `{"channel_id":"dm","title":"Sync","start":"2099-01-01 10:00"}`)
	if err == nil || !strings.Contains(err.Error(), "direct message") {
		t.Fatalf("want a direct message refused, got %v", err)
	}
}
