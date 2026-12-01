// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/twigex/twigex/model"
)

const (
	agentTaskLimit          = 50
	agentTaskCommentLimit   = 30
	agentTaskFieldMaxLength = 500
	agentMillisecondsAfter  = 100000000000
)

type agentTable struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type agentProject struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description,omitempty"`
	Tables      []agentTable `json:"tables"`
}

type agentTaskComment struct {
	Author string `json:"author"`
	Time   string `json:"time"`
	Text   string `json:"text"`
}

func (a *App) agentProjectTools() []agentTool {
	return []agentTool{
		{tool: a.listMyProjectsTool(), onByDefault: true},
		{tool: a.listTasksTool(), onByDefault: true},
		{tool: a.getTaskTool(), onByDefault: true},
		{tool: a.listMyTasksTool(), onByDefault: true},
		{tool: a.createProjectTool(), onByDefault: false, changesData: true},
		{tool: a.createTableTool(), onByDefault: false, changesData: true},
		{tool: a.createTaskTool(), onByDefault: false, changesData: true},
		{tool: a.updateTaskTool(), onByDefault: false, changesData: true},
		{tool: a.commentOnTaskTool(), onByDefault: false, changesData: true},
	}
}

func agentTimeFromNumber(value int64) string {
	if value > agentMillisecondsAfter {
		return agentTimeFromMilliseconds(value)
	}

	return agentTimeFromSeconds(value)
}

// agentTaskFields keeps the fields of a task row that read well as text and
// drops long or deeply nested values, so a big table does not flood the model.
func agentTaskFields(row map[string]interface{}) map[string]any {
	fields := map[string]any{}

	for name, value := range row {
		if value == nil {
			continue
		}

		text, isText := value.(string)
		if isText {
			if text != "" {
				fields[name] = shortenForAgent(text)
			}

			continue
		}

		encoded, err := json.Marshal(value)
		if err != nil || len(encoded) > agentTaskFieldMaxLength {
			continue
		}

		fields[name] = value
	}

	return fields
}

func agentTableName(table model.WorkspaceTable) string {
	if table.DisplayName.Valid && table.DisplayName.String != "" {
		return table.DisplayName.String
	}

	return table.Name
}

func (a *App) listMyProjectsTool() agentFuncTool {
	return newAgentTool(
		"list_my_projects",
		"Lists the projects the user is a member of, with their tables (ids and names). Tasks live in tables.",
		objectSchema(map[string]any{}),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ProjectSectionPermissions.PermissionViewProjects)
			if err != nil {
				return "", err
			}

			workspaces, appErr := a.GetProjectWorkspaces(ctx, user)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			projects := []agentProject{}

			for _, workspace := range workspaces {
				project := agentProject{
					ID:          workspace.ID,
					Name:        workspace.Title,
					Description: shortenForAgent(workspace.Description),
					Tables:      []agentTable{},
				}

				tables, appErr := a.GetWorkspaceTables(workspace.ID, user, "nav", 0, 0)
				if appErr == nil {
					for _, table := range tables {
						projectTable := agentTable{
							ID:   table.ID,
							Name: agentTableName(table),
						}

						project.Tables = append(project.Tables, projectTable)
					}
				}

				projects = append(projects, project)
			}

			return toolOutput(projects)
		},
	)
}

func (a *App) listTasksTool() agentFuncTool {
	type input struct {
		ProjectID string `json:"project_id"`
		TableID   string `json:"table_id"`
	}

	return newAgentTool(
		"list_tasks",
		"Lists up to 50 tasks of one table in a project, with their fields (name, status, assignee, dates and others).",
		objectSchema(map[string]any{
			"project_id": textField("The project id from list_my_projects."),
			"table_id":   textField("The table id from list_my_projects."),
		}, "project_id", "table_id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ProjectSectionPermissions.PermissionViewProjects)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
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

			filters := model.FilterPayload{Limit: agentTaskLimit}

			table, appErr := a.GetFilteredTableData(ctx, projectID, tableID, "", filters, user, false)
			if appErr != nil {
				return "", errAgentToolNotFound
			}

			tasks := []map[string]any{}

			// The limit counts only top-level tasks; their subtasks come on top.
			for _, row := range table.DataBase {
				if len(tasks) == agentTaskLimit {
					break
				}

				tasks = append(tasks, agentTaskFields(row))
			}

			return toolOutput(tasks)
		},
	)
}

func (a *App) getTaskTool() agentFuncTool {
	type input struct {
		ProjectID string `json:"project_id"`
		TableID   string `json:"table_id"`
		TaskID    string `json:"task_id"`
	}

	return newAgentTool(
		"get_task",
		"Shows one task with all its fields, up to 50 of its subtasks and its 30 newest comments.",
		objectSchema(map[string]any{
			"project_id": textField("The project id."),
			"table_id":   textField("The table id."),
			"task_id":    textField("The task id."),
		}, "project_id", "table_id", "task_id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ProjectSectionPermissions.PermissionViewProjects)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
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

			taskID, err := requireToolText(values.TaskID, "task_id")
			if err != nil {
				return "", err
			}

			task, _, appErr := a.GetItemForTableByID(ctx, projectID, tableID, taskID, user)
			if appErr != nil {
				return "", errAgentToolNotFound
			}

			subtaskRows, appErr := a.GetSubtasks(ctx, projectID, tableID, taskID, user)
			if appErr != nil {
				subtaskRows = []map[string]interface{}{}
			}

			subtasks := []map[string]any{}

			for _, row := range subtaskRows {
				if len(subtasks) == agentTaskLimit {
					break
				}

				subtasks = append(subtasks, agentTaskFields(row))
			}

			comments, appErr := a.GetTaskComments(ctx, projectID, tableID, taskID, user)
			if appErr != nil {
				comments = []model.TaskComment{}
			}

			result := map[string]any{
				"task":     agentTaskFields(task),
				"subtasks": subtasks,
				"comments": a.agentTaskComments(comments),
			}

			return toolOutput(result)
		},
	)
}

func (a *App) agentTaskComments(comments []model.TaskComment) []agentTaskComment {
	comments = slices.DeleteFunc(slices.Clone(comments), func(comment model.TaskComment) bool {
		return strings.TrimSpace(comment.Content) == ""
	})

	slices.SortFunc(comments, func(first model.TaskComment, second model.TaskComment) int {
		return cmp.Compare(first.CreatedAt, second.CreatedAt)
	})

	if len(comments) > agentTaskCommentLimit {
		comments = comments[len(comments)-agentTaskCommentLimit:]
	}

	authorIDs := []string{}

	for _, comment := range comments {
		authorIDs = append(authorIDs, comment.UserID)
	}

	names := a.agentUserNames(uniqueValues(authorIDs))
	result := []agentTaskComment{}

	for _, comment := range comments {
		agentComment := agentTaskComment{
			Author: names[comment.UserID],
			Time:   agentTimeFromNumber(comment.CreatedAt),
			Text:   shortenForAgent(comment.Content),
		}

		result = append(result, agentComment)
	}

	return result
}

func (a *App) listMyTasksTool() agentFuncTool {
	return newAgentTool(
		"list_my_tasks",
		"Lists the tasks assigned to the user across all their projects, grouped by when they are due (for example overdue, today, this week, later).",
		objectSchema(map[string]any{}),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ProjectSectionPermissions.PermissionViewProjects)
			if err != nil {
				return "", err
			}

			page, appErr := a.GetAssignedToMe(ctx, user.ID, "", "", "", agentTaskLimit)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			sections := []map[string]any{}

			for _, section := range page.Sections {
				tasks := []map[string]any{}

				for _, row := range section.Tasks {
					tasks = append(tasks, agentTaskFields(row))
				}

				agentSection := map[string]any{
					"due":   section.Key,
					"total": section.Total,
					"tasks": tasks,
				}

				sections = append(sections, agentSection)
			}

			return toolOutput(map[string]any{"sections": sections, "tables": page.Tables})
		},
	)
}

func (a *App) createProjectTool() agentFuncTool {
	type input struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}

	return newAgentTool(
		"create_project",
		"Creates a new project. The user becomes its admin.",
		objectSchema(map[string]any{
			"name":        textField("The project name."),
			"description": textField("Optional. What the project is about."),
		}, "name"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ProjectSectionPermissions.PermissionCreateProject)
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

			workspace, appErr := a.CreateProjectWorkspace(user.ID, name, strings.TrimSpace(values.Description))
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			created := map[string]string{
				"result":     "created",
				"project_id": workspace.ID,
				"name":       workspace.Title,
			}

			return toolOutput(created)
		},
	)
}

func (a *App) createTableTool() agentFuncTool {
	type input struct {
		ProjectID    string `json:"project_id"`
		Name         string `json:"name"`
		WithSubtasks bool   `json:"with_subtasks"`
	}

	return newAgentTool(
		"create_table",
		"Creates a new table in a project. Tasks are created in tables. With with_subtasks, its tasks can have subtasks.",
		objectSchema(map[string]any{
			"project_id":    textField("The project id from list_my_projects."),
			"name":          textField("The table name."),
			"with_subtasks": map[string]any{"type": "boolean", "description": "True to let its tasks have subtasks. Defaults to false."},
		}, "project_id", "name"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ProjectSectionPermissions.PermissionViewProjects)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			projectID, err := requireToolText(values.ProjectID, "project_id")
			if err != nil {
				return "", err
			}

			name, err := requireToolText(values.Name, "name")
			if err != nil {
				return "", err
			}

			table, appErr := a.CreateWorkspaceTable(ctx, projectID, name, false, "", user, false, false, "", "", values.WithSubtasks)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			created := map[string]any{
				"result":        "created",
				"project_id":    projectID,
				"table_id":      table.ID,
				"name":          agentTableName(*table),
				"with_subtasks": table.SubtaskProject != nil,
			}

			return toolOutput(created)
		},
	)
}

func (a *App) createTaskTool() agentFuncTool {
	type input struct {
		ProjectID    string `json:"project_id"`
		TableID      string `json:"table_id"`
		Name         string `json:"name"`
		Description  string `json:"description"`
		AssigneeID   string `json:"assignee_id"`
		DueDate      string `json:"due_date"`
		ParentTaskID string `json:"parent_task_id"`
	}

	return newAgentTool(
		"create_task",
		"Creates a task in a project's table. If no table fits, create one with create_table first. To create a subtask, pass the parent task's id as parent_task_id.",
		objectSchema(map[string]any{
			"project_id":     textField("The project id from list_my_projects."),
			"table_id":       textField("The table id from list_my_projects."),
			"name":           textField("The task name."),
			"description":    textField("Optional. More detail about the task."),
			"assignee_id":    textField("Optional. The id of the person to assign, from find_people. They must be in the project."),
			"due_date":       textField("Optional. The due date as YYYY-MM-DD."),
			"parent_task_id": textField("Optional. Makes this a subtask of that task."),
		}, "project_id", "table_id", "name"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ProjectSectionPermissions.PermissionViewProjects)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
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

			fields := model.NewTaskFields{
				Assignee:    strings.TrimSpace(values.AssigneeID),
				DueDate:     model.TaskDay(strings.TrimSpace(values.DueDate)),
				Description: strings.TrimSpace(values.Description),
			}

			parentTaskID := strings.TrimSpace(values.ParentTaskID)

			task, appErr := a.CreateWorkspaceTask(ctx, projectID, tableID, name, "", "", fields, user, parentTaskID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(map[string]any{"result": "created", "task": agentTaskFields(*task)})
		},
	)
}

type agentTaskChange struct {
	field string
	value string
}

func (a *App) updateTaskTool() agentFuncTool {
	type input struct {
		ProjectID   string `json:"project_id"`
		TableID     string `json:"table_id"`
		TaskID      string `json:"task_id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Status      string `json:"status"`
		AssigneeID  string `json:"assignee_id"`
		StartDate   string `json:"start_date"`
		DueDate     string `json:"due_date"`
	}

	return newAgentTool(
		"update_task",
		"Changes a task: its name, description, status, assignee, start date or due date. Give only what changes.",
		objectSchema(map[string]any{
			"project_id":  textField("The project id from list_my_projects."),
			"table_id":    textField("The table id from list_my_projects."),
			"task_id":     textField("The task id from list_tasks or list_my_tasks."),
			"name":        textField("Optional. The new task name."),
			"description": textField("Optional. The new description."),
			"status":      textField("Optional. The new status, by its name as the table shows it, for example Done."),
			"assignee_id": textField("Optional. The id of the person to assign, from find_people; they must be in the project. Use none to unassign."),
			"start_date":  textField("Optional. The new start date as YYYY-MM-DD."),
			"due_date":    textField("Optional. The new due date as YYYY-MM-DD."),
		}, "project_id", "table_id", "task_id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ProjectSectionPermissions.PermissionViewProjects)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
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

			taskID, err := requireToolText(values.TaskID, "task_id")
			if err != nil {
				return "", err
			}

			changes := []agentTaskChange{}

			name := strings.TrimSpace(values.Name)
			if name != "" {
				changes = append(changes, agentTaskChange{field: "name", value: name})
			}

			description := strings.TrimSpace(values.Description)
			if description != "" {
				changes = append(changes, agentTaskChange{field: "description", value: description})
			}

			statusName := strings.TrimSpace(values.Status)
			if statusName != "" {
				statusID, err := a.agentTaskStatusID(ctx, user, projectID, tableID, statusName)
				if err != nil {
					return "", err
				}

				changes = append(changes, agentTaskChange{field: "status", value: statusID})
			}

			assigneeID := strings.TrimSpace(values.AssigneeID)
			if strings.EqualFold(assigneeID, "none") {
				changes = append(changes, agentTaskChange{field: "assignee", value: ""})
			} else if assigneeID != "" {
				changes = append(changes, agentTaskChange{field: "assignee", value: assigneeID})
			}

			startDate := strings.TrimSpace(values.StartDate)
			if startDate != "" {
				changes = append(changes, agentTaskChange{field: "start_date", value: startDate})
			}

			dueDate := strings.TrimSpace(values.DueDate)
			if dueDate != "" {
				changes = append(changes, agentTaskChange{field: "due_date", value: dueDate})
			}

			if len(changes) == 0 {
				return "", errors.New("give at least one field to change")
			}

			changed := []string{}

			for _, change := range changes {
				_, appErr := a.UpdateWorkspaceTask(ctx, projectID, tableID, taskID, change.field, change.value, user, "")
				if appErr != nil {
					return "", agentTaskUpdateError(change.field, changed, appErr)
				}

				changed = append(changed, change.field)
			}

			return toolOutput(map[string]any{"result": "updated", "changed": changed})
		},
	)
}

// Each field is saved on its own, so when one fails the model is told which
// ones were already changed and need no second try.
func agentTaskUpdateError(field string, changed []string, appErr *model.AppError) error {
	reason := agentToolError(appErr).Error()

	if len(changed) == 0 {
		return fmt.Errorf("%s was not changed: %s", field, reason)
	}

	return fmt.Errorf("%s was not changed: %s. Already changed: %s", field, reason, strings.Join(changed, ", "))
}

func (a *App) agentTaskStatusID(ctx context.Context, user model.User, projectID string, tableID string, wanted string) (string, error) {
	_, options, appErr := a.GetTableStatusTypes(ctx, projectID, tableID, user)
	if appErr != nil {
		return "", agentToolError(appErr)
	}

	names := []string{}

	for _, option := range options {
		if option["id"] == wanted || strings.EqualFold(option["name"], wanted) {
			return option["id"], nil
		}

		names = append(names, option["name"])
	}

	if len(names) == 0 {
		return "", errors.New("this table has no statuses")
	}

	return "", fmt.Errorf("there is no status %q in this table; its statuses are: %s", wanted, strings.Join(names, ", "))
}

func (a *App) commentOnTaskTool() agentFuncTool {
	type input struct {
		ProjectID string `json:"project_id"`
		TableID   string `json:"table_id"`
		TaskID    string `json:"task_id"`
		Text      string `json:"text"`
	}

	return newAgentTool(
		"comment_on_task",
		"Adds a comment to a task as the user.",
		objectSchema(map[string]any{
			"project_id": textField("The project id."),
			"table_id":   textField("The table id."),
			"task_id":    textField("The task id."),
			"text":       textField("The comment."),
		}, "project_id", "table_id", "task_id", "text"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.ProjectSectionPermissions.PermissionViewProjects)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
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

			taskID, err := requireToolText(values.TaskID, "task_id")
			if err != nil {
				return "", err
			}

			text, err := requireToolText(values.Text, "text")
			if err != nil {
				return "", err
			}

			_, appErr := a.AddTaskComment(ctx, projectID, tableID, taskID, text, user, nil)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(map[string]string{"result": "commented"})
		},
	)
}
