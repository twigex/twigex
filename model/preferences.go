// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package model

const (
	PreferencesCategoryDisplay              = "display_settings"
	PreferencesCategoryDefaultNotifications = "default_notifications"
	PreferencesCategoryNotifications        = "notifications"

	// Name is the channel ID. "false" hides the DM, and a DM with no row is shown.
	PreferencesCategoryDirectChannelShow = "direct_channel_show"
)

type Preference struct {
	UserID   string `json:"user_id"`
	Category string `json:"category"`
	Name     string `json:"name"`
	Value    string `json:"value"`
	Type     string `json:"type"`
}

type Preferences struct {
	DisplaySettings   []Preference
	Notifications     []Preference
	DirectChannelShow []Preference
}
