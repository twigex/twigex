// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/twigex/twigex/model"
)

var summaryToday = time.Date(2026, 3, 10, 15, 0, 0, 0, time.UTC)

func summaryTaskNames() agentTaskNames {
	return agentTaskNames{
		statuses:     map[string]string{"s-todo": "To do", "s-doing": "Doing", "s-done": "Done", "s-closed": "Won't do"},
		doneStatuses: []string{"s-done", "s-closed"},
		people:       map[string]string{"user-a": "Anna Kalnina", "user-b": "Janis Ozols"},
	}
}

func dueOn(day string) time.Time {
	parsed, _ := time.Parse(time.DateOnly, day)

	return parsed
}

func TestTheTaskSummaryCountsEachTaskOnceInEveryList(t *testing.T) {
	statuses := []any{"s-todo", "s-doing", "s-done", "s-closed", "s-deleted", "", nil}
	assignees := []any{"user-a", "user-b", "user-gone", "", nil}
	dueDays := []any{
		dueOn("2026-03-01"), "2026-03-09", "2026-03-10T00:00:00Z", dueOn("2026-03-17"),
		"2026-03-18", "2027-01-01", nil, "", "0",
	}

	tasks := []map[string]any{}

	for index := range 210 {
		tasks = append(tasks, map[string]any{
			"id":       fmt.Sprintf("t%d", index),
			"name":     fmt.Sprintf("Task %d", index),
			"status":   statuses[index%len(statuses)],
			"assignee": assignees[index%len(assignees)],
			"due_date": dueDays[index%len(dueDays)],
		})
	}

	summary := summarizeTasks(tasks, summaryTaskNames(), summaryToday, false)

	byStatus := 0
	for _, count := range summary.ByStatus {
		byStatus += count.Tasks
	}

	byAssignee := 0
	for _, count := range summary.ByAssignee {
		byAssignee += count.Tasks
	}

	due := summary.Due
	byDue := due.Finished + due.Overdue + due.DueToday + due.DueInNext7Days + due.DueLater + due.NoDueDate

	if byStatus != 210 || byAssignee != 210 || byDue != 210 {
		t.Errorf("want 210 tasks in every list, got %d by status, %d by assignee, %d by due date", byStatus, byAssignee, byDue)
	}

	if summary.TaskCount != 210 || summary.TopLevelTasks != 210 || summary.Subtasks != 0 {
		t.Errorf("want 210 top-level tasks, got %+v", summary)
	}
}

func TestOverdueMeansDueBeforeTodayAndNotFinished(t *testing.T) {
	tasks := []map[string]any{
		{"id": "1", "status": "s-todo", "due_date": dueOn("2026-03-09")},
		{"id": "2", "status": "s-done", "due_date": dueOn("2026-03-01")},
		{"id": "3", "status": "s-closed", "due_date": "2026-01-01"},
		{"id": "4", "status": "s-doing", "due_date": "2026-02-28"},
		{"id": "5", "status": "s-todo", "due_date": "2026-03-10"},
		{"id": "6", "status": "s-todo", "due_date": "2026-03-17T00:00:00Z"},
		{"id": "7", "status": "s-todo", "due_date": "2026-03-18"},
		{"id": "8", "status": "", "due_date": nil},
	}

	due := summarizeTasks(tasks, summaryTaskNames(), summaryToday, false).Due

	want := agentTaskDueCounts{
		Today:           "2026-03-10",
		Finished:        2,
		Overdue:         2,
		DueToday:        1,
		DueInNext7Days:  1,
		DueLater:        1,
		NoDueDate:       1,
		EarliestOverdue: "2026-02-28",
	}

	if due != want {
		t.Errorf("want %+v, got %+v", want, due)
	}
}

func TestTodayIsTheUsersOwnDay(t *testing.T) {
	riga, _ := time.LoadLocation("Europe/Riga")

	// 23:30 in UTC on 9 March is already 10 March in Riga.
	lateEvening := time.Date(2026, 3, 9, 23, 30, 0, 0, time.UTC).In(riga)

	tasks := []map[string]any{{"id": "1", "status": "s-todo", "due_date": "2026-03-09"}}

	due := summarizeTasks(tasks, summaryTaskNames(), lateEvening, false).Due

	if due.Today != "2026-03-10" || due.Overdue != 1 {
		t.Errorf("want 9 March overdue on the user's 10 March, got %+v", due)
	}
}

func TestStatusesAndPeopleAreNamedAndNothingIsDropped(t *testing.T) {
	tasks := []map[string]any{
		{"id": "1", "status": "s-todo", "assignee": "user-a"},
		{"id": "2", "status": "s-todo", "assignee": "user-a"},
		{"id": "3", "status": "s-deleted", "assignee": "user-gone"},
		{"id": "4", "status": "", "assignee": ""},
		{"id": "5", "status": nil, "assignee": nil},
	}

	summary := summarizeTasks(tasks, summaryTaskNames(), summaryToday, false)

	wantStatuses := []agentTaskCount{
		{Name: agentNoStatus, ID: "", Tasks: 2},
		{Name: "To do", ID: "s-todo", Tasks: 2},
		{Name: "s-deleted", Tasks: 1},
	}

	if fmt.Sprint(summary.ByStatus) != fmt.Sprint(wantStatuses) {
		t.Errorf("want %v, got %v", wantStatuses, summary.ByStatus)
	}

	wantPeople := []agentTaskCount{
		{Name: agentNoAssignee, ID: "", Tasks: 2},
		{Name: "Anna Kalnina", ID: "user-a", Tasks: 2},
		{Name: "user-gone", Tasks: 1},
	}

	if fmt.Sprint(summary.ByAssignee) != fmt.Sprint(wantPeople) {
		t.Errorf("want %v, got %v", wantPeople, summary.ByAssignee)
	}
}

func TestSubtasksAreCountedApart(t *testing.T) {
	tasks := []map[string]any{
		{"id": "parent", "parent_task_id": nil},
		{"id": "child", "parent_task_id": "parent"},
		{"id": "grandchild", "parent_task_id": "child"},
		{"id": "self", "parent_task_id": "self"},
		{"id": "empty", "parent_task_id": ""},
	}

	summary := summarizeTasks(tasks, summaryTaskNames(), summaryToday, false)

	if summary.TopLevelTasks != 3 || summary.Subtasks != 2 {
		t.Errorf("want 3 top-level tasks and 2 subtasks, got %d and %d", summary.TopLevelTasks, summary.Subtasks)
	}

	if summary.FirstTasks[1]["parent_task_id"] != "parent" {
		t.Errorf("want a subtask to name its parent, got %v", summary.FirstTasks[1])
	}

	_, selfHasParent := summary.FirstTasks[3]["parent_task_id"]
	if selfHasParent {
		t.Errorf("want a task that names itself as parent shown as top-level, got %v", summary.FirstTasks[3])
	}
}

func TestTheFirstTasksAreShortAndNamed(t *testing.T) {
	tasks := []map[string]any{}

	for index := range 15 {
		tasks = append(tasks, map[string]any{
			"id":          fmt.Sprintf("t%d", index),
			"name":        fmt.Sprintf("Task %d ", index) + strings.Repeat("ā", 200),
			"description": strings.Repeat("long ", 400),
			"status":      "s-doing",
			"assignee":    "user-b",
			"due_date":    dueOn("2026-04-01"),
		})
	}

	summary := summarizeTasks(tasks, summaryTaskNames(), summaryToday, false)

	if len(summary.FirstTasks) != 10 {
		t.Fatalf("want 10 tasks shown, got %d", len(summary.FirstTasks))
	}

	first := summary.FirstTasks[0]
	name := first["name"].(string)

	if len([]rune(name)) != agentSummaryTextMaxLength+1 || !strings.HasPrefix(name, "Task 0 āāā") || !strings.HasSuffix(name, "…") {
		t.Errorf("want the name cut to 100 characters, got %q", name)
	}

	if first["status"] != "Doing" || first["assignee"] != "Janis Ozols" || first["due_date"] != "2026-04-01" {
		t.Errorf("want names and the due day, got %v", first)
	}

	_, hasDescription := first["description"]
	if hasDescription {
		t.Error("want only the fields that tell tasks apart")
	}
}

// taskListStore answers list_tasks with the given rows and statuses.
type taskListStore struct {
	*fakeAssignedOnlyStore

	topLevelTotal int
}

func (s taskListStore) GetRootTasksPagedWithSubtasks(ctx context.Context, tableName string, access, filter model.SQLFilter, sortSQL string, limit, offset int, withCount bool) ([]map[string]interface{}, int, int, error) {
	rows, total, topLevelTotal, err := s.fakeAssignedOnlyStore.GetRootTasksPagedWithSubtasks(ctx, tableName, access, filter, sortSQL, limit, offset, withCount)

	if s.topLevelTotal > 0 {
		topLevelTotal = s.topLevelTotal
	}

	return rows, total, topLevelTotal, err
}

func (taskListStore) GetStatusTypeMap(string) (map[string]string, error) {
	return map[string]string{"s-todo": "Todo", "s-done": "Done"}, nil
}

func (taskListStore) GetStatusOptions(context.Context, string) ([]map[string]string, error) {
	return []map[string]string{{"id": "s-todo", "name": "To do"}, {"id": "s-done", "name": "Done"}}, nil
}

func (taskListStore) GetUserTimezone(string) (*model.UserTimezone, error) {
	return &model.UserTimezone{}, nil
}

func taskListApp(rows []map[string]any) *App {
	return taskListAppWithTotal(rows, 0)
}

// taskListAppWithTotal answers as if the table had topLevelTotal top-level
// tasks, of which rows are the first page.
func taskListAppWithTotal(rows []map[string]any, topLevelTotal int) *App {
	a, workspaceStore := assignedOnlyApp(map[string]bool{})
	workspaceStore.gridRows = rows

	a.Store.Workspace = taskListStore{fakeAssignedOnlyStore: workspaceStore, topLevelTotal: topLevelTotal}
	a.Store.User = fakeToolUserStore{}

	return a
}

func taskRows(count int, nameLength int) []map[string]any {
	rows := []map[string]any{}

	for index := range count {
		rows = append(rows, map[string]any{
			"id":          fmt.Sprintf("task-%d", index),
			"name":        fmt.Sprintf("Task %d %s", index, strings.Repeat("x", nameLength)),
			"description": strings.Repeat("Details. ", nameLength/4),
			"status":      []string{"s-todo", "s-done"}[index%2],
			"assignee":    []string{"user-a", "user-b"}[index%2],
			"due_date":    dueOn("2026-01-15"),
		})
	}

	return rows
}

func runListTasks(t *testing.T, a *App, input string) string {
	t.Helper()

	admin := model.User{ID: "user-a", Role: model.SystemAdminRoleId}

	output, err := a.listTasksTool().Run(context.Background(), admin, input)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	return output
}

func TestAShortTaskListComesBackWhole(t *testing.T) {
	a := taskListApp(taskRows(8, 10))

	output := runListTasks(t, a, `{"project_id":"ws-a","table_id":"t-open"}`)

	tasks := []map[string]any{}

	err := json.Unmarshal([]byte(output), &tasks)
	if err != nil || len(tasks) != 8 {
		t.Errorf("want the 8 tasks listed, got %s", output)
	}
}

func TestALongTaskListIsSummarized(t *testing.T) {
	a := taskListAppWithTotal(taskRows(50, 300), 80)

	output := runListTasks(t, a, `{"project_id":"ws-a","table_id":"t-open"}`)

	summary := agentTaskSummary{}

	err := json.Unmarshal([]byte(output), &summary)
	if err != nil || !summary.Summarized {
		t.Fatalf("want a summary, got %.300s", output)
	}

	wantStatuses := []agentTaskCount{{Name: "Done", ID: "s-done", Tasks: 25}, {Name: "To do", ID: "s-todo", Tasks: 25}}
	if fmt.Sprint(summary.ByStatus) != fmt.Sprint(wantStatuses) {
		t.Errorf("want statuses by name, got %v", summary.ByStatus)
	}

	if summary.ByAssignee[0].Name != "Anna Kalnina" && summary.ByAssignee[0].Name != "Janis Ozols" {
		t.Errorf("want people by name, got %v", summary.ByAssignee)
	}

	if summary.Due.Finished != 25 || summary.Due.Overdue+summary.Due.DueInNext7Days+summary.Due.DueLater+summary.Due.DueToday != 25 {
		t.Errorf("want 25 done and 25 others counted by due date, got %+v", summary.Due)
	}

	if !summary.MaybeMore || !strings.Contains(summary.About, "every count is of these tasks") {
		t.Errorf("want maybe_more and what the counts cover when the page is full, got %v: %q", summary.MaybeMore, summary.About)
	}
}

func TestATableOfExactlyAPageOfTasksHasNoMore(t *testing.T) {
	a := taskListApp(taskRows(50, 300))

	output := runListTasks(t, a, `{"project_id":"ws-a","table_id":"t-open"}`)

	summary := agentTaskSummary{}

	err := json.Unmarshal([]byte(output), &summary)
	if err != nil || !summary.Summarized {
		t.Fatalf("want a summary, got %.300s", output)
	}

	if summary.MaybeMore {
		t.Error("want no maybe_more when the table has only these 50 tasks")
	}
}

func TestTasksOnlyListsEveryTask(t *testing.T) {
	a := taskListApp(taskRows(50, 300))

	output := runListTasks(t, a, `{"project_id":"ws-a","table_id":"t-open","tasks_only":true}`)

	tasks := []map[string]any{}

	err := json.Unmarshal([]byte(output), &tasks)
	if err != nil || len(tasks) != 50 {
		t.Errorf("want all 50 tasks, got %.300s", output)
	}
}

func TestStatusesReadFromTheTableAsOptionsAreCounted(t *testing.T) {
	done := &model.TaskOrderField{ID: "s-done", Name: "Done"}
	doing := &model.TaskOrderField{ID: "s-doing", Name: "Doing"}
	var deleted *model.TaskOrderField

	tasks := []map[string]any{
		{"id": "1", "status": done, "due_date": "2026-01-01"},
		{"id": "2", "status": doing, "due_date": "2026-01-01"},
		{"id": "3", "status": doing, "due_date": nil},
		{"id": "4", "status": deleted, "due_date": "2026-01-01"},
	}

	summary := summarizeTasks(tasks, summaryTaskNames(), summaryToday, false)

	wantStatuses := map[string]int{"Done": 1, "Doing": 2, agentUnknownStatus: 1}
	if fmt.Sprint(countsByName(summary.ByStatus)) != fmt.Sprint(wantStatuses) {
		t.Errorf("want %v, got %v", wantStatuses, countsByName(summary.ByStatus))
	}

	if summary.Due.Finished != 1 || summary.Due.Overdue != 2 || summary.Due.NoDueDate != 1 {
		t.Errorf("want the done task left out of overdue, got %+v", summary.Due)
	}

	if summary.FirstTasks[1]["status"] != "Doing" || summary.FirstTasks[3]["status"] != agentUnknownStatus {
		t.Errorf("want status names, got %v and %v", summary.FirstTasks[1]["status"], summary.FirstTasks[3]["status"])
	}
}

func TestTaskFieldsReadAsNamesAndDates(t *testing.T) {
	var deleted *model.TaskOrderField

	row := map[string]any{
		"id":         "t1",
		"name":       strings.Repeat("ā", 2100),
		"status":     &model.TaskOrderField{ID: "s-doing", Name: "Doing", Color: "#fff", Width: "120"},
		"priority":   deleted,
		"assignee":   "user-a",
		"created_by": "user-gone",
		"due_date":   time.Date(2026, 3, 9, 0, 0, 0, 0, time.UTC),
		"reminder":   time.Date(2026, 3, 9, 14, 30, 0, 0, time.UTC),
		"created_at": "1767225600",
		"updated_at": int64(1767225600000),
		"subtasks":   []model.LinkedItem(nil),
		"tags":       []string{},
		"estimate":   float64(3.5),
	}

	fields := agentTaskFields(row, map[string]string{"user-a": "Anna Kalnina"})

	want := map[string]any{
		"id":            "t1",
		"status":        "Doing",
		"priority":      "(unknown)",
		"assignee":      "Anna Kalnina",
		"assignee_id":   "user-a",
		"created_by":    "user-gone",
		"created_by_id": "user-gone",
		"due_date":      "2026-03-09",
		"reminder":      "2026-03-09T14:30:00Z",
		"created_at":    "2026-01-01T00:00:00Z",
		"updated_at":    "2026-01-01T00:00:00Z",
		"estimate":      3.5,
	}

	for field, value := range want {
		if fmt.Sprint(fields[field]) != fmt.Sprint(value) {
			t.Errorf("%s: want %v, got %v", field, value, fields[field])
		}
	}

	name := fields["name"].(string)
	if len([]rune(name)) != agentToolTextMaxLength+1 {
		t.Errorf("want a long name cut to %d characters, got %d", agentToolTextMaxLength, len([]rune(name)))
	}

	for _, empty := range []string{"subtasks", "tags"} {
		_, kept := fields[empty]
		if kept {
			t.Errorf("want the empty %s left out, got %v", empty, fields[empty])
		}
	}
}

func TestTheSummaryNamesTheStatusesThatCountAsFinished(t *testing.T) {
	summary := summarizeTasks([]map[string]any{{"id": "1"}}, summaryTaskNames(), summaryToday, false)

	if fmt.Sprint(summary.FinishedStatuses) != "[Done Won't do]" {
		t.Errorf("want the finished statuses by name, got %v", summary.FinishedStatuses)
	}

	encoded, _ := json.Marshal(summary)
	if !strings.Contains(string(encoded), `"first_tasks_in_table_order"`) || !strings.Contains(string(encoded), `"finished":`) {
		t.Errorf("want the plainer names, got %s", encoded)
	}
}
