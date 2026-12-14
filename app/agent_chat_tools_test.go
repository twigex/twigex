// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/twigex/twigex/config"
	"github.com/twigex/twigex/internal/agents"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/store"
)

type fakeToolChannelStore struct {
	store.ChannelStore
	channels map[string]model.Channel
}

func (f *fakeToolChannelStore) Get(channelID string) (*model.Channel, error) {
	channel, found := f.channels[channelID]
	if !found {
		return nil, errors.New("not found")
	}

	return &channel, nil
}

func (f *fakeToolChannelStore) IsMember(channelID, userID string) (bool, error) {
	channel := f.channels[channelID]

	for _, member := range channel.ChannelMembers {
		if member.UserID == userID {
			return true, nil
		}
	}

	return false, nil
}

func (f *fakeToolChannelStore) GetAllForUser(userID string) ([]model.Channel, error) {
	result := []model.Channel{}

	for _, channel := range f.channels {
		isMember, _ := f.IsMember(channel.ID, userID)
		if isMember {
			result = append(result, channel)
		}
	}

	return result, nil
}

type fakeToolPostStore struct {
	store.PostStore
	posts           map[string][]model.Post
	searchUserIDs   []string
	searchAuthorIDs []string
	searchTotal     int
	countCalls      int
}

func (f *fakeToolPostStore) GetAllForChannel(_ context.Context, channelID, _, _ string) (*model.PostResponse, error) {
	return &model.PostResponse{Posts: f.posts[channelID]}, nil
}

func (f *fakeToolPostStore) SearchForUser(_ context.Context, userID string, _ string, authorID string, _ int) ([]model.Post, error) {
	f.searchUserIDs = append(f.searchUserIDs, userID)
	f.searchAuthorIDs = append(f.searchAuthorIDs, authorID)

	return f.posts["team"], nil
}

func (f *fakeToolPostStore) CountSearchForUser(_ context.Context, _ string, _ string, _ string) (int, error) {
	f.countCalls++

	return f.searchTotal, nil
}

type fakeToolUserStore struct {
	store.UserStore
}

func (f fakeToolUserStore) GetByIDs(ids []string) ([]model.User, error) {
	names := map[string]model.User{
		"user-a": {ID: "user-a", Name: "Anna", LastName: "Kalnina"},
		"user-b": {ID: "user-b", Name: "Janis", LastName: "Ozols"},
	}

	users := []model.User{}

	for _, id := range ids {
		users = append(users, names[id])
	}

	return users, nil
}

func newToolTestApp(permissions ...string) (*App, *fakeToolPostStore) {
	channels := &fakeToolChannelStore{
		channels: map[string]model.Channel{
			"team": {
				ID:             "team",
				Type:           model.ChannelTypePublic,
				DisplayName:    "Team",
				ChannelMembers: []model.ChannelMember{{UserID: "user-a"}, {UserID: "user-b"}},
			},
			"board": {
				ID:             "board",
				Type:           model.ChannelTypePrivate,
				DisplayName:    "Board",
				ChannelMembers: []model.ChannelMember{{UserID: "user-b"}},
			},
		},
	}

	posts := &fakeToolPostStore{
		posts: map[string][]model.Post{
			"team": {
				{ID: "p2", UserID: "user-b", ChannelID: "team", Message: "Second", CreatedAt: 2000},
				{ID: "p-deleted", UserID: "user-b", ChannelID: "team", Message: "Gone", CreatedAt: 1500, DeletedAt: 1600},
				{ID: "p1", UserID: "user-a", ChannelID: "team", Message: "First", CreatedAt: 1000},
			},
			"board": {
				{ID: "secret", UserID: "user-b", ChannelID: "board", Message: "Salaries", CreatedAt: 1000},
			},
		},
	}

	a := &App{
		Store: store.Store{
			Channels: channels,
			Posts:    posts,
			User:     fakeToolUserStore{},
			Roles:    fakeArchiveRoleStore{permissions: permissions},
		},
		ConfigStore: config.ConfigStore{
			Config: &model.ServerConfig{
				SqlSettings:     model.SqlSettings{QueryTimeout: model.NewInt(25)},
				ChannelSettings: model.ChannelSettings{LinkPreviews: model.NewBool(false)},
			},
		},
	}

	return a, posts
}

func chatReader() model.User {
	return model.User{ID: "user-a", Role: model.SystemUserRoleId}
}

var viewChannels = model.ChatPermissions.PermissionViewChannels.Id

func TestAgentChatToolsNeedChatAccess(t *testing.T) {
	a, _ := newToolTestApp()

	tools := []struct {
		name string
		run  func() (string, error)
	}{
		{"list", func() (string, error) {
			return a.listMyChannelsTool().Run(context.Background(), chatReader(), `{}`)
		}},
		{"read", func() (string, error) {
			return a.readChannelMessagesTool().Run(context.Background(), chatReader(), `{"channel_id":"team"}`)
		}},
		{"search", func() (string, error) {
			return a.searchMessagesTool().Run(context.Background(), chatReader(), `{"text":"First"}`)
		}},
	}

	for _, tool := range tools {
		t.Run(tool.name, func(t *testing.T) {
			_, err := tool.run()
			if !errors.Is(err, errAgentToolNoPermission) {
				t.Fatalf("want no chat access, got %v", err)
			}
		})
	}
}

func TestListMyChannelsShowsOnlyMemberChannels(t *testing.T) {
	a, _ := newToolTestApp(viewChannels)

	output, err := a.listMyChannelsTool().Run(context.Background(), chatReader(), `{}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !strings.Contains(output, `"Team"`) {
		t.Errorf("want the Team channel, got %s", output)
	}

	if strings.Contains(output, "Board") {
		t.Errorf("want no Board channel, got %s", output)
	}
}

func TestReadChannelMessagesOldestFirstWithoutDeleted(t *testing.T) {
	a, _ := newToolTestApp(viewChannels)

	output, err := a.readChannelMessagesTool().Run(context.Background(), chatReader(), `{"channel_id":"team"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	firstIndex := strings.Index(output, "First")
	secondIndex := strings.Index(output, "Second")

	if firstIndex < 0 || secondIndex < 0 || firstIndex > secondIndex {
		t.Errorf("want First before Second, got %s", output)
	}

	if strings.Contains(output, "Gone") {
		t.Errorf("want deleted messages left out, got %s", output)
	}

	if !strings.Contains(output, "Janis Ozols") {
		t.Errorf("want author names, got %s", output)
	}
}

func TestReadChannelMessagesFromAnotherChannelIsNotFound(t *testing.T) {
	a, _ := newToolTestApp(viewChannels)

	_, err := a.readChannelMessagesTool().Run(context.Background(), chatReader(), `{"channel_id":"board"}`)
	if !errors.Is(err, errAgentToolNotFound) {
		t.Fatalf("want not found, got %v", err)
	}

	_, err = a.readChannelMessagesTool().Run(context.Background(), chatReader(), `{"channel_id":"missing"}`)
	if !errors.Is(err, errAgentToolNotFound) {
		t.Fatalf("want the same not found for a missing channel, got %v", err)
	}
}

func TestSearchMessagesRunsAsTheCaller(t *testing.T) {
	a, posts := newToolTestApp(viewChannels)

	output, err := a.searchMessagesTool().Run(context.Background(), chatReader(), `{"text":"First"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(posts.searchUserIDs) != 1 || posts.searchUserIDs[0] != "user-a" {
		t.Errorf("want the search to run for user-a, got %v", posts.searchUserIDs)
	}

	if !strings.Contains(output, `"channel":"Team"`) {
		t.Errorf("want channel names in results, got %s", output)
	}
}

func TestSearchMessagesNeedsSomeText(t *testing.T) {
	a, _ := newToolTestApp(viewChannels)

	_, err := a.searchMessagesTool().Run(context.Background(), chatReader(), `{"text":" a "}`)
	if err == nil {
		t.Fatal("want an error for a one-letter search")
	}
}

func TestSearchMessagesByTheUsersOwnMessages(t *testing.T) {
	a, posts := newToolTestApp(viewChannels)

	_, err := a.searchMessagesTool().Run(context.Background(), chatReader(), `{"author_id":"me"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(posts.searchAuthorIDs) != 1 || posts.searchAuthorIDs[0] != "user-a" {
		t.Errorf("want me read as the user's own id, got %v", posts.searchAuthorIDs)
	}
}

func TestSearchMessagesCountsAShortResultWithoutAQuery(t *testing.T) {
	a, posts := newToolTestApp(viewChannels)

	output, err := a.searchMessagesTool().Run(context.Background(), chatReader(), `{"author_id":"me"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !strings.Contains(output, `"total":3`) || posts.countCalls != 0 {
		t.Errorf("want the found messages counted without a count query, got %s and %d queries", output, posts.countCalls)
	}
}

func TestSearchMessagesCountsAllMatchesOfAFullPage(t *testing.T) {
	a, posts := newToolTestApp(viewChannels)

	page := []model.Post{}

	for index := range agentToolSearchLimit {
		post := model.Post{ID: fmt.Sprint("p", index), UserID: "user-a", ChannelID: "team", Message: "Hello", CreatedAt: int64(1000 + index)}
		page = append(page, post)
	}

	posts.posts["team"] = page
	posts.searchTotal = 312

	output, err := a.searchMessagesTool().Run(context.Background(), chatReader(), `{"author_id":"me"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !strings.Contains(output, `"total":312`) {
		t.Errorf("want every match counted, got %s", output)
	}
}

func TestSearchMessagesWithoutFiltersCoversEveryMessage(t *testing.T) {
	a, posts := newToolTestApp(viewChannels)

	output, err := a.searchMessagesTool().Run(context.Background(), chatReader(), `{}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if len(posts.searchAuthorIDs) != 1 || posts.searchAuthorIDs[0] != "" || !strings.Contains(output, `"total":3`) {
		t.Errorf("want every message the user can see counted, got %s", output)
	}
}

func agentToolNames(tools []agents.Tool) []string {
	names := []string{}

	for _, tool := range tools {
		names = append(names, tool.Definition().Name)
	}

	return names
}

func TestAgentToolsFollowDefaultsUnlessOverridden(t *testing.T) {
	a, _ := newToolTestApp()

	defaults := agentToolNames(a.agentToolsFor(map[string]bool{}))

	if !slices.Contains(defaults, "search_messages") {
		t.Errorf("want read tools on by default, got %v", defaults)
	}

	if slices.Contains(defaults, "post_message") {
		t.Errorf("want tools that change data off by default, got %v", defaults)
	}

	overrides := map[string]bool{
		"search_messages":      false,
		"post_message":         true,
		"tool_from_the_future": true,
	}

	changed := agentToolNames(a.agentToolsFor(overrides))

	if slices.Contains(changed, "search_messages") {
		t.Errorf("want search switched off, got %v", changed)
	}

	if !slices.Contains(changed, "post_message") {
		t.Errorf("want post_message switched on, got %v", changed)
	}

	if len(changed) != len(defaults) {
		t.Errorf("want one tool swapped for another and the unknown one ignored, got %v", changed)
	}
}

func TestEveryToolThatChangesDataIsOffByDefault(t *testing.T) {
	a, _ := newToolTestApp()

	for _, entry := range a.agentToolList() {
		if entry.changesData && entry.onByDefault {
			t.Errorf("%s changes data but is on by default", entry.tool.Definition().Name)
		}
	}
}
