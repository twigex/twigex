// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/twigex/twigex/internal/agents"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/tlog"
)

const agentToolTextMaxLength = 2000

// The model gets the same answer whether something does not exist or the user
// cannot open it, so it cannot use the tools to discover what is hidden.
var (
	errAgentToolNoPermission = errors.New("you do not have permission to do this")
	errAgentToolNotFound     = errors.New("not found, or you do not have access to it")
	errAgentToolFailed       = errors.New("the tool could not finish, try again later")
	errAgentToolBadInput     = errors.New("the tool input is not valid")
)

type agentToolRunFunc func(ctx context.Context, user model.User, inputJSON string) (string, error)

type agentFuncTool struct {
	definition agents.ToolDefinition
	run        agentToolRunFunc
}

func (t agentFuncTool) Definition() agents.ToolDefinition {
	return t.definition
}

func (t agentFuncTool) Run(ctx context.Context, user model.User, inputJSON string) (string, error) {
	return t.run(ctx, user, inputJSON)
}

func newAgentTool(name string, description string, inputSchema map[string]any, run agentToolRunFunc) agentFuncTool {
	definition := agents.ToolDefinition{
		Name:        name,
		Description: description,
		InputSchema: inputSchema,
	}

	return agentFuncTool{definition: definition, run: run}
}

func objectSchema(properties map[string]any, required ...string) map[string]any {
	schema := map[string]any{
		"type":       "object",
		"properties": properties,
	}

	if len(required) > 0 {
		schema["required"] = required
	}

	return schema
}

func textField(description string) map[string]any {
	return map[string]any{
		"type":        "string",
		"description": description,
	}
}

func textListField(description string) map[string]any {
	return map[string]any{
		"type":        "array",
		"items":       map[string]any{"type": "string"},
		"description": description,
	}
}

func readToolInput(inputJSON string, target any) error {
	if strings.TrimSpace(inputJSON) == "" {
		inputJSON = "{}"
	}

	err := json.Unmarshal([]byte(inputJSON), target)
	if err != nil {
		return errAgentToolBadInput
	}

	return nil
}

func requireToolText(value string, name string) (string, error) {
	trimmed := strings.TrimSpace(value)

	if trimmed == "" {
		return "", errors.New(name + " is required")
	}

	return trimmed, nil
}

func (a *App) requireAgentPermission(user model.User, permission *model.SystemPermission) error {
	if !a.SessionHasPermission(user, permission) {
		return errAgentToolNoPermission
	}

	return nil
}

// agentToolError turns an app error into words the model can act on, without
// telling it whether a hidden thing exists.
func agentToolError(appErr *model.AppError) error {
	switch appErr.Status {
	case http.StatusForbidden, http.StatusNotFound:
		return errAgentToolNotFound
	case http.StatusBadRequest, http.StatusConflict, http.StatusPaymentRequired:
		detail, hasDetail := appErr.Values["Detail"]
		if hasDetail {
			return fmt.Errorf("the request was not accepted: %s (%v)", appErr.ID, detail)
		}

		return errors.New("the request was not accepted: " + appErr.ID)
	default:
		return errAgentToolFailed
	}
}

func toolOutput(value any) (string, error) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return "", errAgentToolFailed
	}

	return string(encoded), nil
}

func shortenForAgent(text string) string {
	if utf8.RuneCountInString(text) <= agentToolTextMaxLength {
		return text
	}

	runes := []rune(text)

	return string(runes[:agentToolTextMaxLength]) + "…"
}

// Times are written in the user's time zone, since the model repeats them
// as they are.
func agentTimeFromMilliseconds(milliseconds int64, location *time.Location) string {
	if milliseconds == 0 {
		return ""
	}

	return time.UnixMilli(milliseconds).In(location).Format(agentTimeLayout)
}

func agentTimeFromSeconds(seconds int64, location *time.Location) string {
	if seconds == 0 {
		return ""
	}

	return time.Unix(seconds, 0).In(location).Format(agentTimeLayout)
}

func (a *App) agentUserNames(userIDs []string) map[string]string {
	names := map[string]string{}

	if len(userIDs) == 0 {
		return names
	}

	users, err := a.Store.User.GetByIDs(userIDs)
	if err != nil {
		tlog.Errorw("Failed to look up people for an agent", "error", err)
		return names
	}

	for _, user := range users {
		names[user.ID] = agentPersonName(user)
	}

	return names
}

func agentPersonName(user model.User) string {
	fullName := strings.TrimSpace(user.Name + " " + user.LastName)

	if fullName == "" {
		return user.Username
	}

	return fullName
}

func uniqueValues(values []string) []string {
	unique := []string{}

	for _, value := range values {
		if value != "" && !slices.Contains(unique, value) {
			unique = append(unique, value)
		}
	}

	return unique
}
