// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/golang-migrate/migrate/v4"
	migrateMysql "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"github.com/twigex/twigex/config"
	"github.com/twigex/twigex/db"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/store"
	"github.com/twigex/twigex/store/sqlstore"
)

// This test runs list_tasks on a real project table: the project, table and
// tasks are made with the agent's own tools on a fresh, migrated database,
// opened the way the server opens it. It needs a MySQL or MariaDB server in
// TEST_MYSQL_DSN.

func openMigratedDatabase(t *testing.T) *sql.DB {
	t.Helper()

	database, _ := openMigratedDatabaseWithLink(t)

	return database
}

func openMigratedDatabaseWithLink(t *testing.T) (*sql.DB, string) {
	t.Helper()

	link := os.Getenv("TEST_MYSQL_DSN")
	if link == "" {
		t.Skip("TEST_MYSQL_DSN is not set")
	}

	settings, err := mysql.ParseDSN(link)
	if err != nil {
		t.Fatalf("TEST_MYSQL_DSN: %v", err)
	}

	settings.DBName = ""
	settings.MultiStatements = true

	root, err := sql.Open("mysql", settings.FormatDSN())
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	databaseName := fmt.Sprintf("agent_tasks_test_%d", time.Now().UnixNano())

	_, err = root.Exec("CREATE DATABASE `" + databaseName + "`")
	if err != nil {
		t.Fatalf("create database: %v", err)
	}

	t.Cleanup(func() {
		_, _ = root.Exec("DROP DATABASE `" + databaseName + "`")
		root.Close()
	})

	settings.DBName = databaseName

	migrationConnection, err := sql.Open("mysql", settings.FormatDSN())
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer migrationConnection.Close()

	driver, err := migrateMysql.WithInstance(migrationConnection, &migrateMysql.Config{})
	if err != nil {
		t.Fatalf("migrate driver: %v", err)
	}

	source, err := iofs.New(db.FS, "mysql")
	if err != nil {
		t.Fatalf("migrate source: %v", err)
	}

	migrations, err := migrate.NewWithInstance("iofs", source, "mysql", driver)
	if err != nil {
		t.Fatalf("migrate: %v", err)
	}

	err = migrations.Up()
	if err != nil && err != migrate.ErrNoChange {
		t.Fatalf("migrate up: %v", err)
	}

	// The server reads dates as times, which is what list_tasks gets.
	settings.MultiStatements = false
	settings.ParseTime = true

	link = settings.FormatDSN()

	database, err := sql.Open("mysql", link)
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	t.Cleanup(func() { database.Close() })

	return database, link
}

func realTaskApp(t *testing.T, database *sql.DB) *App {
	t.Helper()

	workspaces, err := sqlstore.NewWorkspaceRepository(database)
	if err != nil {
		t.Fatalf("workspace store: %v", err)
	}

	users, err := sqlstore.NewUserRepository(database)
	if err != nil {
		t.Fatalf("user store: %v", err)
	}

	roles, err := sqlstore.NewRoleRepository(database)
	if err != nil {
		t.Fatalf("role store: %v", err)
	}

	notifications, err := sqlstore.NewNotificationRepository(database)
	if err != nil {
		t.Fatalf("notification store: %v", err)
	}

	activity, err := sqlstore.NewActivityRepository(database)
	if err != nil {
		t.Fatalf("activity store: %v", err)
	}

	return &App{
		Store: store.Store{Workspace: workspaces, User: users, Roles: roles, Notifications: notifications, Activity: activity},
		ConfigStore: config.ConfigStore{Config: &model.ServerConfig{
			SqlSettings: model.SqlSettings{QueryTimeout: model.NewInt(25)},
		}},
	}
}

func TestListTasksSummaryMatchesARealProjectTable(t *testing.T) {
	database := openMigratedDatabase(t)
	a := realTaskApp(t, database)

	admin := model.User{ID: "admin-user", Role: model.SystemAdminRoleId, Username: "admin"}

	people := []model.NewUser{
		{Email: "anna@example.com", Username: "anna", Name: "Anna", LastName: "Kalniņa"},
		{Email: "janis@example.com", Username: "janis", Name: "Jānis", LastName: "Ozols"},
		{Email: "liga@example.com", Username: "liga", Name: "Līga", LastName: "Bērziņa"},
	}

	personIDs := []string{}

	for _, person := range people {
		person.Role = model.SystemUserRoleId
		person.Password = "not-used-here-1"

		created, err := a.Store.User.Create(person)
		if err != nil {
			t.Fatalf("create user: %v", err)
		}

		personIDs = append(personIDs, created.ID)
	}

	project := runAgentTool(t, a.createProjectTool(), admin, `{"name":"Spring launch"}`)
	projectID := project["project_id"].(string)

	_, appErr := a.AddMemberToWorkspace(projectID, personIDs, admin)
	if appErr != nil {
		t.Fatalf("add members: %v", appErr)
	}

	table := runAgentTool(t, a.createTableTool(), admin, fmt.Sprintf(`{"project_id":%q,"name":"Launch plan","with_subtasks":true}`, projectID))
	tableID := fmt.Sprint(table["table_id"])

	// A new table has only its two finished statuses; people add the
	// open ones.
	statusTable := linkedStatusTable(t, database, tableID)

	for _, openStatus := range []string{"Darāmais", "In progress"} {
		_, err := database.Exec("INSERT INTO `"+statusTable+"` (id, name, color, status_type) VALUES (?, ?, '#2563eb', NULL)", model.NewID(), openStatus)
		if err != nil {
			t.Fatalf("add a status: %v", err)
		}
	}

	statusNames := realStatusNames(t, database, tableID)

	today := time.Now().UTC()
	dueOffsets := []int{-20, -1, 0, 3, 7, 8, 40, 9999}
	assignees := append([]string{""}, personIDs...)

	taskIDs := []string{}

	for index := range 45 {
		input := map[string]any{
			"project_id":  projectID,
			"table_id":    tableID,
			"name":        fmt.Sprintf("Task %02d — %s", index, strings.Repeat("Sagatavot prezentāciju klientam ", 6)),
			"description": strings.Repeat("Details that make the task list long. ", 8),
		}

		if assignees[index%len(assignees)] != "" {
			input["assignee_id"] = assignees[index%len(assignees)]
		}

		offset := dueOffsets[index%len(dueOffsets)]
		if offset != 9999 {
			input["due_date"] = today.AddDate(0, 0, offset).Format(time.DateOnly)
		}

		created := runAgentTool(t, a.createTaskTool(), admin, jsonText(t, input))
		task := created["task"].(map[string]any)
		taskID := fmt.Sprint(task["id"])
		taskIDs = append(taskIDs, taskID)

		statusName := statusNames[index%len(statusNames)]
		update := fmt.Sprintf(`{"project_id":%q,"table_id":%q,"task_id":%q,"status":%q}`, projectID, tableID, taskID, statusName)
		runAgentTool(t, a.updateTaskTool(), admin, update)
	}

	for index := range 5 {
		input := fmt.Sprintf(`{"project_id":%q,"table_id":%q,"name":"Subtask %d","parent_task_id":%q,"due_date":%q}`,
			projectID, tableID, index, taskIDs[index], today.AddDate(0, 0, -3).Format(time.DateOnly))
		runAgentTool(t, a.createTaskTool(), admin, input)
	}

	// One task keeps the id of a status that was deleted since.
	var taskTable string

	err := database.QueryRow("SELECT name FROM workspace_tables WHERE id = ?", tableID).Scan(&taskTable)
	if err != nil {
		t.Fatalf("task table: %v", err)
	}

	_, err = database.Exec("UPDATE `"+taskTable+"` SET status = 'a-deleted-status' WHERE id = ?", taskIDs[10])
	if err != nil {
		t.Fatalf("delete a status: %v", err)
	}

	listInput := fmt.Sprintf(`{"project_id":%q,"table_id":%q}`, projectID, tableID)

	output, err := a.listTasksTool().Run(context.Background(), admin, listInput)
	if err != nil {
		t.Fatalf("list_tasks: %v", err)
	}

	summary := agentTaskSummary{}

	err = json.Unmarshal([]byte(output), &summary)
	if err != nil || !summary.Summarized {
		t.Fatalf("want a summary, got %.300s", output)
	}

	want := expectedTaskSummary(t, database, tableID, today)

	if len(want.byStatus) < 4 || want.due.Finished == 0 || want.due.Overdue == 0 || want.due.DueLater == 0 {
		t.Fatalf("want test data with open, finished, overdue and later tasks, got %+v", want)
	}

	if summary.TaskCount != 50 || summary.TopLevelTasks != 45 || summary.Subtasks != 5 || summary.MaybeMore {
		t.Errorf("want 50 tasks, 45 top-level and 5 subtasks, all listed, got %d, %d, %d (maybe more: %v)", summary.TaskCount, summary.TopLevelTasks, summary.Subtasks, summary.MaybeMore)
	}

	if fmt.Sprint(countsByName(summary.ByStatus)) != fmt.Sprint(want.byStatus) {
		t.Errorf("by status: want %v, got %v", want.byStatus, countsByName(summary.ByStatus))
	}

	if fmt.Sprint(countsByName(summary.ByAssignee)) != fmt.Sprint(want.byAssignee) {
		t.Errorf("by assignee: want %v, got %v", want.byAssignee, countsByName(summary.ByAssignee))
	}

	if summary.Due != want.due {
		t.Errorf("due: want %+v, got %+v", want.due, summary.Due)
	}

	if fmt.Sprint(summary.FinishedStatuses) != "[Cancelled Completed]" {
		t.Errorf("want the finished statuses named, got %v", summary.FinishedStatuses)
	}

	checkReadableTasksAgainstSQL(t, database, taskTable, statusTable, listAllTasks(t, a, admin, listInput))

	task := runAgentTool(t, a.getTaskTool(), admin, fmt.Sprintf(`{"project_id":%q,"table_id":%q,"task_id":%q}`, projectID, tableID, taskIDs[1]))
	shownTask := task["task"].(map[string]any)
	subtasks := task["subtasks"].([]any)

	if shownTask["assignee"] != "Anna Kalniņa" || shownTask["status"] == nil || len(subtasks) != 1 || subtasks[0].(map[string]any)["name"] != "Subtask 1" {
		t.Errorf("want get_task with names and its subtask, got %v and %v", shownTask, subtasks)
	}

	fmt.Printf("summary of a real table: %d characters instead of %d\n%s\n", len(output), len(listAllTasks(t, a, admin, listInput)), output)
}

// checkReadableTasksAgainstSQL checks that every task in the full list shows
// the names and days the table holds.
func checkReadableTasksAgainstSQL(t *testing.T, database *sql.DB, taskTable string, statusTable string, output string) {
	t.Helper()

	tasks := []map[string]any{}

	err := json.Unmarshal([]byte(output), &tasks)
	if err != nil || len(tasks) != 50 {
		t.Fatalf("want 50 tasks, got %.300s", output)
	}

	query := "SELECT task.id, " +
		"CASE WHEN COALESCE(task.status, '') = '' THEN '' WHEN s.id IS NULL THEN '(unknown status)' ELSE s.name END, " +
		"COALESCE(TRIM(CONCAT(COALESCE(u.name, ''), ' ', COALESCE(u.lastname, ''))), ''), COALESCE(task.assignee, ''), " +
		"COALESCE(DATE_FORMAT(task.due_date, '%Y-%m-%d'), ''), CAST(task.created_at AS CHAR) " +
		"FROM `" + taskTable + "` task " +
		"LEFT JOIN `" + statusTable + "` s ON s.id = task.status " +
		"LEFT JOIN users u ON u.id = task.assignee COLLATE utf8mb4_unicode_ci"

	rows, err := database.Query(query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer rows.Close()

	byID := map[string][]string{}

	for rows.Next() {
		var id, status, assignee, assigneeID, due, created string

		err = rows.Scan(&id, &status, &assignee, &assigneeID, &due, &created)
		if err != nil {
			t.Fatalf("scan: %v", err)
		}

		byID[id] = []string{status, assignee, assigneeID, due, created}
	}

	for _, task := range tasks {
		want := byID[fmt.Sprint(task["id"])]
		if want == nil {
			t.Fatalf("task %v is not in the table", task["id"])
		}

		seconds, _ := strconv.ParseInt(want[4], 10, 64)
		wantCreated := time.Unix(seconds, 0).UTC().Format(agentTimeLayout)

		shown := []string{textOrEmpty(task["status"]), textOrEmpty(task["assignee"]), textOrEmpty(task["assignee_id"]), textOrEmpty(task["due_date"]), textOrEmpty(task["created_at"])}
		expected := []string{want[0], want[1], want[2], want[3], wantCreated}

		if fmt.Sprint(shown) != fmt.Sprint(expected) {
			t.Errorf("task %v: want status, assignee, id, due and created %q, got %q", task["id"], expected, shown)
		}

		for field, value := range task {
			if value == nil {
				t.Errorf("task %v: want no empty %s", task["id"], field)
			}
		}
	}
}

func textOrEmpty(value any) string {
	if value == nil {
		return ""
	}

	return fmt.Sprint(value)
}

type expectedTasks struct {
	byStatus   map[string]int
	byAssignee map[string]int
	due        agentTaskDueCounts
}

// expectedTaskSummary works the summary out again from the table itself,
// with SQL and plain code kept apart from the summary's own.
func expectedTaskSummary(t *testing.T, database *sql.DB, tableID string, today time.Time) expectedTasks {
	t.Helper()

	var taskTable string

	err := database.QueryRow("SELECT name FROM workspace_tables WHERE id = ?", tableID).Scan(&taskTable)
	if err != nil {
		t.Fatalf("task table: %v", err)
	}

	statusTable := linkedStatusTable(t, database, tableID)

	query := "SELECT CASE WHEN COALESCE(task.status, '') = '' THEN '(no status)' WHEN s.id IS NULL THEN '(unknown status)' ELSE s.name END, " +
		"COALESCE(s.status_type, ''), " +
		"COALESCE(NULLIF(TRIM(CONCAT(COALESCE(u.name, ''), ' ', COALESCE(u.lastname, ''))), ''), '(nobody)'), " +
		"COALESCE(DATE_FORMAT(task.due_date, '%Y-%m-%d'), '') " +
		"FROM `" + taskTable + "` task " +
		"LEFT JOIN `" + statusTable + "` s ON s.id = task.status " +
		"LEFT JOIN users u ON u.id = task.assignee COLLATE utf8mb4_unicode_ci"

	rows, err := database.Query(query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer rows.Close()

	todayText := today.Format(time.DateOnly)
	weekLater := today.AddDate(0, 0, 7).Format(time.DateOnly)

	want := expectedTasks{byStatus: map[string]int{}, byAssignee: map[string]int{}}
	want.due.Today = todayText

	for rows.Next() {
		var status, statusType, assignee, due string

		err = rows.Scan(&status, &statusType, &assignee, &due)
		if err != nil {
			t.Fatalf("scan: %v", err)
		}

		want.byStatus[status]++
		want.byAssignee[assignee]++

		if statusType == "Done" || statusType == "Closed" {
			want.due.Finished++
			continue
		}

		switch {
		case due == "":
			want.due.NoDueDate++
		case due < todayText:
			want.due.Overdue++

			if want.due.EarliestOverdue == "" || due < want.due.EarliestOverdue {
				want.due.EarliestOverdue = due
			}
		case due == todayText:
			want.due.DueToday++
		case due <= weekLater:
			want.due.DueInNext7Days++
		default:
			want.due.DueLater++
		}
	}

	return want
}

func linkedStatusTable(t *testing.T, database *sql.DB, tableID string) string {
	t.Helper()

	var statusTable string

	query := "SELECT wt.name FROM workspace_relationships r JOIN workspace_tables wt ON wt.id = r.linked_table_id WHERE r.table_id = ? AND r.table_name = 'status'"

	err := database.QueryRow(query, tableID).Scan(&statusTable)
	if err != nil {
		t.Fatalf("status table: %v", err)
	}

	return statusTable
}

func realStatusNames(t *testing.T, database *sql.DB, tableID string) []string {
	t.Helper()

	rows, err := database.Query("SELECT name FROM `" + linkedStatusTable(t, database, tableID) + "` ORDER BY name")
	if err != nil {
		t.Fatalf("statuses: %v", err)
	}
	defer rows.Close()

	names := []string{}

	for rows.Next() {
		var name string

		err = rows.Scan(&name)
		if err != nil {
			t.Fatalf("scan: %v", err)
		}

		names = append(names, name)
	}

	if len(names) == 0 {
		t.Fatal("want the new table to have statuses")
	}

	return names
}

func countsByName(counts []agentTaskCount) map[string]int {
	byName := map[string]int{}

	for _, count := range counts {
		byName[count.Name] += count.Tasks
	}

	return byName
}

func listAllTasks(t *testing.T, a *App, user model.User, listInput string) string {
	t.Helper()

	output, err := a.listTasksTool().Run(context.Background(), user, strings.TrimSuffix(listInput, "}")+`,"tasks_only":true}`)
	if err != nil {
		t.Fatalf("list_tasks: %v", err)
	}

	return output
}

func jsonText(t *testing.T, value any) string {
	t.Helper()

	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}

	return string(encoded)
}

func runAgentTool(t *testing.T, tool agentFuncTool, user model.User, input string) map[string]any {
	t.Helper()

	output, err := tool.Run(context.Background(), user, input)
	if err != nil {
		t.Fatalf("%s: %v", tool.Definition().Name, err)
	}

	result := map[string]any{}

	err = json.Unmarshal([]byte(output), &result)
	if err != nil {
		t.Fatalf("decode %s: %v", strings.TrimSpace(output), err)
	}

	return result
}
