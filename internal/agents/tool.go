// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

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

func checkToolInput(definition ToolDefinition, inputJSON string) error {
	if inputJSON == "" {
		return nil
	}

	input := map[string]any{}

	err := json.Unmarshal([]byte(inputJSON), &input)
	if err != nil {
		return errors.New("tool input must be a JSON object")
	}

	return checkInputObject(definition.InputSchema, input, "")
}

// checkInputObject refuses a key the schema does not name, at every level.
// Tools decode their input ignoring the case of keys, so a filter holding both
// "field" and "Field" would run with one while the approval card shows the
// other.
func checkInputObject(schema map[string]any, input map[string]any, path string) error {
	properties, _ := schema["properties"].(map[string]any)

	for name, value := range input {
		propertySchema, known := properties[name].(map[string]any)
		if !known {
			return unknownFieldError(properties, path+name)
		}

		err := checkInputValue(propertySchema, value, path+name)
		if err != nil {
			return err
		}
	}

	return nil
}

// unknownFieldError names the fields that are allowed, so the model can
// correct the call instead of sending it again unchanged.
func unknownFieldError(properties map[string]any, field string) error {
	if len(properties) == 0 {
		return fmt.Errorf("unknown input field: %s. This takes no input: send {}", field)
	}

	allowed := slices.Sorted(maps.Keys(properties))

	return fmt.Errorf("unknown input field: %s. Allowed fields: %s", field, strings.Join(allowed, ", "))
}

func checkInputValue(schema map[string]any, value any, path string) error {
	switch typed := value.(type) {
	case map[string]any:
		_, hasProperties := schema["properties"]
		if hasProperties {
			return checkInputObject(schema, typed, path+".")
		}

	case []any:
		itemSchema, hasItems := schema["items"].(map[string]any)
		if !hasItems {
			return nil
		}

		for index, item := range typed {
			err := checkInputValue(itemSchema, item, fmt.Sprintf("%s[%d]", path, index))
			if err != nil {
				return err
			}
		}
	}

	return nil
}
