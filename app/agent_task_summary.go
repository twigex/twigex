// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/twigex/twigex/model"
)

const agentTaskSummaryFirstTasks = 10

const agentTaskSummaryAbout = "%d tasks, described instead of listed; every count comes from all of them. " +
	"Finished means a status the table marks as done or closed, listed in finished_statuses; cancelled tasks are finished too. " +
	"The due counts are of tasks that are not finished; overdue means due before today. " +
	"For every task with all its fields, call again with tasks_only true; for one task, use get_task."

const agentTaskSummaryMaybeMore = "The table may have more tasks than these, which hit the limit; every count is of these tasks."

// agentTaskSummary describes a long task list the way a person would skim a
// board: how many tasks are in each status, who has them, what is overdue,
// and the first few tasks.
type agentTaskSummary struct {
	TaskCount        int                `json:"task_count"`
	TopLevelTasks    int                `json:"top_level_tasks"`
	Subtasks         int                `json:"subtasks"`
	MaybeMore        bool               `json:"maybe_more"`
	Summarized       bool               `json:"summarized"`
	About            string             `json:"about"`
	ByStatus         []agentTaskCount   `json:"by_status"`
	FinishedStatuses []string           `json:"finished_statuses"`
	ByAssignee       []agentTaskCount   `json:"by_assignee"`
	Due              agentTaskDueCounts `json:"due"`
	FirstTasks       []map[string]any   `json:"first_tasks_in_table_order"`
}

type agentTaskCount struct {
	Name  string `json:"name"`
	ID    string `json:"id,omitempty"`
	Tasks int    `json:"tasks"`
}

type agentTaskDueCounts struct {
	Today           string `json:"today"`
	Finished        int    `json:"finished"`
	Overdue         int    `json:"overdue"`
	DueToday        int    `json:"due_today"`
	DueInNext7Days  int    `json:"due_in_next_7_days"`
	DueLater        int    `json:"due_later"`
	NoDueDate       int    `json:"no_due_date"`
	EarliestOverdue string `json:"earliest_overdue,omitempty"`
}

// agentTaskNames turns the ids in a task row into names: its status and the
// person it is assigned to.
type agentTaskNames struct {
	statuses     map[string]string
	doneStatuses []string
	people       map[string]string
}

const (
	agentNoStatus      = "(no status)"
	agentUnknownStatus = "(unknown status)"
	agentNoAssignee    = "(nobody)"
)

func summarizeTasks(tasks []map[string]any, names agentTaskNames, today time.Time, maybeMore bool) agentTaskSummary {
	about := fmt.Sprintf(agentTaskSummaryAbout, len(tasks))
	if maybeMore {
		about += " " + agentTaskSummaryMaybeMore
	}

	summary := agentTaskSummary{
		TaskCount:  len(tasks),
		MaybeMore:  maybeMore,
		Summarized: true,
		About:      about,
		FirstTasks: []map[string]any{},
	}

	todayText := today.Format(time.DateOnly)
	weekLater := today.AddDate(0, 0, 7).Format(time.DateOnly)
	summary.Due.Today = todayText

	statusCounts := map[string]int{}
	assigneeCounts := map[string]int{}
	statusNames := maps.Clone(names.statuses)

	for _, task := range tasks {
		if isSubtask(task) {
			summary.Subtasks++
		} else {
			summary.TopLevelTasks++
		}

		statusID, statusName := taskStatus(task)
		statusCounts[statusID]++

		if statusName != "" && statusNames[statusID] == "" {
			statusNames[statusID] = statusName
		}

		assigneeID := taskText(task, "assignee")
		assigneeCounts[assigneeID]++

		if slices.Contains(names.doneStatuses, statusID) {
			summary.Due.Finished++
			continue
		}

		dueDay, _ := taskDay(taskText(task, "due_date"))

		switch {
		case dueDay == "":
			summary.Due.NoDueDate++
		case dueDay < todayText:
			summary.Due.Overdue++

			if summary.Due.EarliestOverdue == "" || dueDay < summary.Due.EarliestOverdue {
				summary.Due.EarliestOverdue = dueDay
			}
		case dueDay == todayText:
			summary.Due.DueToday++
		case dueDay <= weekLater:
			summary.Due.DueInNext7Days++
		default:
			summary.Due.DueLater++
		}
	}

	summary.ByStatus = taskCounts(statusCounts, statusNames, agentNoStatus)
	summary.FinishedStatuses = finishedStatusNames(names)
	summary.ByAssignee = taskCounts(assigneeCounts, names.people, agentNoAssignee)

	for _, task := range tasks {
		if len(summary.FirstTasks) == agentTaskSummaryFirstTasks {
			break
		}

		summary.FirstTasks = append(summary.FirstTasks, shortTask(task, names))
	}

	return summary
}

func finishedStatusNames(names agentTaskNames) []string {
	finished := []string{}

	for _, statusID := range names.doneStatuses {
		finished = append(finished, nameOrID(names.statuses, statusID))
	}

	slices.Sort(finished)

	return finished
}

// taskCounts lists each status or person once with their number of tasks,
// the most first. An id without a name, such as a deleted status, is shown
// by its id, so no task goes uncounted.
func taskCounts(counts map[string]int, names map[string]string, noneName string) []agentTaskCount {
	result := []agentTaskCount{}

	for id, tasks := range counts {
		count := agentTaskCount{ID: id, Tasks: tasks}

		switch {
		case id == "":
			count.Name = noneName
		case names[id] != "":
			count.Name = names[id]
		default:
			count.Name = id
		}

		// An id shown as the name already says all there is.
		if count.ID == count.Name {
			count.ID = ""
		}

		result = append(result, count)
	}

	slices.SortFunc(result, func(first agentTaskCount, second agentTaskCount) int {
		if first.Tasks != second.Tasks {
			return cmp.Compare(second.Tasks, first.Tasks)
		}

		return cmp.Compare(first.Name, second.Name)
	})

	return result
}

// shortTask is a task with only the fields that tell it apart, and names in
// place of ids.
func shortTask(task map[string]any, names agentTaskNames) map[string]any {
	short := map[string]any{
		"id":   taskText(task, "id"),
		"name": shortenSummaryText(taskText(task, "name")),
	}

	statusID, statusName := taskStatus(task)

	switch {
	case names.statuses[statusID] != "":
		short["status"] = names.statuses[statusID]
	case statusName != "":
		short["status"] = statusName
	case statusID != "":
		short["status"] = statusID
	}

	assigneeID := taskText(task, "assignee")
	if assigneeID != "" {
		short["assignee"] = nameOrID(names.people, assigneeID)
	}

	dueDay, _ := taskDay(taskText(task, "due_date"))
	if dueDay != "" {
		short["due_date"] = dueDay
	}

	if isSubtask(task) {
		short["parent_task_id"] = taskText(task, "parent_task_id")
	}

	return short
}

// isSubtask matches the store's own test for a subtask, which also refuses a
// task that names itself as its parent.
func isSubtask(task map[string]any) bool {
	parentID := taskText(task, "parent_task_id")

	return parentID != "" && parentID != taskText(task, "id")
}

func nameOrID(names map[string]string, id string) string {
	if names[id] != "" {
		return names[id]
	}

	return id
}

// taskStatus reads a task's status. The table code puts the status option
// itself in its place, or an empty one when the status was deleted; a row
// read straight from the database has the status id.
func taskStatus(task map[string]any) (string, string) {
	switch status := task["status"].(type) {
	case *model.TaskOrderField:
		if status == nil {
			return agentUnknownStatus, agentUnknownStatus
		}

		return status.ID, status.Name

	case nil:
		return "", ""

	default:
		return fmt.Sprint(status), ""
	}
}

// taskText reads a field as text. The database driver reads dates as times,
// which are written the way the API sends them, so taskDay can read them.
func taskText(task map[string]any, field string) string {
	switch value := task[field].(type) {
	case nil:
		return ""
	case time.Time:
		return value.UTC().Format(time.RFC3339)
	default:
		return fmt.Sprint(value)
	}
}

// shortenSummaryText cuts text the way query summaries do.
func shortenSummaryText(text string) string {
	runes := []rune(text)
	if len(runes) <= agentSummaryTextMaxLength {
		return text
	}

	return string(runes[:agentSummaryTextMaxLength]) + "…"
}
