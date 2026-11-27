// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import "github.com/twigex/twigex/model"

func (a *App) GetClientConfig(user *model.User) map[string]any {
	config := map[string]any{
		"DefaultLocale":             *a.ConfigStore.Config.ServerSettings.DefaultLocale,
		"AllowUserLanguageOverride": *a.ConfigStore.Config.ServerSettings.AllowUserLanguageOverride,
	}

	if user != nil {
		config["Version"] = model.Version
		config["BuildDate"] = model.BuildDate
		config["BuildHash"] = model.BuildHash
		config["Edition"] = model.Edition
		config["FeatureFlags"] = a.ConfigStore.Config.FeatureFlags.ByName()
		config["AgentAccess"] = a.GetAgentAccess(*user)
	}

	return config
}
