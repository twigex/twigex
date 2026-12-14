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
	"strconv"
	"strings"
	"time"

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
		{tool: a.listColumnsTool(), onByDefault: true},
		{tool: a.createProjectTool(), onByDefault: false, changesData: true},
		{tool: a.createTableTool(), onByDefault: false, changesData: true},
		{tool: a.addColumnTool(), onByDefault: false, changesData: true},
		{tool: a.createTaskTool(), onByDefault: false, changesData: true},
		{tool: a.updateTaskTool(), onByDefault: false, changesData: true},
		{tool: a.commentOnTaskTool(), onByDefault: false, changesData: true},
		{tool: a.addProjectMembersTool(), onByDefault: false, changesData: true},
	}
}

func agentTimeFromNumber(value int64, location *time.Location) string {
	if value > agentMillisecondsAfter {
		return agentTimeFromMilliseconds(value, location)
	}

	return agentTimeFromSeconds(value, location)
}

// The task fields that hold a person's id, and those that hold a moment as
// Unix seconds.
var (
	agentTaskPeopleFields = []string{"assignee", "created_by"}
	agentTaskMomentFields = []string{"created_at", "updated_at"}
)

// agentTaskFields keeps the fields of a task row that read well as text and
// drops long or deeply nested values, so a big table does not flood the model.
// People are named next to their id, options such as the status by their
// name, and dates and moments are written as dates, so the model does not
// have to look them up or work them out.
func agentTaskFields(row map[string]interface{}, people map[string]string, location *time.Location) map[string]any {
	fields := map[string]any{}

	for name, value := range row {
		if value == nil {
			continue
		}

		if slices.Contains(agentTaskPeopleFields, name) {
			personID := fmt.Sprint(value)

			if personID != "" {
				fields[name] = nameOrID(people, personID)
				fields[name+"_id"] = personID
			}

			continue
		}

		if slices.Contains(agentTaskMomentFields, name) {
			seconds, err := strconv.ParseInt(fmt.Sprint(value), 10, 64)
			if err == nil && seconds > 0 {
				fields[name] = agentTimeFromNumber(seconds, location)
			}

			continue
		}

		switch typed := value.(type) {
		case *model.TaskOrderField:
			fields[name] = agentOptionName(name, typed)
			continue

		case time.Time:
			fields[name] = agentTaskTime(typed, location)
			continue

		case string:
			if typed != "" {
				fields[name] = shortenForAgent(typed)
			}

			continue
		}

		encoded, err := json.Marshal(value)
		if err != nil || len(encoded) > agentTaskFieldMaxLength {
			continue
		}

		// An empty list or nothing at all says nothing about the task.
		isEmpty := string(encoded) == "null" || string(encoded) == "[]" || string(encoded) == "{}"
		if isEmpty {
			continue
		}

		fields[name] = value
	}

	return fields
}

// agentOptionName is the name of a chosen option, such as a status. An empty
// option is one that was deleted since it was chosen.
func agentOptionName(field string, option *model.TaskOrderField) string {
	if option != nil && option.Name != "" {
		return option.Name
	}

	if field == "status" {
		return agentUnknownStatus
	}

	return "(unknown)"
}

// agentTaskTime writes a day, such as a due date, as the day alone.
func agentTaskTime(moment time.Time, location *time.Location) string {
	utc := moment.UTC()

	isDay := utc.Hour() == 0 && utc.Minute() == 0 && utc.Second() == 0 && utc.Nanosecond() == 0
	if isDay {
		return utc.Format(time.DateOnly)
	}

	return moment.In(location).Format(agentTimeLayout)
}

// agentTaskPeople names the people the tasks are assigned to or made by.
func (a *App) agentTaskPeople(rows []map[string]any) map[string]string {
	personIDs := []string{}

	for _, row := range rows {
		for _, field := range agentTaskPeopleFields {
			personIDs = append(personIDs, taskText(row, field))
		}
	}

	return a.agentUserNames(uniqueValues(personIDs))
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
						// A select column keeps its options in a table of
						// its own, and a link column its links; neither
						// holds tasks.
						isOptionTable := table.SingleSelect
						isLinkTable := table.Linked && table.DisplayName.String == ""

						if isOptionTable || isLinkTable {
							continue
						}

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
		TasksOnly bool   `json:"tasks_only"`
	}

	return newAgentTool(
		"list_tasks",
		"Lists up to 50 tasks of one table in a project, with their fields (name, status, assignee, dates and others). A long list comes back as an exact summary instead: counts by status, assignee and due date, and the first tasks.",
		objectSchema(map[string]any{
			"project_id": textField("The project id from list_my_projects."),
			"table_id":   textField("The table id from list_my_projects."),
			"tasks_only": map[string]any{"type": "boolean", "description": "Optional. True to get every task with all its fields even when the list is long."},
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

			table, appErr := a.GetFilteredTableData(ctx, projectID, tableID, "", filters, user, true)
			if appErr != nil {
				return "", errAgentToolNotFound
			}

			// The limit counts only top-level tasks; their subtasks come on top.
			rows := table.DataBase
			if len(rows) > agentTaskLimit {
				rows = rows[:agentTaskLimit]
			}

			people := a.agentTaskPeople(rows)
			titles := a.agentColumnTitles(ctx, user, projectID, tableID)
			tasks := []map[string]any{}

			for _, row := range rows {
				fields := agentTaskFields(row, people, agentClockOf(ctx, user).location)
				tasks = append(tasks, agentFieldsByTitle(fields, titles))
			}

			tasksOutput, err := toolOutput(tasks)
			if err != nil {
				return "", err
			}

			if !needsAgentSummary(len(tasksOutput), values.TasksOnly) {
				return tasksOutput, nil
			}

			names := a.agentTaskNames(ctx, user, projectID, tableID, people)
			today := time.Now().In(agentClockOf(ctx, user).location)
			rowsCut := len(table.DataBase) > len(rows)
			tasksLeft := table.RootTotal > topLevelTaskCount(table.DataBase)
			maybeMore := rowsCut || tasksLeft

			summary := summarizeTasks(rows, names, today, maybeMore)

			summaryOutput, err := toolOutput(summary)
			if err != nil {
				return "", err
			}

			if len(summaryOutput) >= len(tasksOutput) {
				return tasksOutput, nil
			}

			return summaryOutput, nil
		},
	)
}

func topLevelTaskCount(rows []map[string]any) int {
	count := 0

	for _, row := range rows {
		if !isSubtask(row) {
			count++
		}
	}

	return count
}

// agentTaskNames looks up the names of a table's statuses. Without them the
// summary still counts the tasks, by id.
func (a *App) agentTaskNames(ctx context.Context, user model.User, projectID string, tableID string, people map[string]string) agentTaskNames {
	names := agentTaskNames{statuses: map[string]string{}, people: people}

	doneIDs, options, appErr := a.GetTableStatusTypes(ctx, projectID, tableID, user)
	if appErr == nil {
		names.doneStatuses = doneIDs

		for _, option := range options {
			names.statuses[option["id"]] = option["name"]
		}
	}

	return names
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

			if len(subtaskRows) > agentTaskLimit {
				subtaskRows = subtaskRows[:agentTaskLimit]
			}

			people := a.agentTaskPeople(append([]map[string]any{task}, subtaskRows...))
			titles := a.agentColumnTitles(ctx, user, projectID, tableID)
			subtasks := []map[string]any{}

			for _, row := range subtaskRows {
				fields := agentTaskFields(row, people, agentClockOf(ctx, user).location)
				subtasks = append(subtasks, agentFieldsByTitle(fields, titles))
			}

			comments, appErr := a.GetTaskComments(ctx, projectID, tableID, taskID, user)
			if appErr != nil {
				comments = []model.TaskComment{}
			}

			taskFields := agentTaskFields(task, people, agentClockOf(ctx, user).location)

			result := map[string]any{
				"task":     agentFieldsByTitle(taskFields, titles),
				"subtasks": subtasks,
				"comments": a.agentTaskComments(comments, agentClockOf(ctx, user).location),
			}

			return toolOutput(result)
		},
	)
}

// agentTaskComments leaves out the activity lines the task page shows among
// the comments, such as "task_created", which say nothing a person wrote.
func (a *App) agentTaskComments(comments []model.TaskComment, location *time.Location) []agentTaskComment {
	comments = slices.DeleteFunc(slices.Clone(comments), func(comment model.TaskComment) bool {
		isActivity := comment.ActivityType != ""
		isEmpty := strings.TrimSpace(comment.Content) == ""

		return isActivity || isEmpty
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
			Time:   agentTimeFromNumber(comment.CreatedAt, location),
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

			allTasks := []map[string]any{}

			for _, section := range page.Sections {
				allTasks = append(allTasks, section.Tasks...)
			}

			people := a.agentTaskPeople(allTasks)
			sections := []map[string]any{}

			for _, section := range page.Sections {
				tasks := []map[string]any{}

				for _, row := range section.Tasks {
					tasks = append(tasks, agentTaskFields(row, people, agentClockOf(ctx, user).location))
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
		ProjectID    string         `json:"project_id"`
		TableID      string         `json:"table_id"`
		Name         string         `json:"name"`
		Description  string         `json:"description"`
		AssigneeID   string         `json:"assignee_id"`
		DueDate      string         `json:"due_date"`
		ParentTaskID string         `json:"parent_task_id"`
		Columns      map[string]any `json:"columns"`
	}

	return newAgentTool(
		"create_task",
		"Creates a task in a project's table. If no table fits, create one with create_table first. To create a subtask, pass the parent task's id as parent_task_id. Custom columns, from list_columns, go in columns.",
		objectSchema(map[string]any{
			"project_id":     textField("The project id from list_my_projects."),
			"table_id":       textField("The table id from list_my_projects."),
			"name":           textField("The task name."),
			"description":    textField("Optional. More detail about the task."),
			"assignee_id":    textField("Optional. The id of the person to assign, from find_people. They must be in the project."),
			"due_date":       textField("Optional. The due date as YYYY-MM-DD."),
			"parent_task_id": textField("Optional. Makes this a subtask of that task."),
			"columns":        agentTaskColumnsField(),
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

			assigneeID := strings.TrimSpace(values.AssigneeID)

			fields := model.NewTaskFields{
				Assignee:    assigneeID,
				DueDate:     model.TaskDay(strings.TrimSpace(values.DueDate)),
				Description: strings.TrimSpace(values.Description),
			}

			parentTaskID := strings.TrimSpace(values.ParentTaskID)

			task, appErr := a.CreateWorkspaceTask(ctx, projectID, tableID, name, "", "", fields, user, parentTaskID)
			if appErr != nil {
				return "", a.agentAssigneeError(ctx, projectID, assigneeID, appErr)
			}

			people := a.agentTaskPeople([]map[string]any{*task})
			taskID := fmt.Sprint((*task)["id"])

			set, err := a.setAgentTaskColumns(ctx, user, projectID, tableID, taskID, values.Columns)
			if err != nil {
				return "", fmt.Errorf("the task %s was created, but its columns were not all set (set: %s): %w", taskID, strings.Join(set, ", "), err)
			}

			return toolOutput(map[string]any{"result": "created", "task": agentTaskFields(*task, people, agentClockOf(ctx, user).location), "columns_set": set})
		},
	)
}

type agentTaskChange struct {
	field string
	value string
}

func (a *App) updateTaskTool() agentFuncTool {
	type input struct {
		ProjectID   string         `json:"project_id"`
		TableID     string         `json:"table_id"`
		TaskID      string         `json:"task_id"`
		Name        string         `json:"name"`
		Description string         `json:"description"`
		Status      string         `json:"status"`
		AssigneeID  string         `json:"assignee_id"`
		StartDate   string         `json:"start_date"`
		DueDate     string         `json:"due_date"`
		Columns     map[string]any `json:"columns"`
	}

	return newAgentTool(
		"update_task",
		"Changes a task: its name, description, status, assignee, start date or due date, and custom columns from list_columns. Give only what changes.",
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
			"columns":     agentTaskColumnsField(),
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

			if len(changes) == 0 && len(values.Columns) == 0 {
				return "", errors.New("give at least one field to change")
			}

			changed := []string{}

			for _, change := range changes {
				_, appErr := a.UpdateWorkspaceTask(ctx, projectID, tableID, taskID, change.field, change.value, user, "")
				if appErr != nil && change.field == "assignee" {
					reason := a.agentAssigneeError(ctx, projectID, change.value, appErr)
					return "", agentTaskChangeError(change.field, changed, reason)
				}

				if appErr != nil {
					return "", agentTaskUpdateError(change.field, changed, appErr)
				}

				changed = append(changed, change.field)
			}

			set, err := a.setAgentTaskColumns(ctx, user, projectID, tableID, taskID, values.Columns)
			changed = append(changed, set...)

			if err != nil {
				return "", fmt.Errorf("%w. Already changed: %s", err, strings.Join(changed, ", "))
			}

			return toolOutput(map[string]any{"result": "updated", "changed": changed})
		},
	)
}

// agentAssigneeError explains a refusal the task code gives only as
// "request.invalid" when the person is not a project member, so the model is
// told the reason instead of guessing it. The task code checks the user's own
// access first, so this never tells who is in a project the user cannot open.
func (a *App) agentAssigneeError(ctx context.Context, projectID string, personID string, appErr *model.AppError) error {
	isInvalid := appErr.ID == "request.invalid"
	if !isInvalid || personID == "" {
		return agentToolError(appErr)
	}

	members, err := a.Store.Workspace.GetMemberUserIDs(ctx, projectID, []string{personID})
	if err != nil || len(members) > 0 {
		return agentToolError(appErr)
	}

	names := a.agentUserNames([]string{personID})
	name := nameOrID(names, personID)

	return fmt.Errorf("%s is not a member of this project, and only members can be assigned", name)
}

func agentTaskColumnsField() map[string]any {
	return map[string]any{
		"type":        "object",
		"description": "Optional. Custom columns by title or key from list_columns, each with its value: a select's option by name (added when missing), a person's id from find_people, a link's list of task ids in the linked table, a date as YYYY-MM-DD, yes_no as true or false.",
	}
}

// Each field is saved on its own, so when one fails the model is told which
// ones were already changed and need no second try.
func agentTaskUpdateError(field string, changed []string, appErr *model.AppError) error {
	return agentTaskChangeError(field, changed, agentToolError(appErr))
}

func agentTaskChangeError(field string, changed []string, reason error) error {
	if len(changed) == 0 {
		return fmt.Errorf("%s was not changed: %w", field, reason)
	}

	return fmt.Errorf("%s was not changed: %w. Already changed: %s", field, reason, strings.Join(changed, ", "))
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

func (a *App) addProjectMembersTool() agentFuncTool {
	type input struct {
		ProjectID string   `json:"project_id"`
		PersonIDs []string `json:"person_ids"`
	}

	return newAgentTool(
		"add_project_members",
		"Adds people to a project, so tasks can be assigned to them. The user must be allowed to add members to that project. Only when the user asks to add them; if an assignment fails because someone is not a member, ask the user first.",
		objectSchema(map[string]any{
			"project_id": textField("The project id from list_my_projects."),
			"person_ids": textListField("The ids of the people to add, from find_people."),
		}, "project_id", "person_ids"),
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

			personIDs := uniqueValues(values.PersonIDs)
			if len(personIDs) == 0 {
				return "", errors.New("person_ids is required")
			}

			// Checked before anything is read, so the reply never tells who
			// is in a project the user may not add members to.
			canAdd := a.ProjectWorkspaceHasPermission(user, projectID, model.PermissionAddMemberToWorkspace)
			if !canAdd {
				return "", errAgentToolNotFound
			}

			names := a.agentUserNames(personIDs)

			for _, personID := range personIDs {
				if names[personID] == "" {
					return "", fmt.Errorf("there is no person with the id %s; find them with find_people", personID)
				}
			}

			members, storeErr := a.Store.Workspace.GetMemberUserIDs(ctx, projectID, personIDs)
			if storeErr != nil {
				return "", errors.New("could not check the project's members")
			}

			newIDs := []string{}

			for _, personID := range personIDs {
				if !slices.Contains(members, personID) {
					newIDs = append(newIDs, personID)
				}
			}

			if len(newIDs) > 0 {
				_, appErr := a.AddMemberToWorkspace(projectID, newIDs, user)
				if appErr != nil {
					return "", agentToolError(appErr)
				}
			}

			added := []string{}

			for _, personID := range newIDs {
				added = append(added, names[personID])
			}

			alreadyMembers := []string{}

			for _, personID := range members {
				alreadyMembers = append(alreadyMembers, names[personID])
			}

			result := map[string]any{
				"result":          "added",
				"added":           added,
				"already_members": alreadyMembers,
			}

			return toolOutput(result)
		},
	)
}
