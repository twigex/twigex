// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package config

import (
	"testing"

	"github.com/twigex/twigex/model"
)

func featureFlagsFromEnv() model.FeatureFlags {
	config := model.ServerConfig{}
	config.SetDefaults()

	store := &ConfigStore{Config: &config}
	store.loadFeatureFlags()

	return config.FeatureFlags
}

func TestKnowledgeGraphFlagFromEnv(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  bool
	}{
		{"empty", "", false},
		{"true", "true", true},
		{"false", "false", false},
		{"anything else", "yes", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("TWIGEX_FEATURE_KNOWLEDGE_GRAPH", tc.value)

			flags := featureFlagsFromEnv()

			if *flags.KnowledgeGraph != tc.want {
				t.Fatalf("want %v, got %v", tc.want, *flags.KnowledgeGraph)
			}
		})
	}
}

var agentEnvVariables = []string{
	"TWIGEX_FEATURE_AGENTS",
	"TWIGEX_AGENTS_PROVIDER_KIND",
	"TWIGEX_AGENTS_PROVIDER_NAME",
	"TWIGEX_AGENTS_PROVIDER_BASE_URL",
	"TWIGEX_AGENTS_PROVIDER_API_KEY",
	"TWIGEX_AGENTS_PROVIDER_MODELS",
	"TWIGEX_AGENTS_MAX_STEPS_PER_REPLY",
	"TWIGEX_AGENTS_MAX_TOKENS_PER_REPLY",
	"TWIGEX_AGENTS_REPLY_TIMEOUT_SECONDS",
	"TWIGEX_AGENTS_USE_ACCESS",
	"TWIGEX_AGENTS_ALLOWED_USERS",
	"TWIGEX_AGENTS_CREATE_ACCESS",
}

func clearAgentEnv(t *testing.T) {
	for _, variable := range agentEnvVariables {
		t.Setenv(variable, "")
	}
}

func TestEachAgentEnvVariableLocksOnlyItsOwnPart(t *testing.T) {
	tests := []struct {
		variable string
		value    string
		want     EnvLockedSettings
	}{
		{"TWIGEX_FEATURE_AGENTS", "true", EnvLockedSettings{AgentSwitch: true}},
		{"TWIGEX_AGENTS_PROVIDER_KIND", "openrouter", EnvLockedSettings{AgentProviders: true}},
		{"TWIGEX_AGENTS_PROVIDER_API_KEY", "key-without-a-kind", EnvLockedSettings{}},
		{"TWIGEX_AGENTS_MAX_STEPS_PER_REPLY", "20", EnvLockedSettings{AgentLimits: true}},
		{"TWIGEX_AGENTS_USE_ACCESS", "everyone", EnvLockedSettings{AgentAccess: true}},
	}

	for _, test := range tests {
		t.Run(test.variable, func(t *testing.T) {
			clearAgentEnv(t)
			t.Setenv(test.variable, test.value)

			store := &ConfigStore{}
			store.computeEnvLocked()

			got := EnvLockedSettings{
				AgentSwitch:    store.EnvLocked.AgentSwitch,
				AgentProviders: store.EnvLocked.AgentProviders,
				AgentLimits:    store.EnvLocked.AgentLimits,
				AgentAccess:    store.EnvLocked.AgentAccess,
			}

			if got != test.want {
				t.Errorf("want %+v, got %+v", test.want, got)
			}
		})
	}
}
