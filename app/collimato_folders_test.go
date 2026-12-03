// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/twigex/twigex/model"
)

func (f *fakeDataModelFiles) GetFolders(_ context.Context, workspaceID string) ([]model.CollimatoFolder, error) {
	var folders []model.CollimatoFolder

	for _, folder := range f.folders {
		if folder.WorkspaceID == workspaceID {
			folders = append(folders, folder)
		}
	}

	return folders, nil
}

func (f *fakeDataModelFiles) CreateFolder(_ context.Context, folder model.CollimatoFolder) (*model.CollimatoFolder, error) {
	if folder.ParentID != "" && !hasFolder(f.folders, folder.ParentID) {
		return nil, sql.ErrNoRows
	}

	folder.ID = "folder-" + folder.Name
	f.folders = append(f.folders, folder)

	return &folder, nil
}

func (f *fakeDataModelFiles) UpdateFolder(_ context.Context, changed model.CollimatoFolder) error {
	for position, folder := range f.folders {
		if folder.ID == changed.ID {
			f.folders[position] = changed
		}
	}

	return nil
}

func (f *fakeDataModelFiles) DeleteFolder(_ context.Context, _, folderID string) error {
	for _, folder := range f.folders {
		if folder.ParentID == folderID {
			return model.ErrCollimatoFolderNotEmpty
		}
	}

	for _, file := range f.files {
		if savedFolderID(file) == folderID {
			return model.ErrCollimatoFolderNotEmpty
		}
	}

	var kept []model.CollimatoFolder

	for _, folder := range f.folders {
		if folder.ID != folderID {
			kept = append(kept, folder)
		}
	}

	f.folders = kept

	return nil
}

// ChangeBuilderModels saves only models still as they were read, as the
// database does; changedUnderneath plays someone saving first that many times.
func (f *fakeDataModelFiles) ChangeBuilderModels(_ context.Context, _ string, changes []model.BuilderModelChange) error {
	if f.changedUnderneath > 0 {
		f.changedUnderneath--

		return model.ErrDataModelChanged
	}

	for _, change := range changes {
		for key, file := range f.files {
			if file.ID != change.FileID {
				continue
			}

			if file.BuilderModel == nil || *file.BuilderModel != change.Old {
				return model.ErrDataModelChanged
			}

			changed := change.New
			file.BuilderModel = &changed
			f.files[key] = file
		}
	}

	return nil
}

func savedFolderID(file model.CollimatoWorkspaceFile) string {
	if file.BuilderModel == nil {
		return ""
	}

	var saved struct {
		FolderID string `json:"folder_id"`
	}

	if err := json.Unmarshal([]byte(*file.BuilderModel), &saved); err != nil {
		return ""
	}

	return saved.FolderID
}

func appErrorID(appErr *model.AppError) string {
	if appErr == nil {
		return ""
	}

	return appErr.ID
}

func TestCreatingNestedFolders(t *testing.T) {
	files := newFakeDataModelFiles()
	a := dataModelApp(files)

	marketing, appErr := a.CreateCollimatoFolder(context.Background(), admin(), "ws1", "  Marketing ", "")
	if appErr != nil {
		t.Fatalf("CreateCollimatoFolder: %v", appErr)
	}

	if marketing.Name != "Marketing" || marketing.CreatedBy != "admin" {
		t.Errorf("want Marketing created by admin, got %+v", marketing)
	}

	campaigns, appErr := a.CreateCollimatoFolder(context.Background(), admin(), "ws1", "Campaigns", marketing.ID)
	if appErr != nil {
		t.Fatalf("CreateCollimatoFolder in a folder: %v", appErr)
	}

	if campaigns.ParentID != marketing.ID {
		t.Errorf("want Campaigns inside Marketing, got parent %q", campaigns.ParentID)
	}

	_, appErr = a.CreateCollimatoFolder(context.Background(), admin(), "ws1", "marketing", "")
	if appErrorID(appErr) != "collimato.folder.name_taken" {
		t.Errorf("want a second Marketing at the top refused, got %v", appErr)
	}

	if _, appErr := a.CreateCollimatoFolder(context.Background(), admin(), "ws1", "Marketing", campaigns.ID); appErr != nil {
		t.Errorf("want the same name allowed in another folder, got %v", appErr)
	}

	_, appErr = a.CreateCollimatoFolder(context.Background(), admin(), "ws1", "   ", "")
	if appErrorID(appErr) != "collimato.folder.invalid_name" {
		t.Errorf("want an empty name refused, got %v", appErr)
	}

	_, appErr = a.CreateCollimatoFolder(context.Background(), admin(), "ws1", "Lost", "folder-gone")
	if appErrorID(appErr) != "collimato.folder.not_found" {
		t.Errorf("want a folder in a missing folder refused, got %v", appErr)
	}

	_, appErr = a.CreateCollimatoFolder(context.Background(), admin(), "ws2", "Other", marketing.ID)
	if appErrorID(appErr) != "collimato.folder.not_found" {
		t.Errorf("want a folder in another workspace's folder refused, got %v", appErr)
	}
}

func TestMovingAFolderIntoItselfIsRefused(t *testing.T) {
	files := newFakeDataModelFiles()
	files.folders = []model.CollimatoFolder{
		{ID: "a", WorkspaceID: "ws1", Name: "A"},
		{ID: "b", WorkspaceID: "ws1", ParentID: "a", Name: "B"},
		{ID: "c", WorkspaceID: "ws1", ParentID: "b", Name: "C"},
	}
	a := dataModelApp(files)

	for _, target := range []string{"a", "b", "c"} {
		_, appErr := a.UpdateCollimatoFolder(context.Background(), admin(), "ws1", "a", model.CollimatoFolderPatch{ParentID: &target})
		if appErrorID(appErr) != "collimato.folder.invalid_parent" {
			t.Errorf("want A moved into %s refused, got %v", target, appErr)
		}
	}

	top := ""
	newName := "C at the top"

	moved, appErr := a.UpdateCollimatoFolder(context.Background(), admin(), "ws1", "c", model.CollimatoFolderPatch{ParentID: &top, Name: &newName})
	if appErr != nil {
		t.Fatalf("UpdateCollimatoFolder: %v", appErr)
	}

	if moved.ParentID != "" || moved.Name != "C at the top" {
		t.Errorf("want C renamed and moved to the top, got %+v", moved)
	}

	clash := "a"
	_, appErr = a.UpdateCollimatoFolder(context.Background(), admin(), "ws1", "c", model.CollimatoFolderPatch{Name: &clash})
	if appErrorID(appErr) != "collimato.folder.name_taken" {
		t.Errorf("want a rename to a name taken at the top refused, got %v", appErr)
	}
}

func TestOnlyAnEmptyFolderIsDeleted(t *testing.T) {
	storesInFolder := storesDataset()
	storesInFolder.FolderID = "sales"

	files := newFakeDataModelFiles(model.CollimatoWorkspaceFile{
		Name:         "stores",
		FileType:     model.CollimatoFileTypeDataset,
		BuilderModel: builderModelText(t, storesInFolder),
	})
	files.folders = []model.CollimatoFolder{
		{ID: "shop", WorkspaceID: "ws1", Name: "Shop"},
		{ID: "sales", WorkspaceID: "ws1", ParentID: "shop", Name: "Sales"},
		{ID: "empty", WorkspaceID: "ws1", Name: "Empty"},
	}
	a := dataModelApp(files)

	if appErr := a.DeleteCollimatoFolder(context.Background(), admin(), "ws1", "shop"); appErrorID(appErr) != "collimato.folder.not_empty" {
		t.Errorf("want a folder with a folder in it kept, got %v", appErr)
	}

	if appErr := a.DeleteCollimatoFolder(context.Background(), admin(), "ws1", "sales"); appErrorID(appErr) != "collimato.folder.not_empty" {
		t.Errorf("want a folder with a dataset in it kept, got %v", appErr)
	}

	if appErr := a.DeleteCollimatoFolder(context.Background(), admin(), "ws1", "empty"); appErr != nil {
		t.Errorf("want an empty folder deleted, got %v", appErr)
	}

	if len(files.folders) != 2 {
		t.Errorf("want 2 folders left, got %+v", files.folders)
	}
}

func TestMovingDataModelsIntoAFolder(t *testing.T) {
	stores := storesDataset()
	stores.Title = "Stores"

	view := model.View{Name: "store_view", Parts: []model.ViewPart{{JoinPath: "stores", Includes: []string{"*"}}}}

	files := newFakeDataModelFiles(
		model.CollimatoWorkspaceFile{ID: "f1", Name: "stores", FileType: model.CollimatoFileTypeDataset, BuilderModel: builderModelText(t, stores)},
		model.CollimatoWorkspaceFile{ID: "f2", Name: "store_view", FileType: model.CollimatoFileTypeView, BuilderModel: builderModelText(t, view)},
		model.CollimatoWorkspaceFile{ID: "f3", Name: "legacy", FileType: model.CollimatoFileTypeDataset, Content: "cube(`legacy`, {})"},
	)
	files.folders = []model.CollimatoFolder{{ID: "shop", WorkspaceID: "ws1", Name: "Shop"}}
	a := dataModelApp(files)

	refs := []model.DataModelRef{
		{Name: "stores", FileType: model.CollimatoFileTypeDataset},
		{Name: "store_view", FileType: model.CollimatoFileTypeView},
	}

	if appErr := a.MoveDataModels(context.Background(), admin(), "ws1", refs, "shop"); appErr != nil {
		t.Fatalf("MoveDataModels: %v", appErr)
	}

	var movedStores model.Dataset
	if err := json.Unmarshal([]byte(*files.files[fileKey("stores", model.CollimatoFileTypeDataset)].BuilderModel), &movedStores); err != nil {
		t.Fatal(err)
	}

	if movedStores.FolderID != "shop" || movedStores.Title != "Stores" || len(movedStores.Dimensions) != 1 {
		t.Errorf("want only the folder changed, got %+v", movedStores)
	}

	if savedFolderID(files.files[fileKey("store_view", model.CollimatoFileTypeView)]) != "shop" {
		t.Error("the view was not moved")
	}

	if appErr := a.MoveDataModels(context.Background(), admin(), "ws1", refs[:1], ""); appErr != nil {
		t.Fatalf("MoveDataModels out: %v", appErr)
	}

	if savedFolderID(files.files[fileKey("stores", model.CollimatoFileTypeDataset)]) != "" {
		t.Error("the dataset was not taken out of its folder")
	}

	withLegacy := []model.DataModelRef{
		{Name: "stores", FileType: model.CollimatoFileTypeDataset},
		{Name: "legacy", FileType: model.CollimatoFileTypeDataset},
	}
	if appErr := a.MoveDataModels(context.Background(), admin(), "ws1", withLegacy, "shop"); appErr == nil || appErr.Status != http.StatusBadRequest {
		t.Errorf("want a model written by hand refused, got %v", appErr)
	}

	if savedFolderID(files.files[fileKey("stores", model.CollimatoFileTypeDataset)]) != "" {
		t.Error("a refused move still moved the other model")
	}

	if appErr := a.MoveDataModels(context.Background(), admin(), "ws1", refs, "gone"); appErrorID(appErr) != "collimato.folder.not_found" {
		t.Errorf("want a missing folder refused, got %v", appErr)
	}
}

func TestFoldersNeedDataModelPermissions(t *testing.T) {
	files := newFakeDataModelFiles()
	files.folders = []model.CollimatoFolder{{ID: "shop", WorkspaceID: "ws1", Name: "Shop"}}
	files.permissions = []string{model.CollimatoPermissions.PermissionViewDataModels.Id}
	a := dataModelApp(files)

	if folders, appErr := a.GetCollimatoFolders(context.Background(), regularUser(), "ws1"); appErr != nil || len(folders) != 1 {
		t.Errorf("want a reader of data models to see the folders, got %v %v", folders, appErr)
	}

	if _, appErr := a.CreateCollimatoFolder(context.Background(), regularUser(), "ws1", "New", ""); appErrorID(appErr) != "datamodel.forbidden" {
		t.Errorf("want creating refused without the create permission, got %v", appErr)
	}

	name := "Renamed"
	if _, appErr := a.UpdateCollimatoFolder(context.Background(), regularUser(), "ws1", "shop", model.CollimatoFolderPatch{Name: &name}); appErrorID(appErr) != "datamodel.forbidden" {
		t.Errorf("want renaming refused without the edit permission, got %v", appErr)
	}

	if appErr := a.DeleteCollimatoFolder(context.Background(), regularUser(), "ws1", "shop"); appErrorID(appErr) != "datamodel.forbidden" {
		t.Errorf("want deleting refused without the delete permission, got %v", appErr)
	}

	if appErr := a.MoveDataModels(context.Background(), regularUser(), "ws1", nil, "shop"); appErrorID(appErr) != "datamodel.forbidden" {
		t.Errorf("want moving refused without the edit permission, got %v", appErr)
	}

	files.permissions = []string{}

	if _, appErr := a.GetCollimatoFolders(context.Background(), regularUser(), "ws1"); appErrorID(appErr) != "collimato.forbidden" {
		t.Errorf("want the folders hidden from someone who can neither read models nor make charts, got %v", appErr)
	}
}

func TestFolderPathsNameEachFolderFromTheTop(t *testing.T) {
	folders := []model.CollimatoFolder{
		{ID: "a", Name: "Shop"},
		{ID: "b", ParentID: "a", Name: "Sales"},
		{ID: "c", ParentID: "b", Name: "2026"},
	}

	paths := folderPaths(folders)

	if paths["c"] != "Shop / Sales / 2026" || paths["a"] != "Shop" {
		t.Errorf("want paths from the top, got %v", paths)
	}
}

func TestAMoveKeepsAChangeSavedWhileItRan(t *testing.T) {
	stores := storesDataset()

	files := newFakeDataModelFiles(model.CollimatoWorkspaceFile{
		ID:           "f1",
		Name:         "stores",
		FileType:     model.CollimatoFileTypeDataset,
		BuilderModel: builderModelText(t, stores),
	})
	files.folders = []model.CollimatoFolder{{ID: "shop", WorkspaceID: "ws1", Name: "Shop"}}
	a := dataModelApp(files)

	refs := []model.DataModelRef{{Name: "stores", FileType: model.CollimatoFileTypeDataset}}

	files.changedUnderneath = 1

	if appErr := a.MoveDataModels(context.Background(), admin(), "ws1", refs, "shop"); appErr != nil {
		t.Fatalf("want the move to start again and succeed, got %v", appErr)
	}

	if savedFolderID(files.files[fileKey("stores", model.CollimatoFileTypeDataset)]) != "shop" {
		t.Error("the dataset was not moved")
	}

	files.changedUnderneath = maxMoveAttempts

	if appErr := a.MoveDataModels(context.Background(), admin(), "ws1", refs, ""); appErrorID(appErr) != "datamodel.changed" {
		t.Errorf("want a move that keeps meeting changes refused, got %v", appErr)
	}
}

func TestAFolderWhoseParentIsGoneCanStillBeRenamed(t *testing.T) {
	files := newFakeDataModelFiles()
	files.folders = []model.CollimatoFolder{{ID: "orphan", WorkspaceID: "ws1", ParentID: "deleted", Name: "Orphan"}}
	a := dataModelApp(files)

	name := "Found"

	renamed, appErr := a.UpdateCollimatoFolder(context.Background(), admin(), "ws1", "orphan", model.CollimatoFolderPatch{Name: &name})
	if appErr != nil {
		t.Fatalf("UpdateCollimatoFolder: %v", appErr)
	}

	if renamed.Name != "Found" || renamed.ParentID != "" {
		t.Errorf("want it renamed at the top, got %+v", renamed)
	}

	_, appErr = a.CreateCollimatoFolder(context.Background(), admin(), "ws1", "Inside", "deleted")
	if appErrorID(appErr) != "collimato.folder.not_found" {
		t.Errorf("want a folder inside a deleted folder refused, got %v", appErr)
	}
}
