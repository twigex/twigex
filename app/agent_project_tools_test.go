// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/store"
)

type fakeProjectTableStore struct {
	store.WorkspaceStore

	memberRoles map[string]string
	created     []string
}

func (f *fakeProjectTableStore) GetUserByUserID(userID string, _ string) (*model.WorkspaceMember, error) {
	role, isMember := f.memberRoles[userID]
	if !isMember {
		return nil, nil
	}

	return &model.WorkspaceMember{Role: role}, nil
}

func (f *fakeProjectTableStore) GetGroupRolesForUser(_ string, _ string) ([]string, error) {
	return nil, nil
}

func (f *fakeProjectTableStore) GetRolesByName(names []string, _ string) ([]model.ProjectWorkspaceRole, error) {
	roles := []model.ProjectWorkspaceRole{}

	for _, name := range names {
		if name == "editor" {
			roles = append(roles, model.ProjectWorkspaceRole{Name: name, Permissions: []string{model.PermissionCreateTable}})
		}

		if name == "member_manager" {
			roles = append(roles, model.ProjectWorkspaceRole{Name: name, Permissions: []string{model.PermissionAddMemberToWorkspace}})
		}
	}

	return roles, nil
}

func (f *fakeProjectTableStore) CreateTable(id string, workspaceID string, name string, _ string, _ bool, _ string, _ string, _ bool, _ bool, _ string, _ string, _ string, _ []model.KanbanStatusOption, _ string, _ string, _ string) (*model.WorkspaceTable, error) {
	f.created = append(f.created, name)

	table := model.WorkspaceTable{
		ID:          id,
		WorkspaceID: workspaceID,
		Name:        name,
		DisplayName: sql.NullString{String: name, Valid: true},
	}

	return &table, nil
}

func newProjectTableTestApp() (*App, *fakeProjectTableStore) {
	workspaces := &fakeProjectTableStore{
		memberRoles: map[string]string{
			"user-a": "editor",
			"user-c": "viewer",
			"user-m": "member_manager",
		},
	}

	viewProjects := model.ProjectSectionPermissions.PermissionViewProjects.Id

	a := &App{
		Store: store.Store{
			Workspace: workspaces,
			Roles:     fakeArchiveRoleStore{permissions: []string{viewProjects}},
		},
	}

	return a, workspaces
}

func TestCreateTableInAProject(t *testing.T) {
	a, workspaces := newProjectTableTestApp()
	user := model.User{ID: "user-a", Role: model.SystemUserRoleId}

	output, err := a.createTableTool().Run(context.Background(), user, `{"project_id":"sales","name":"Leads"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	created := map[string]any{}

	err = json.Unmarshal([]byte(output), &created)
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}

	if created["name"] != "Leads" || created["project_id"] != "sales" || created["table_id"] == "" {
		t.Errorf("want the new table described, got %s", output)
	}

	if len(workspaces.created) != 1 || workspaces.created[0] != "Leads" {
		t.Errorf("want one table created, got %v", workspaces.created)
	}
}

func TestCreateTableNeedsAccessToTheProject(t *testing.T) {
	a, workspaces := newProjectTableTestApp()

	users := map[string]model.User{
		"not a member":          {ID: "user-b", Role: model.SystemUserRoleId},
		"member without rights": {ID: "user-c", Role: model.SystemUserRoleId},
	}

	for name, user := range users {
		t.Run(name, func(t *testing.T) {
			_, err := a.createTableTool().Run(context.Background(), user, `{"project_id":"sales","name":"Leads"}`)
			if !errors.Is(err, errAgentToolNotFound) {
				t.Errorf("want not found, got %v", err)
			}
		})
	}

	if len(workspaces.created) != 0 {
		t.Errorf("want nothing created, got %v", workspaces.created)
	}
}

func TestCreateTableNeedsAName(t *testing.T) {
	a, workspaces := newProjectTableTestApp()
	user := model.User{ID: "user-a", Role: model.SystemUserRoleId}

	_, err := a.createTableTool().Run(context.Background(), user, `{"project_id":"sales","name":"  "}`)
	if err == nil {
		t.Fatalf("want an error for an empty name")
	}

	if len(workspaces.created) != 0 {
		t.Errorf("want nothing created, got %v", workspaces.created)
	}
}

func TestUpdateTaskNeedsSomethingToChange(t *testing.T) {
	a, _ := newToolTestApp(model.ProjectSectionPermissions.PermissionViewProjects.Id)

	_, err := a.updateTaskTool().Run(context.Background(), chatReader(), `{"project_id":"p1","table_id":"t1","task_id":"task-1"}`)
	if err == nil || err.Error() != "give at least one field to change" {
		t.Fatalf("want a request for a change, got %v", err)
	}
}

func TestUpdateTaskNeedsProjectAccess(t *testing.T) {
	a, _ := newToolTestApp()

	_, err := a.updateTaskTool().Run(context.Background(), chatReader(), `{"project_id":"p1","table_id":"t1","task_id":"task-1","name":"New"}`)
	if !errors.Is(err, errAgentToolNoPermission) {
		t.Fatalf("want no project access, got %v", err)
	}
}

func TestATaskUpdateThatStopsHalfwaySaysWhatChanged(t *testing.T) {
	appErr := model.NewAppError("request.invalid", 400)

	err := agentTaskUpdateError("due_date", []string{"name", "status"}, appErr)

	if !strings.Contains(err.Error(), "due_date was not changed") || !strings.Contains(err.Error(), "Already changed: name, status") {
		t.Errorf("want the failed and the changed fields, got %q", err)
	}
}

type fakeProjectMemberStore struct {
	store.WorkspaceStore

	memberIDs []string
}

func (f fakeProjectMemberStore) GetMemberUserIDs(_ context.Context, _ string, ids []string) ([]string, error) {
	members := []string{}

	for _, id := range ids {
		if slices.Contains(f.memberIDs, id) {
			members = append(members, id)
		}
	}

	return members, nil
}

func TestAssigningSomeoneOutsideTheProjectSaysWhy(t *testing.T) {
	a := &App{
		Store: store.Store{
			Workspace: fakeProjectMemberStore{memberIDs: []string{"user-a"}},
			User:      fakeToolUserStore{},
		},
	}

	invalid := model.NewAppError("request.invalid", 400)

	err := a.agentAssigneeError(context.Background(), "p1", "user-b", invalid)
	if err == nil || !strings.Contains(err.Error(), "Janis Ozols is not a member of this project") {
		t.Fatalf("want the person named as not a member, got %v", err)
	}

	err = a.agentAssigneeError(context.Background(), "p1", "user-a", invalid)
	if err == nil || strings.Contains(err.Error(), "not a member") {
		t.Fatalf("want a member's refusal left as it was, got %v", err)
	}
}

func TestNoAccessIsNotExplainedAsMembership(t *testing.T) {
	a := &App{
		Store: store.Store{
			Workspace: fakeProjectMemberStore{},
			User:      fakeToolUserStore{},
		},
	}

	forbidden := model.NewAppError("workspace.forbidden", 403)

	err := a.agentAssigneeError(context.Background(), "p1", "user-b", forbidden)
	if !errors.Is(err, errAgentToolNotFound) {
		t.Fatalf("want no access kept as not found, got %v", err)
	}
}

func TestTaskColumnsAreNamedByTitle(t *testing.T) {
	fields := map[string]any{"name": "Fix login", "c40dc": "High", "c7a1b": "Web"}
	titles := map[string]string{"c40dc": "Priority", "c7a1b": "name"}

	named := agentFieldsByTitle(fields, titles)

	if named["Priority"] != "High" {
		t.Errorf("want the column by its title, got %v", named)
	}

	if named["name"] != "Fix login" || named["c7a1b"] != "Web" {
		t.Errorf("want a title that is already a field name to keep its key, got %v", named)
	}
}

func TestTaskCommentsLeaveOutActivity(t *testing.T) {
	a := &App{Store: store.Store{User: fakeToolUserStore{}}}

	comments := []model.TaskComment{
		{UserID: "user-a", Content: "Fixed in 1.2", CreatedAt: 1700000000},
		{UserID: "user-a", Content: "Activity: task_created by Anna (App: projects)", CreatedAt: 1700000001, ActivityType: "task_created"},
	}

	result := a.agentTaskComments(comments, time.UTC)

	if len(result) != 1 || result[0].Text != "Fixed in 1.2" {
		t.Errorf("want only the written comment, got %v", result)
	}
}

func (f *fakeProjectTableStore) GetMemberUserIDs(_ context.Context, _ string, ids []string) ([]string, error) {
	members := []string{}

	for _, id := range ids {
		_, isMember := f.memberRoles[id]
		if isMember {
			members = append(members, id)
		}
	}

	return members, nil
}

func TestAddProjectMembersNeedsThePermissionToAddMembers(t *testing.T) {
	a, _ := newProjectTableTestApp()
	a.Store.User = fakeToolUserStore{}

	editor := model.User{ID: "user-a"}

	_, err := a.addProjectMembersTool().Run(context.Background(), editor, `{"project_id":"p1","person_ids":["user-b"]}`)
	if !errors.Is(err, errAgentToolNotFound) {
		t.Fatalf("want a refusal without the permission to add members, got %v", err)
	}
}

func TestAddProjectMembersNeedsAKnownPerson(t *testing.T) {
	a, _ := newProjectTableTestApp()
	a.Store.User = fakeToolUserStore{}

	manager := model.User{ID: "user-m"}

	_, err := a.addProjectMembersTool().Run(context.Background(), manager, `{"project_id":"p1","person_ids":["nobody"]}`)
	if err == nil || !strings.Contains(err.Error(), "there is no person with the id nobody") {
		t.Fatalf("want an unknown person refused, got %v", err)
	}
}

func TestAddProjectMembersSaysNothingAboutMembersWithoutThePermission(t *testing.T) {
	a, _ := newProjectTableTestApp()
	a.Store.User = fakeToolUserStore{}

	editor := model.User{ID: "user-a"}

	output, err := a.addProjectMembersTool().Run(context.Background(), editor, `{"project_id":"p1","person_ids":["user-c"]}`)
	if !errors.Is(err, errAgentToolNotFound) || strings.Contains(output, "already") {
		t.Fatalf("want a refusal that names no members, got %q, %v", output, err)
	}
}
