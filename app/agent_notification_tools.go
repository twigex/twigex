// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"time"

	"github.com/twigex/twigex/model"
)

const agentNotificationLimit = 30

func (a *App) agentNotificationTools() []agentTool {
	return []agentTool{
		{tool: a.listMyNotificationsTool(), onByDefault: true},
	}
}

func (a *App) listMyNotificationsTool() agentFuncTool {
	type input struct {
		UnreadOnly bool `json:"unread_only"`
	}

	return newAgentTool(
		"list_my_notifications",
		"Lists the user's newest notifications, newest first: mentions, tasks assigned to them, task comments and status changes, shared files and meeting invitations. Reading them here does not mark them as read.",
		objectSchema(map[string]any{
			"unread_only": map[string]any{"type": "boolean", "description": "Optional. True to list only notifications the user has not read yet."},
		}),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			values := input{}

			err := readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			notifications, appErr := a.GetUserNotifications(user.ID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			shown := []model.NotificationMessage{}

			for _, notification := range notifications {
				if notification.DeletedAt != 0 {
					continue
				}

				if values.UnreadOnly && notification.ReadAt != 0 {
					continue
				}

				shown = append(shown, notification)

				if len(shown) == agentNotificationLimit {
					break
				}
			}

			senderIDs := []string{}

			for _, notification := range shown {
				senderIDs = append(senderIDs, notification.Sender)
			}

			names := a.agentUserNames(uniqueValues(senderIDs))
			location := agentClockOf(ctx, user).location
			rows := []map[string]any{}

			for _, notification := range shown {
				rows = append(rows, agentNotificationRow(notification, names, location))
			}

			return toolOutput(map[string]any{
				"time_zone":     location.String(),
				"notifications": rows,
			})
		},
	)
}

func agentNotificationRow(notification model.NotificationMessage, names map[string]string, location *time.Location) map[string]any {
	row := map[string]any{
		"type": notification.NotificationType,
		"app":  notification.App,
		"read": notification.ReadAt != 0,
		"when": time.Unix(notification.CreatedAt, 0).In(location).Format(agentTimeLayout),
	}

	from := names[notification.Sender]
	if from != "" {
		row["from"] = from
	}

	if notification.ItemID != "" {
		row["item_id"] = notification.ItemID
	}

	details := map[string]any{}

	for key, value := range notification.ToMap()["details"].(map[string]any) {
		text, isText := value.(string)

		if isText {
			if text != "" {
				details[key] = shortenForAgent(text)
			}

			continue
		}

		if value != nil {
			details[key] = value
		}
	}

	if len(details) > 0 {
		row["details"] = details
	}

	return row
}
