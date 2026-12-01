// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/store"
)

type fakeToolNotificationStore struct {
	store.NotificationStore
	notifications []model.NotificationMessage
	receiverID    string
}

func (f *fakeToolNotificationStore) GetAllForReceiver(receiverID string) ([]model.NotificationMessage, error) {
	f.receiverID = receiverID

	return f.notifications, nil
}

func notificationToolOutput(t *testing.T, a *App, inputJSON string) []map[string]any {
	t.Helper()

	output, err := a.listMyNotificationsTool().Run(context.Background(), chatReader(), inputJSON)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	result := struct {
		Notifications []map[string]any `json:"notifications"`
	}{}

	err = json.Unmarshal([]byte(output), &result)
	if err != nil {
		t.Fatalf("decode %s: %v", output, err)
	}

	return result.Notifications
}

func newNotificationToolTestApp() (*App, *fakeToolNotificationStore) {
	a, _ := newToolTestApp()

	notifications := &fakeToolNotificationStore{
		notifications: []model.NotificationMessage{
			{ID: "n3", Sender: "user-b", App: model.AppChat, NotificationType: model.NOTIFICATION_CHANNEL_MENTION, ItemID: "team", Details: map[string]any{"post_id": "p2"}, CreatedAt: 3000},
			{ID: "n2", Sender: "user-b", App: model.AppProjects, NotificationType: model.NOTIFICATION_PROJECT_TASK_ASSIGNED, ReadAt: 2500, CreatedAt: 2000},
			{ID: "n1", Sender: "user-b", App: model.AppFiles, NotificationType: model.NOTIFICATION_FILE_SHARE, DeletedAt: 1500, CreatedAt: 1000},
		},
	}

	a.Store.Notifications = notifications

	return a, notifications
}

func TestListMyNotificationsShowsTheUsersOwnNewestFirst(t *testing.T) {
	a, notifications := newNotificationToolTestApp()

	rows := notificationToolOutput(t, a, `{}`)

	if notifications.receiverID != "user-a" {
		t.Errorf("want the user's own notifications, got those of %q", notifications.receiverID)
	}

	if len(rows) != 2 {
		t.Fatalf("want the two that are not deleted, got %v", rows)
	}

	mention := rows[0]
	if mention["type"] != model.NOTIFICATION_CHANNEL_MENTION || mention["from"] != "Janis Ozols" || mention["read"] != false {
		t.Errorf("want the unread mention from Janis first, got %v", mention)
	}

	details, _ := mention["details"].(map[string]any)
	if details["post_id"] != "p2" {
		t.Errorf("want the mention's message id, got %v", mention["details"])
	}
}

func TestListMyNotificationsCanShowOnlyUnreadOnes(t *testing.T) {
	a, _ := newNotificationToolTestApp()

	rows := notificationToolOutput(t, a, `{"unread_only":true}`)

	if len(rows) != 1 || rows[0]["type"] != model.NOTIFICATION_CHANNEL_MENTION {
		t.Errorf("want only the unread mention, got %v", rows)
	}
}

func TestListMyChannelsShowsUnreadMessagesAndMentions(t *testing.T) {
	a, _ := newToolTestApp(viewChannels)
	channels := a.Store.Channels.(*fakeToolChannelStore)

	team := channels.channels["team"]
	team.MessageCount = 12
	team.ChannelMembers = []model.ChannelMember{
		{UserID: "user-a", MsgCount: 9, MentionCount: 2},
		{UserID: "user-b", MsgCount: 12},
	}
	channels.channels["team"] = team

	output, err := a.listMyChannelsTool().Run(context.Background(), chatReader(), `{}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	listed := []agentChannel{}

	err = json.Unmarshal([]byte(output), &listed)
	if err != nil {
		t.Fatalf("decode %s: %v", output, err)
	}

	if len(listed) != 1 || listed[0].Unread != 3 || listed[0].Mentions != 2 {
		t.Errorf("want 3 unread and 2 mentions in Team, got %+v", listed)
	}
}
