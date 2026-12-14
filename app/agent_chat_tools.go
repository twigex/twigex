// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/tlog"
)

const (
	agentToolSearchLimit     = 25
	agentToolSearchMinLength = 2
	agentToolSearchMaxLength = 200
	agentToolPeopleLimit     = 10
)

type agentChannel struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Unread   int64  `json:"unread,omitempty"`
	Mentions int64  `json:"mentions,omitempty"`
}

type agentChatMessage struct {
	ID        string `json:"id"`
	ChannelID string `json:"channel_id,omitempty"`
	Channel   string `json:"channel,omitempty"`
	Author    string `json:"author"`
	Time      string `json:"time"`
	Text      string `json:"text"`
	ReplyTo   string `json:"reply_to,omitempty"`
}

type agentPerson struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Username string `json:"username"`
}

func (a *App) agentChatTools() []agentTool {
	return []agentTool{
		{tool: a.listMyChannelsTool(), onByDefault: true},
		{tool: a.readChannelMessagesTool(), onByDefault: true},
		{tool: a.searchMessagesTool(), onByDefault: true},
		{tool: a.listChannelMembersTool(), onByDefault: true},
		{tool: a.findPeopleTool(), onByDefault: true},
		{tool: a.createChannelTool(), onByDefault: false, changesData: true},
		{tool: a.postMessageTool(), onByDefault: false, changesData: true},
		{tool: a.sendDirectMessageTool(), onByDefault: false, changesData: true},
		{tool: a.addChannelMembersTool(), onByDefault: false, changesData: true},
	}
}

func (a *App) agentChannelsFor(user model.User) ([]agentChannel, error) {
	channels, appErr := a.GetChannelAndDMList(user, "")
	if appErr != nil {
		return nil, errAgentToolFailed
	}

	memberIDs := []string{}

	for _, channel := range channels {
		if channel.Type != model.ChannelTypeDirect {
			continue
		}

		for _, member := range channel.ChannelMembers {
			if member.UserID != user.ID {
				memberIDs = append(memberIDs, member.UserID)
			}
		}
	}

	names := a.agentUserNames(uniqueValues(memberIDs))
	result := []agentChannel{}

	for _, channel := range channels {
		agentChannel := agentChannel{
			ID:   channel.ID,
			Name: channel.DisplayName,
			Type: agentChannelType(channel.Type),
		}

		if channel.Type == model.ChannelTypeDirect {
			agentChannel.Name = directChannelName(channel, user.ID, names)
		}

		for _, member := range channel.ChannelMembers {
			if member.UserID != user.ID {
				continue
			}

			agentChannel.Unread = max(channel.MessageCount-member.MsgCount, 0)
			agentChannel.Mentions = member.MentionCount
		}

		result = append(result, agentChannel)
	}

	return result, nil
}

func agentChannelType(channelType string) string {
	switch channelType {
	case model.ChannelTypePublic:
		return "public"
	case model.ChannelTypePrivate:
		return "private"
	case model.ChannelTypeDirect:
		return "direct message"
	default:
		return "other"
	}
}

func directChannelName(channel model.Channel, currentUserID string, names map[string]string) string {
	otherNames := []string{}

	for _, member := range channel.ChannelMembers {
		if member.UserID == currentUserID {
			continue
		}

		otherNames = append(otherNames, names[member.UserID])
	}

	if len(otherNames) == 0 {
		return "yourself"
	}

	return strings.Join(otherNames, ", ")
}

func (a *App) agentChatMessages(posts []model.Post, channelNames map[string]string, location *time.Location) []agentChatMessage {
	authorIDs := []string{}

	for _, post := range posts {
		authorIDs = append(authorIDs, post.UserID)
	}

	names := a.agentUserNames(uniqueValues(authorIDs))
	messages := []agentChatMessage{}

	for _, post := range posts {
		if post.DeletedAt != 0 {
			continue
		}

		message := agentChatMessage{
			ID:      post.ID,
			Author:  names[post.UserID],
			Time:    agentTimeFromMilliseconds(post.CreatedAt, location),
			Text:    shortenForAgent(post.Message),
			ReplyTo: post.ReplyID,
		}

		if channelNames != nil {
			message.ChannelID = post.ChannelID
			message.Channel = channelNames[post.ChannelID]
		}

		messages = append(messages, message)
	}

	return messages
}

func (a *App) listMyChannelsTool() agentFuncTool {
	return newAgentTool(
		"list_my_channels",
		"Lists the chat channels and direct messages the user is a member of, with their ids, and how many unread messages and unread mentions of the user each has. Use it to find a channel id or what the user has not read yet.",
		objectSchema(map[string]any{}),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ChatPermissions.PermissionViewChannels)
			if err != nil {
				return "", err
			}

			channels, err := a.agentChannelsFor(user)
			if err != nil {
				return "", err
			}

			return toolOutput(channels)
		},
	)
}

func (a *App) readChannelMessagesTool() agentFuncTool {
	type input struct {
		ChannelID       string `json:"channel_id"`
		BeforeMessageID string `json:"before_message_id"`
	}

	return newAgentTool(
		"read_channel_messages",
		"Reads the latest 30 messages of one chat channel the user is a member of, oldest first. To read further back, pass the id of the oldest message you have as before_message_id. reply_to is the id of the message a message answers.",
		objectSchema(map[string]any{
			"channel_id":        textField("The channel id from list_my_channels."),
			"before_message_id": textField("Optional. Read the messages written before this message."),
		}, "channel_id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ChatPermissions.PermissionViewChannels)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			channelID, err := requireToolText(values.ChannelID, "channel_id")
			if err != nil {
				return "", err
			}

			direction := ""
			if values.BeforeMessageID != "" {
				direction = "previous"
			}

			response, appErr := a.GetChannelPosts(ctx, user, channelID, direction, values.BeforeMessageID)
			if appErr != nil {
				return "", errAgentToolNotFound
			}

			posts := slices.Clone(response.Posts)
			slices.Reverse(posts)

			return toolOutput(a.agentChatMessages(posts, nil, agentClockOf(ctx, user).location))
		},
	)
}

func (a *App) searchMessagesTool() agentFuncTool {
	type input struct {
		Text     string `json:"text"`
		AuthorID string `json:"author_id"`
	}

	return newAgentTool(
		"search_messages",
		"Searches chat messages for a word or phrase, by a person, or both, only in channels the user is a member of. Returns how many match in total and up to 25 of them, newest first, so use it to count messages too. With neither, it covers every message the user can see.",
		objectSchema(map[string]any{
			"text":      textField("The word or phrase to look for. Matching ignores letter case."),
			"author_id": textField(`Only messages by this person: an id from find_people, or "me" for the user.`),
		}),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ChatPermissions.PermissionViewChannels)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			text := strings.TrimSpace(values.Text)
			authorID := strings.TrimSpace(values.AuthorID)

			textLength := utf8.RuneCountInString(text)

			if text != "" && (textLength < agentToolSearchMinLength || textLength > agentToolSearchMaxLength) {
				return "", errors.New("text must be 2 to 200 characters long")
			}

			if authorID == "me" {
				authorID = user.ID
			}

			dbCtx, cancel := a.dbCtx(ctx)
			defer cancel()

			posts, err := a.Store.Posts.SearchForUser(dbCtx, user.ID, text, authorID, agentToolSearchLimit)
			if err != nil {
				tlog.Errorw("Agent message search failed", "user_id", user.ID, "error", err)
				return "", errAgentToolFailed
			}

			total := len(posts)

			// Only a full page can have more matches than it shows.
			if total == agentToolSearchLimit {
				total, err = a.Store.Posts.CountSearchForUser(dbCtx, user.ID, text, authorID)
				if err != nil {
					tlog.Errorw("Agent message count failed", "user_id", user.ID, "error", err)
					return "", errAgentToolFailed
				}
			}

			channels, err := a.agentChannelsFor(user)
			if err != nil {
				return "", err
			}

			channelNames := map[string]string{}

			for _, channel := range channels {
				channelNames[channel.ID] = channel.Name
			}

			messages := a.agentChatMessages(posts, channelNames, agentClockOf(ctx, user).location)

			return toolOutput(map[string]any{"total": total, "messages": messages})
		},
	)
}

func (a *App) listChannelMembersTool() agentFuncTool {
	type input struct {
		ChannelID string `json:"channel_id"`
	}

	return newAgentTool(
		"list_channel_members",
		"Lists the people in a chat channel the user is a member of.",
		objectSchema(map[string]any{
			"channel_id": textField("The channel id from list_my_channels."),
		}, "channel_id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ChatPermissions.PermissionViewChannels)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			channelID, err := requireToolText(values.ChannelID, "channel_id")
			if err != nil {
				return "", err
			}

			members, appErr := a.GetChannelMemberUsers(user, channelID)
			if appErr != nil {
				return "", errAgentToolNotFound
			}

			people := []agentPerson{}

			for _, member := range members {
				person := agentPerson{
					ID:       member.ID,
					Name:     strings.TrimSpace(member.Name + " " + member.LastName),
					Username: member.Username,
				}

				people = append(people, person)
			}

			return toolOutput(people)
		},
	)
}

func (a *App) findPeopleTool() agentFuncTool {
	type input struct {
		Text string `json:"text"`
	}

	return newAgentTool(
		"find_people",
		"Finds people in the company by name, username or email, with their ids. Use it before messaging, adding or assigning someone.",
		objectSchema(map[string]any{
			"text": textField("The person's name or full name, username or email, or part of one."),
		}, "text"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			values := input{}

			err := readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			text, err := requireToolText(values.Text, "text")
			if err != nil {
				return "", err
			}

			users, appErr := a.SearchUsers(ctx, text, agentToolPeopleLimit)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			people := []agentPerson{}

			for _, found := range users {
				person := agentPerson{
					ID:       found.ID,
					Name:     agentPersonName(found),
					Username: found.Username,
				}

				people = append(people, person)
			}

			return toolOutput(people)
		},
	)
}

func (a *App) createChannelTool() agentFuncTool {
	type input struct {
		Name        string `json:"name"`
		Private     bool   `json:"private"`
		Description string `json:"description"`
	}

	return newAgentTool(
		"create_channel",
		"Creates a new chat channel. The user becomes its admin.",
		objectSchema(map[string]any{
			"name":        textField("The channel name."),
			"private":     map[string]any{"type": "boolean", "description": "True for a private channel. Defaults to public."},
			"description": textField("Optional. What the channel is for."),
		}, "name"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ChatPermissions.PermissionCreateChannel)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			name, err := requireToolText(values.Name, "name")
			if err != nil {
				return "", err
			}

			channelType := "public"
			if values.Private {
				channelType = "private"
			}

			channel, appErr := a.CreateChannel(user, name, channelType, strings.TrimSpace(values.Description), "")
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			created := agentChannel{
				ID:   channel.ID,
				Name: channel.DisplayName,
				Type: agentChannelType(channel.Type),
			}

			return toolOutput(created)
		},
	)
}

func (a *App) postMessageTool() agentFuncTool {
	type input struct {
		ChannelID        string `json:"channel_id"`
		Text             string `json:"text"`
		ReplyToMessageID string `json:"reply_to_message_id"`
	}

	return newAgentTool(
		"post_message",
		"Posts a message as the user in a chat channel they are a member of. To reply to a message, pass its id as reply_to_message_id. Everyone in the channel sees it.",
		objectSchema(map[string]any{
			"channel_id":          textField("The channel id from list_my_channels."),
			"text":                textField("The message. Markdown is allowed."),
			"reply_to_message_id": textField("Optional. The id of the message to reply to, in the same channel."),
		}, "channel_id", "text"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ChatPermissions.PermissionSendMessage)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			channelID, err := requireToolText(values.ChannelID, "channel_id")
			if err != nil {
				return "", err
			}

			text, err := requireToolText(values.Text, "text")
			if err != nil {
				return "", err
			}

			return a.postAgentMessage(ctx, user, channelID, text, values.ReplyToMessageID)
		},
	)
}

func (a *App) postAgentMessage(ctx context.Context, user model.User, channelID, text, replyToMessageID string) (string, error) {
	response, appErr := a.CreatePost(ctx, user, channelID, text, replyToMessageID, nil, "", "")
	if appErr != nil {
		return "", agentToolError(appErr)
	}

	posted := map[string]string{
		"result":     "posted",
		"channel_id": channelID,
	}

	if len(response.Posts) > 0 {
		posted["message_id"] = response.Posts[0].ID
	}

	return toolOutput(posted)
}

func (a *App) sendDirectMessageTool() agentFuncTool {
	type input struct {
		PersonID string `json:"person_id"`
		Text     string `json:"text"`
	}

	return newAgentTool(
		"send_direct_message",
		"Sends a direct message as the user to one person. Find the person's id with find_people first.",
		objectSchema(map[string]any{
			"person_id": textField("The person's id from find_people."),
			"text":      textField("The message. Markdown is allowed."),
		}, "person_id", "text"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ChatPermissions.PermissionSendMessage)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			personID, err := requireToolText(values.PersonID, "person_id")
			if err != nil {
				return "", err
			}

			text, err := requireToolText(values.Text, "text")
			if err != nil {
				return "", err
			}

			channelID, err := a.directChannelForAgent(user, personID)
			if err != nil {
				return "", err
			}

			return a.postAgentMessage(ctx, user, channelID, text, "")
		},
	)
}

func (a *App) directChannelForAgent(user model.User, personID string) (string, error) {
	existing, err := a.Store.Channels.GetDirectMessage(user.ID, personID)
	if err != nil {
		tlog.Errorw("Failed to look up a direct message for an agent", "user_id", user.ID, "error", err)
		return "", errAgentToolFailed
	}

	if existing != nil && existing.ID != "" {
		return existing.ID, nil
	}

	err = a.requireAgentPermission(user, model.ChatPermissions.PermissionCreateChannel)
	if err != nil {
		return "", err
	}

	channel, appErr := a.CreateChannel(user, "", "direct", "", personID)
	if appErr != nil {
		return "", agentToolError(appErr)
	}

	return channel.ID, nil
}

func (a *App) addChannelMembersTool() agentFuncTool {
	type input struct {
		ChannelID string   `json:"channel_id"`
		PersonIDs []string `json:"person_ids"`
	}

	return newAgentTool(
		"add_channel_members",
		"Adds people to a chat channel. The user must be an admin of that channel. Find people's ids with find_people first.",
		objectSchema(map[string]any{
			"channel_id": textField("The channel id from list_my_channels."),
			"person_ids": textListField("The ids of the people to add, from find_people."),
		}, "channel_id", "person_ids"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			values := input{}

			err := readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			channelID, err := requireToolText(values.ChannelID, "channel_id")
			if err != nil {
				return "", err
			}

			personIDs := uniqueValues(values.PersonIDs)
			if len(personIDs) == 0 {
				return "", errors.New("person_ids is required")
			}

			_, appErr := a.AddUsersToChannelByID(user, channelID, personIDs)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(map[string]any{"result": "added", "count": len(personIDs)})
		},
	)
}
