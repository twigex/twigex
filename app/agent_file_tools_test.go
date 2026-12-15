// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/twigex/twigex/config"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/store"
)

type fakeToolFileStore struct {
	store.FileStore
	files  map[string]model.File
	shared []model.File
}

func (f *fakeToolFileStore) GetShared(userID string) ([]model.File, error) {
	return f.shared, nil
}

func (f *fakeToolFileStore) Get(id string) (*model.File, error) {
	file, found := f.files[id]
	if !found {
		return nil, nil
	}

	return &file, nil
}

func (f *fakeToolFileStore) ResolveEffectiveShare(ctx context.Context, userID string, fileID string) ([]model.File, error) {
	return nil, nil
}

func newFileToolTestApp() *App {
	files := &fakeToolFileStore{
		files: map[string]model.File{
			"drive-a": {ID: "drive-a", Owner: "user-a", Type: agentDriveFileType},
			"drive-b": {ID: "drive-b", Owner: "user-b", Type: agentDriveFileType},
		},
	}

	return &App{
		Store: store.Store{File: files},
		ConfigStore: config.ConfigStore{
			Config: &model.ServerConfig{
				SqlSettings: model.SqlSettings{QueryTimeout: model.NewInt(25)},
			},
		},
	}
}

func TestAgentCannotOpenSomeoneElsesDrive(t *testing.T) {
	a := newFileToolTestApp()

	_, err := a.openFileForAgent(chatReader(), "drive-b")
	if !errors.Is(err, errAgentToolNotFound) {
		t.Fatalf("want not found for another user's drive, got %v", err)
	}
}

func TestAgentCanEditInOwnDrive(t *testing.T) {
	a := newFileToolTestApp()

	drive, err := a.openFileForAgent(chatReader(), "drive-a")
	if err != nil {
		t.Fatalf("openFileForAgent: %v", err)
	}

	if !drive.AccessLevel.CanEdit() {
		t.Errorf("want the user able to create folders in their own drive")
	}
}

func TestAgentMissingFileIsNotFound(t *testing.T) {
	a := newFileToolTestApp()

	_, err := a.openFileForAgent(chatReader(), "missing")
	if !errors.Is(err, errAgentToolNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}

func sharedFilesTestApp(permissions ...string) *App {
	a := newFileToolTestApp()

	a.Store.File.(*fakeToolFileStore).shared = []model.File{
		{ID: "report", Owner: "user-b", DisplayName: "Report.txt", Modified: 1000, AccessLevel: model.AccessViewer},
		{ID: "plans", Owner: "user-b", DisplayName: "Plans", IsFolder: true, Modified: 2000, AccessLevel: model.AccessEditor},
	}
	a.Store.User = fakeToolUserStore{}
	a.Store.Roles = fakeArchiveRoleStore{permissions: permissions}

	return a
}

func TestAgentListsFilesSharedWithTheUser(t *testing.T) {
	a := sharedFilesTestApp(model.FilePermissions.PermissionViewFiles.Id)

	output, err := a.listSharedWithMeTool().Run(context.Background(), chatReader(), "{}")
	if err != nil {
		t.Fatalf("list_shared_with_me: %v", err)
	}

	files := []agentSharedFile{}

	err = json.Unmarshal([]byte(output), &files)
	if err != nil {
		t.Fatalf("decode %q: %v", output, err)
	}

	if len(files) != 2 {
		t.Fatalf("want both shared items, got %+v", files)
	}

	newest := files[0]
	if newest.ID != "plans" || !newest.IsFolder || newest.Owner != "Janis Ozols" || newest.Access != "editor" {
		t.Errorf("want the folder first, owned by Janis, open for editing, got %+v", newest)
	}

	if files[1].Access != "viewer" {
		t.Errorf("want the report view only, got %+v", files[1])
	}
}

func TestAgentSharedFilesNeedFileAccess(t *testing.T) {
	a := sharedFilesTestApp()

	_, err := a.listSharedWithMeTool().Run(context.Background(), chatReader(), "{}")
	if !errors.Is(err, errAgentToolNoPermission) {
		t.Fatalf("want no permission, got %v", err)
	}
}

func TestAgentFileTimesAreReadAsSeconds(t *testing.T) {
	file := model.File{ID: "report", Modified: 1796731424}

	got := agentFileFrom(file, time.UTC).Modified
	if got != "2026-12-08 12:03" {
		t.Errorf("want the stored seconds as a 2026 date, got %q", got)
	}
}
