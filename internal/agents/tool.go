// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/twigex/twigex/model"
)

// Tool is something an agent can use. Run always receives the user who
// started the reply, taken from their session. Tool input never carries a
// user, so the model cannot choose whose access a tool runs with.
type Tool interface {
	Definition() ToolDefinition
	Run(ctx context.Context, user model.User, inputJSON string) (string, error)
}

type ToolDefinition struct {
	Name        string
	Description string
	InputSchema map[string]any
}

func (d ToolDefinition) inputFieldNames() map[string]bool {
	names := map[string]bool{}

	properties, ok := d.InputSchema["properties"].(map[string]any)
	if !ok {
		return names
	}

	for name := range properties {
		names[name] = true
	}

	return names
}

func checkToolInput(definition ToolDefinition, inputJSON string) error {
	if inputJSON == "" {
		return nil
	}

	input := map[string]any{}

	err := json.Unmarshal([]byte(inputJSON), &input)
	if err != nil {
		return errors.New("tool input must be a JSON object")
	}

	allowedNames := definition.inputFieldNames()

	for name := range input {
		if !allowedNames[name] {
			return fmt.Errorf("unknown input field: %s", name)
		}
	}

	return nil
}
