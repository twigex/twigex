// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package sqlstore

import (
	"context"
	"testing"

	"github.com/twigex/twigex/model"
)

func seedSearchPost(t *testing.T, channelID, userID, message string, createdAt, deletedAt int64) string {
	t.Helper()

	id := model.NewID()

	mustExec(t,
		`INSERT INTO posts (id, user_id, channel_id, reply_id, message, type, created_at, updated_at, deleted_at)
		 VALUES (?, ?, ?, '', ?, '', ?, ?, ?)`,
		id, userID, channelID, message, createdAt, createdAt, deletedAt,
	)

	return id
}

func TestSearchForUserFindsOnlyTheirChannels(t *testing.T) {
	db := requireDB(t)
	cleanTables(t, "posts", "channels", "channel_members")

	repo := &postRepository{Db: db}
	userA := model.NewID()
	userB := model.NewID()

	ownChannel := seedChannel(t, db)
	otherChannel := seedChannel(t, db)

	seedChannelMember(t, db, ownChannel, userA, true, 0, 0)
	seedChannelMember(t, db, otherChannel, userB, true, 0, 0)

	older := seedSearchPost(t, ownChannel, userB, "Budget draft for Q3", 100, 0)
	newer := seedSearchPost(t, ownChannel, userA, "The budget is approved", 200, 0)
	seedSearchPost(t, ownChannel, userA, "Old budget, removed", 300, 400)
	seedSearchPost(t, otherChannel, userB, "Secret budget numbers", 500, 0)
	seedSearchPost(t, ownChannel, userA, "Lunch plans", 600, 0)

	posts, err := repo.SearchForUser(context.Background(), userA, "budget", 10)
	if err != nil {
		t.Fatalf("SearchForUser: %v", err)
	}

	if len(posts) != 2 {
		t.Fatalf("want 2 posts, got %d: %+v", len(posts), posts)
	}

	if posts[0].ID != newer || posts[1].ID != older {
		t.Errorf("want the newest match first")
	}
}

func TestSearchForUserMatchesPercentLiterally(t *testing.T) {
	db := requireDB(t)
	cleanTables(t, "posts", "channels", "channel_members")

	repo := &postRepository{Db: db}
	user := model.NewID()
	channel := seedChannel(t, db)

	seedChannelMember(t, db, channel, user, true, 0, 0)
	seedSearchPost(t, channel, user, "Growth was 50% this year", 100, 0)
	seedSearchPost(t, channel, user, "Growth was 50 points", 200, 0)

	posts, err := repo.SearchForUser(context.Background(), user, "50%", 10)
	if err != nil {
		t.Fatalf("SearchForUser: %v", err)
	}

	if len(posts) != 1 {
		t.Fatalf("want 1 post, got %d", len(posts))
	}
}
