// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/twigex/twigex/model"
)

const (
	agentMeetingTimeLayout      = "2006-01-02 15:04"
	agentMeetingListLimit       = 50
	agentMeetingMaxDuration     = 24 * 60
	agentMeetingDefaultDuration = 60
)

func (a *App) agentMeetingTools() []agentTool {
	return []agentTool{
		{tool: a.listMyMeetingsTool(), onByDefault: true},
		{tool: a.scheduleMeetingTool(), onByDefault: false, changesData: true},
		{tool: a.updateMeetingTool(), onByDefault: false, changesData: true},
		{tool: a.cancelMeetingTool(), onByDefault: false, changesData: true},
	}
}

func agentUserTimezone(user model.User) string {
	useAutomatic := false

	switch flag := user.Timezone["useAutomaticTimezone"].(type) {
	case bool:
		useAutomatic = flag
	case string:
		useAutomatic = flag == "true"
	}

	key := "manualTimezone"
	if useAutomatic {
		key = "automaticTimezone"
	}

	name, _ := user.Timezone[key].(string)

	return strings.TrimSpace(name)
}

func agentUserLocation(user model.User) *time.Location {
	name := agentUserTimezone(user)
	if name == "" {
		return time.UTC
	}

	location, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}

	return location
}

// The model has no clock of its own, so without this it cannot work out
// "tomorrow" or "last week".
func agentCurrentTimeNote(user model.User, now time.Time) string {
	location := agentUserLocation(user)
	local := now.In(location)

	return "The current date and time for the user is " + local.Format("Monday 2 January 2006, 15:04") + " (" + location.String() + ")."
}

func agentMeetingTime(seconds *int64, location *time.Location) string {
	if seconds == nil {
		return ""
	}

	return time.Unix(*seconds, 0).In(location).Format(agentMeetingTimeLayout)
}

func readAgentMeetingStart(text string, location *time.Location, now time.Time) (int64, error) {
	start, err := time.ParseInLocation(agentMeetingTimeLayout, strings.TrimSpace(text), location)
	if err != nil {
		return 0, errors.New("start must be a date and time as YYYY-MM-DD HH:MM in the user's time zone")
	}

	// Twigex starts a meeting at once when its time has passed, so a past
	// time is refused rather than starting a call.
	if !start.After(now) {
		return 0, errors.New("start must be in the future")
	}

	return start.Unix(), nil
}

func readAgentMeetingDuration(minutes int, fallback int) (int, error) {
	if minutes == 0 {
		return fallback, nil
	}

	if minutes < 0 || minutes > agentMeetingMaxDuration {
		return 0, errors.New("duration_minutes must be between 1 and 1440")
	}

	return minutes, nil
}

func (a *App) agentMeetingRow(meeting model.ChannelMeeting, channelName string, user model.User, location *time.Location) map[string]any {
	row := map[string]any{
		"id":               meeting.ID,
		"title":            meeting.Title,
		"channel_id":       meeting.ChannelID,
		"status":           meeting.Status,
		"duration_minutes": meeting.DurationMinutes,
		"you_are_host":     meeting.HostID == user.ID,
	}

	if channelName != "" {
		row["channel"] = channelName
	}

	start := agentMeetingTime(meeting.ScheduledAt, location)
	if start != "" {
		row["start"] = start
	}

	started := agentMeetingTime(meeting.StartedAt, location)
	if started != "" {
		row["started"] = started
	}

	if len(meeting.Invitees) > 0 {
		names := a.agentUserNames(meeting.Invitees)
		invited := []string{}

		for _, id := range meeting.Invitees {
			invited = append(invited, names[id])
		}

		row["invited"] = invited
	}

	return row
}

func (a *App) listMyMeetingsTool() agentFuncTool {
	return newAgentTool(
		"list_my_meetings",
		"Lists the user's meetings that are scheduled or running now, soonest first, with their ids. Times are in the user's time zone.",
		objectSchema(map[string]any{}),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ChatPermissions.PermissionViewChannels)
			if err != nil {
				return "", err
			}

			meetings, appErr := a.GetUserMeetings(ctx, user)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			open := []MeetingWithChannel{}

			for _, meeting := range meetings {
				if meeting.Status != model.MeetingStatusEnded {
					open = append(open, meeting)
				}
			}

			sort.SliceStable(open, func(i, j int) bool {
				return agentMeetingSortTime(open[i]) < agentMeetingSortTime(open[j])
			})

			if len(open) > agentMeetingListLimit {
				open = open[:agentMeetingListLimit]
			}

			location := agentUserLocation(user)
			rows := []map[string]any{}

			for _, meeting := range open {
				rows = append(rows, a.agentMeetingRow(meeting.ChannelMeeting, meeting.ChannelName, user, location))
			}

			return toolOutput(map[string]any{
				"time_zone": location.String(),
				"meetings":  rows,
			})
		},
	)
}

func agentMeetingSortTime(meeting MeetingWithChannel) int64 {
	if meeting.StartedAt != nil {
		return *meeting.StartedAt
	}

	if meeting.ScheduledAt != nil {
		return *meeting.ScheduledAt
	}

	return 0
}

func (a *App) scheduleMeetingTool() agentFuncTool {
	type input struct {
		ChannelID       string   `json:"channel_id"`
		Title           string   `json:"title"`
		Start           string   `json:"start"`
		DurationMinutes int      `json:"duration_minutes"`
		PersonIDs       []string `json:"person_ids"`
	}

	return newAgentTool(
		"schedule_meeting",
		"Schedules a video meeting in a channel the user is a member of. Everyone invited gets an invitation. Without person_ids the meeting is open to the whole channel. Not in a direct message, where people start a call instead: for a meeting with one person, use a channel you are both in and invite only them.",
		objectSchema(map[string]any{
			"channel_id":       textField("The channel id from list_my_channels."),
			"title":            textField("The meeting title."),
			"start":            textField("When it starts, as YYYY-MM-DD HH:MM in the user's time zone. Must be in the future."),
			"duration_minutes": map[string]any{"type": "integer", "description": "Optional. How long it lasts, 1 to 1440 minutes. Defaults to 60."},
			"person_ids":       textListField("Optional. The ids of the people to invite, from find_people. Leave out to open it to the whole channel."),
		}, "channel_id", "title", "start"),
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

			title, err := requireToolText(values.Title, "title")
			if err != nil {
				return "", err
			}

			err = a.refuseDirectMessageMeeting(channelID)
			if err != nil {
				return "", err
			}

			location := agentUserLocation(user)

			start, err := readAgentMeetingStart(values.Start, location, time.Now())
			if err != nil {
				return "", err
			}

			duration, err := readAgentMeetingDuration(values.DurationMinutes, agentMeetingDefaultDuration)
			if err != nil {
				return "", err
			}

			invitees := uniqueValues(values.PersonIDs)

			meeting, appErr := a.CreateChannelMeeting(ctx, user, channelID, start, title, duration, invitees, "", location.String(), nil)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(map[string]any{
				"result":  "scheduled",
				"meeting": a.agentMeetingRow(*meeting, "", user, location),
			})
		},
	)
}

// Direct messages offer only a call, and the meetings list leaves their
// meetings out, so a meeting made there could not be found, moved or cancelled.
func (a *App) refuseDirectMessageMeeting(channelID string) error {
	channel, err := a.Store.Channels.Get(channelID)
	if err != nil || channel == nil {
		return nil
	}

	if channel.Type == model.ChannelTypeDirect {
		return errors.New("meetings cannot be scheduled in a direct message; use a channel both people are in and invite only them, or ask the user")
	}

	return nil
}

func (a *App) updateMeetingTool() agentFuncTool {
	type input struct {
		MeetingID       string    `json:"meeting_id"`
		Title           string    `json:"title"`
		Start           string    `json:"start"`
		DurationMinutes int       `json:"duration_minutes"`
		PersonIDs       *[]string `json:"person_ids"`
	}

	return newAgentTool(
		"update_meeting",
		"Changes a scheduled meeting the user hosts. Give only what changes; everything else stays as it is. Invited people are told about the change.",
		objectSchema(map[string]any{
			"meeting_id":       textField("The meeting id from list_my_meetings."),
			"title":            textField("Optional. The new title."),
			"start":            textField("Optional. The new start, as YYYY-MM-DD HH:MM in the user's time zone. Must be in the future."),
			"duration_minutes": map[string]any{"type": "integer", "description": "Optional. The new length, 1 to 1440 minutes."},
			"person_ids":       textListField("Optional. The full new list of people to invite, from find_people. It replaces the current list."),
		}, "meeting_id"),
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

			meetingID, err := requireToolText(values.MeetingID, "meeting_id")
			if err != nil {
				return "", err
			}

			changesTitle := strings.TrimSpace(values.Title) != ""
			changesStart := strings.TrimSpace(values.Start) != ""

			if !changesTitle && !changesStart && values.DurationMinutes == 0 && values.PersonIDs == nil {
				return "", errors.New("give at least one of title, start, duration_minutes or person_ids to change")
			}

			found, appErr := a.GetMeeting(ctx, user, meetingID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			meeting := found.ChannelMeeting

			if meeting.ScheduledAt == nil || meeting.StartedAt != nil {
				return "", errors.New("only a meeting that has not started yet can be changed")
			}

			location := agentUserLocation(user)

			title := meeting.Title
			if changesTitle {
				title = strings.TrimSpace(values.Title)
			}

			start := *meeting.ScheduledAt
			if changesStart {
				start, err = readAgentMeetingStart(values.Start, location, time.Now())
				if err != nil {
					return "", err
				}
			}

			duration, err := readAgentMeetingDuration(values.DurationMinutes, meeting.DurationMinutes)
			if err != nil {
				return "", err
			}

			invitees := meeting.Invitees
			if values.PersonIDs != nil {
				invitees = uniqueValues(*values.PersonIDs)
			}

			timezone := meeting.Timezone
			if changesStart || timezone == "" {
				timezone = location.String()
			}

			updated, appErr := a.UpdateChannelMeeting(ctx, user, meeting.ChannelID, meeting.ID, start, title, duration, invitees, "", timezone, nil)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(map[string]any{
				"result":  "updated",
				"meeting": a.agentMeetingRow(*updated, found.ChannelName, user, location),
			})
		},
	)
}

func (a *App) cancelMeetingTool() agentFuncTool {
	type input struct {
		MeetingID string `json:"meeting_id"`
	}

	return newAgentTool(
		"cancel_meeting",
		"Cancels a scheduled meeting the user hosts. Invited people are told it is cancelled.",
		objectSchema(map[string]any{
			"meeting_id": textField("The meeting id from list_my_meetings."),
		}, "meeting_id"),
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

			meetingID, err := requireToolText(values.MeetingID, "meeting_id")
			if err != nil {
				return "", err
			}

			found, appErr := a.GetMeeting(ctx, user, meetingID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			if found.StartedAt != nil {
				return "", errors.New("this meeting has already started, so it cannot be cancelled")
			}

			appErr = a.CancelChannelMeeting(ctx, user, found.ChannelID, found.ID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(map[string]any{"result": "cancelled", "title": found.Title})
		},
	)
}
