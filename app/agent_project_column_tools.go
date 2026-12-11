// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/twigex/twigex/model"
)

var agentColumnTypes = map[string]string{
	"text":    "text",
	"number":  "number",
	"decimal": "decimal",
	"date":    "date",
	"yes_no":  "bool",
	"select":  "single select",
	"person":  "assignee",
	"url":     "url",
	"link":    "link",
}

var agentColumnTypeNames = []string{"text", "number", "decimal", "date", "yes_no", "select", "person", "url", "link"}

const agentShownOptions = 50

type agentColumn struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Type  string `json:"type"`

	Options       []string `json:"options,omitempty"`
	LinkedTableID string   `json:"linked_table_id,omitempty"`
	BuiltIn       bool     `json:"built_in,omitempty"`
}

func (a *App) listColumnsTool() agentFuncTool {
	type input struct {
		ProjectID string `json:"project_id"`
		TableID   string `json:"table_id"`
	}

	return newAgentTool(
		"list_columns",
		"Lists the columns of a project's table: each one's key, title and type, a select column's options and the table a link column links to. Tasks show custom columns by title; create_task and update_task set them by title or key.",
		objectSchema(map[string]any{
			"project_id": textField("The project id from list_my_projects."),
			"table_id":   textField("The table id from list_my_projects."),
		}, "project_id", "table_id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			if err := a.requireAgentPermission(user, model.ProjectSectionPermissions.PermissionViewProjects); err != nil {
				return "", err
			}

			values := input{}
			if err := readToolInput(inputJSON, &values); err != nil {
				return "", err
			}

			projectID, err := requireToolText(values.ProjectID, "project_id")
			if err != nil {
				return "", err
			}

			tableID, err := requireToolText(values.TableID, "table_id")
			if err != nil {
				return "", err
			}

			headers, appErr := a.agentTableHeaders(ctx, user, projectID, tableID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			columns := []agentColumn{}

			for _, header := range headers {
				if header.Name == "id" || header.Name == "deleted_at" {
					continue
				}

				column := agentColumn{
					Key:     header.Name,
					Title:   agentColumnTitle(header),
					Type:    agentColumnType(header),
					BuiltIn: model.SystemFieldData(tableID, header.Name) != nil,
				}

				if column.Type == "select" {
					column.Options = a.agentOptionNames(ctx, user, projectID, header.LinkedID)
				}

				if column.Type == "link" {
					column.LinkedTableID = header.ParentTableID
				}

				columns = append(columns, column)
			}

			return toolOutput(columns)
		},
	)
}

func (a *App) addColumnTool() agentFuncTool {
	type input struct {
		ProjectID         string   `json:"project_id"`
		TableID           string   `json:"table_id"`
		Name              string   `json:"name"`
		Type              string   `json:"type"`
		Options           []string `json:"options"`
		LinkTableID       string   `json:"link_table_id"`
		LinkBothWays      bool     `json:"link_both_ways"`
		NameInLinkedTable string   `json:"name_in_linked_table"`
	}

	return newAgentTool(
		"add_column",
		"Adds a column to a project's table: text, number, decimal, date, yes_no, select (with its options), person, url, or link (to tasks of another table of the project, which is how project tables are linked). With link_both_ways, the linked table gets a column back to this one.",
		objectSchema(map[string]any{
			"project_id":           textField("The project id from list_my_projects."),
			"table_id":             textField("The table id from list_my_projects."),
			"name":                 textField("The column's title."),
			"type":                 map[string]any{"type": "string", "enum": agentColumnTypeNames},
			"options":              textListField("For select: the options to start with."),
			"link_table_id":        textField("For link: the id of the table whose tasks it links to."),
			"link_both_ways":       map[string]any{"type": "boolean", "description": "Optional, for link: true to add a column back in the linked table."},
			"name_in_linked_table": textField("For link both ways: the title of the column in the linked table."),
		}, "project_id", "table_id", "name", "type"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			if err := a.requireAgentPermission(user, model.ProjectSectionPermissions.PermissionViewProjects); err != nil {
				return "", err
			}

			values := input{}
			if err := readToolInput(inputJSON, &values); err != nil {
				return "", err
			}

			projectID, err := requireToolText(values.ProjectID, "project_id")
			if err != nil {
				return "", err
			}

			tableID, err := requireToolText(values.TableID, "table_id")
			if err != nil {
				return "", err
			}

			name, err := requireToolText(values.Name, "name")
			if err != nil {
				return "", err
			}

			fieldType, known := agentColumnTypes[values.Type]
			if !known {
				return "", errors.New("unknown column type " + values.Type)
			}

			nameInLinkedTable := strings.TrimSpace(values.NameInLinkedTable)
			if values.LinkBothWays && nameInLinkedTable == "" {
				nameInLinkedTable = name
			}

			header, appErr := a.CreateWorkspaceTableField(ctx, projectID, tableID, fieldType, strings.TrimSpace(values.LinkTableID), user,
				fieldType, values.LinkBothWays, name, nameInLinkedTable, "", nil)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			added := []string{}

			if values.Type == "select" {
				for _, option := range uniqueValues(values.Options) {
					if _, appErr := a.AddFieldValue(ctx, projectID, tableID, option, header.Name, user); appErr != nil {
						return "", agentToolError(appErr)
					}

					added = append(added, option)
				}
			}

			return toolOutput(map[string]any{"key": header.Name, "title": name, "type": values.Type, "options": added})
		},
	)
}

// agentTableHeaders reads a table's columns with the person's own access,
// as the grid does.
func (a *App) agentTableHeaders(ctx context.Context, user model.User, projectID, tableID string) ([]model.WorkspaceHeaders, *model.AppError) {
	query, appErr := a.prepareGridQuery(ctx, projectID, tableID, "", model.FilterPayload{}, user)
	if appErr != nil {
		return nil, appErr
	}

	return query.headers, nil
}

// Without titles the model sees keys such as c40dcdbc19d7… and has to look
// each one up.
func (a *App) agentColumnTitles(ctx context.Context, user model.User, projectID, tableID string) map[string]string {
	titles := map[string]string{}

	headers, appErr := a.agentTableHeaders(ctx, user, projectID, tableID)
	if appErr != nil {
		return titles
	}

	for _, header := range headers {
		isBuiltIn := model.SystemFieldData(tableID, header.Name) != nil
		if isBuiltIn {
			continue
		}

		titles[header.Name] = agentColumnTitle(header)
	}

	return titles
}

// A column whose title is already a field name, or another column's title,
// keeps its key.
func agentFieldsByTitle(fields map[string]any, titles map[string]string) map[string]any {
	named := map[string]any{}

	for key, value := range fields {
		title, isCustom := titles[key]
		_, isFieldName := fields[title]
		_, isUsed := named[title]

		if !isCustom || isFieldName || isUsed {
			named[key] = value
			continue
		}

		named[title] = value
	}

	return named
}

func agentColumnTitle(header model.WorkspaceHeaders) string {
	if header.DisplayName != "" {
		return header.DisplayName
	}

	return header.Name
}

func agentColumnType(header model.WorkspaceHeaders) string {
	if header.LinkedID != "" && header.SingleSelect {
		return "select"
	}

	switch header.HeaderUsage {
	case "assignee":
		return "person"
	case "link", "master link":
		return "link"
	case "bool":
		return "yes_no"
	case "default_date", "date":
		return "date"
	case "":
		return "text"
	}

	return header.HeaderUsage
}

func (a *App) agentOptionNames(ctx context.Context, user model.User, projectID, optionTableID string) []string {
	rows, appErr := a.GetLinkedRecordsLite(ctx, projectID, optionTableID, "", nil, agentShownOptions, 0, user)
	if appErr != nil {
		return nil
	}

	names := []string{}

	for _, row := range rows {
		name := fmt.Sprint(row["name"])
		if name != "" && name != "<nil>" {
			names = append(names, name)
		}
	}

	return names
}

// setAgentTaskColumns sets a task's custom columns by title or key. A select
// takes an option by name, adding it when the column does not have it; a
// person a project member's id; a link the ids of the tasks to link.
// Built-in columns have their own inputs in create_task and update_task.
func (a *App) setAgentTaskColumns(ctx context.Context, user model.User, projectID, tableID, taskID string, values map[string]any) ([]string, error) {
	if len(values) == 0 {
		return nil, nil
	}

	headers, appErr := a.agentTableHeaders(ctx, user, projectID, tableID)
	if appErr != nil {
		return nil, agentToolError(appErr)
	}

	set := []string{}

	for column, value := range values {
		header, found := agentFindColumn(headers, column)
		if !found {
			return set, errors.New("no column " + column + " in the table: see list_columns")
		}

		if model.SystemFieldData(tableID, header.Name) != nil {
			return set, errors.New(column + " is a built-in column: use this tool's own input for it")
		}

		if err := a.setAgentTaskColumn(ctx, user, projectID, tableID, taskID, header, value); err != nil {
			return set, err
		}

		set = append(set, agentColumnTitle(header))
	}

	return set, nil
}

func agentFindColumn(headers []model.WorkspaceHeaders, column string) (model.WorkspaceHeaders, bool) {
	wanted := strings.TrimSpace(column)

	for _, header := range headers {
		if header.Name == wanted || strings.EqualFold(header.DisplayName, wanted) {
			return header, true
		}
	}

	return model.WorkspaceHeaders{}, false
}

func (a *App) setAgentTaskColumn(ctx context.Context, user model.User, projectID, tableID, taskID string, header model.WorkspaceHeaders, value any) error {
	columnType := agentColumnType(header)

	if columnType == "link" {
		taskIDs, err := agentTextList(value)
		if err != nil {
			return errors.New(agentColumnTitle(header) + " takes a list of task ids")
		}

		_, appErr := a.ChangeTaskLinks(ctx, projectID, tableID, taskID, header.Name, taskIDs, nil, user)
		if appErr != nil {
			return agentToolError(appErr)
		}

		return nil
	}

	text := agentValueText(value)

	if columnType == "select" && text != "" {
		optionID, appErr := a.agentOptionID(ctx, user, projectID, tableID, header, text)
		if appErr != nil {
			return agentToolError(appErr)
		}

		text = optionID
	}

	_, appErr := a.UpdateWorkspaceTask(ctx, projectID, tableID, taskID, header.Name, text, user, header.ID)
	if appErr != nil && columnType == "person" {
		return a.agentAssigneeError(ctx, projectID, text, appErr)
	}

	if appErr != nil {
		return agentToolError(appErr)
	}

	return nil
}

// agentOptionID finds a select column's option by name, adding it when the
// column does not have it yet.
func (a *App) agentOptionID(ctx context.Context, user model.User, projectID, tableID string, header model.WorkspaceHeaders, name string) (string, *model.AppError) {
	rows, appErr := a.GetLinkedRecordsLite(ctx, projectID, header.LinkedID, name, nil, agentShownOptions, 0, user)
	if appErr != nil {
		return "", appErr
	}

	for _, row := range rows {
		if strings.EqualFold(fmt.Sprint(row["name"]), name) {
			return fmt.Sprint(row["id"]), nil
		}
	}

	option, appErr := a.AddFieldValue(ctx, projectID, tableID, name, header.Name, user)
	if appErr != nil {
		return "", appErr
	}

	if option == nil || option.ID == "" {
		return "", model.NewAppError("workspace.field_value_add_failed", http.StatusInternalServerError)
	}

	return option.ID, nil
}

func agentValueText(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case bool:
		if typed {
			return "true"
		}

		return "false"
	case float64:
		return fmt.Sprint(typed)
	case string:
		return strings.TrimSpace(typed)
	}

	return fmt.Sprint(value)
}

func agentTextList(value any) ([]string, error) {
	items, isList := value.([]any)
	if !isList {
		text, isText := value.(string)
		if !isText {
			return nil, errAgentToolBadInput
		}

		return uniqueValues([]string{text}), nil
	}

	texts := make([]string, 0, len(items))

	for _, item := range items {
		text, isText := item.(string)
		if !isText {
			return nil, errAgentToolBadInput
		}

		texts = append(texts, text)
	}

	return uniqueValues(texts), nil
}
