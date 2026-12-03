// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/tlog"
)

const maxFolderNameLength = 100

var errUnknownFileType = errors.New("not a dataset or view")

func (a *App) GetCollimatoFolders(ctx context.Context, user model.User, workspaceID string) ([]model.CollimatoFolder, *model.AppError) {
	canMakeCharts := a.canQueryWorkspaceData(user, workspaceID)
	canSeeModels := a.CollimatoWorkspaceHasPermission(user, workspaceID, model.CollimatoPermissions.PermissionViewDataModels)

	if !canMakeCharts && !canSeeModels {
		return nil, model.NewAppError("collimato.forbidden", http.StatusForbidden)
	}

	return a.workspaceFolders(ctx, workspaceID)
}

func (a *App) CreateCollimatoFolder(ctx context.Context, user model.User, workspaceID, name, parentID string) (*model.CollimatoFolder, *model.AppError) {
	if !a.CollimatoWorkspaceHasPermission(user, workspaceID, model.CollimatoPermissions.PermissionCreateDataModels) {
		return nil, model.NewAppError("datamodel.forbidden", http.StatusForbidden)
	}

	name = strings.TrimSpace(name)
	if !folderNameFits(name) {
		return nil, model.NewAppError("collimato.folder.invalid_name", http.StatusBadRequest)
	}

	folders, appErr := a.workspaceFolders(ctx, workspaceID)
	if appErr != nil {
		return nil, appErr
	}

	if parentID != "" && !hasFolder(folders, parentID) {
		return nil, model.NewAppError("collimato.folder.not_found", http.StatusNotFound)
	}

	if folderNameTaken(folders, parentID, name, "") {
		return nil, model.NewAppError("collimato.folder.name_taken", http.StatusConflict)
	}

	folder := model.CollimatoFolder{
		WorkspaceID: workspaceID,
		ParentID:    parentID,
		Name:        name,
		CreatedBy:   user.ID,
	}

	dbCtx, cancel := a.dbCtx(ctx)
	defer cancel()

	created, err := a.Store.Collimato.CreateFolder(dbCtx, folder)
	if errors.Is(err, model.ErrCollimatoFolderNameTaken) {
		return nil, model.NewAppError("collimato.folder.name_taken", http.StatusConflict)
	}

	// The parent was deleted since the folders were read above.
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.NewAppError("collimato.folder.not_found", http.StatusNotFound)
	}

	if err != nil {
		tlog.Errorw("Failed to create folder",
			"workspace_id", workspaceID,
			"error", err,
		)
		return nil, model.NewAppError("collimato.folder.failed", http.StatusInternalServerError)
	}

	return created, nil
}

func (a *App) UpdateCollimatoFolder(ctx context.Context, user model.User, workspaceID, folderID string, patch model.CollimatoFolderPatch) (*model.CollimatoFolder, *model.AppError) {
	if !a.CollimatoWorkspaceHasPermission(user, workspaceID, model.CollimatoPermissions.PermissionEditDataModels) {
		return nil, model.NewAppError("datamodel.forbidden", http.StatusForbidden)
	}

	folders, appErr := a.workspaceFolders(ctx, workspaceID)
	if appErr != nil {
		return nil, appErr
	}

	folder, found := folderByID(folders, folderID)
	if !found {
		return nil, model.NewAppError("collimato.folder.not_found", http.StatusNotFound)
	}

	if patch.Name != nil {
		folder.Name = strings.TrimSpace(*patch.Name)
	}

	if !folderNameFits(folder.Name) {
		return nil, model.NewAppError("collimato.folder.invalid_name", http.StatusBadRequest)
	}

	if patch.ParentID != nil {
		folder.ParentID = *patch.ParentID
	}

	// A folder whose parent was deleted while it was being made shows at
	// the top, and stays there when only its name changes.
	parentGone := folder.ParentID != "" && !hasFolder(folders, folder.ParentID)
	if patch.ParentID == nil && parentGone {
		folder.ParentID = ""
	}

	if folder.ParentID != "" && !hasFolder(folders, folder.ParentID) {
		return nil, model.NewAppError("collimato.folder.not_found", http.StatusNotFound)
	}

	if folderIsInside(folders, folder.ParentID, folderID) {
		return nil, model.NewAppError("collimato.folder.invalid_parent", http.StatusBadRequest)
	}

	if folderNameTaken(folders, folder.ParentID, folder.Name, folderID) {
		return nil, model.NewAppError("collimato.folder.name_taken", http.StatusConflict)
	}

	dbCtx, cancel := a.dbCtx(ctx)
	defer cancel()

	err := a.Store.Collimato.UpdateFolder(dbCtx, folder)
	if errors.Is(err, model.ErrCollimatoFolderNameTaken) {
		return nil, model.NewAppError("collimato.folder.name_taken", http.StatusConflict)
	}

	// Another change to the folders since they were read above.
	if errors.Is(err, model.ErrCollimatoFolderLoop) {
		return nil, model.NewAppError("collimato.folder.invalid_parent", http.StatusBadRequest)
	}

	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.NewAppError("collimato.folder.not_found", http.StatusNotFound)
	}

	if err != nil {
		tlog.Errorw("Failed to update folder",
			"workspace_id", workspaceID,
			"folder_id", folderID,
			"error", err,
		)
		return nil, model.NewAppError("collimato.folder.failed", http.StatusInternalServerError)
	}

	return &folder, nil
}

// DeleteCollimatoFolder deletes an empty folder: one with no folders,
// datasets or views in it.
func (a *App) DeleteCollimatoFolder(ctx context.Context, user model.User, workspaceID, folderID string) *model.AppError {
	if !a.CollimatoWorkspaceHasPermission(user, workspaceID, model.CollimatoPermissions.PermissionDeleteDataModels) {
		return model.NewAppError("datamodel.forbidden", http.StatusForbidden)
	}

	folders, appErr := a.workspaceFolders(ctx, workspaceID)
	if appErr != nil {
		return appErr
	}

	if !hasFolder(folders, folderID) {
		return model.NewAppError("collimato.folder.not_found", http.StatusNotFound)
	}

	dbCtx, cancel := a.dbCtx(ctx)
	defer cancel()

	err := a.Store.Collimato.DeleteFolder(dbCtx, workspaceID, folderID)
	if errors.Is(err, model.ErrCollimatoFolderNotEmpty) {
		return model.NewAppError("collimato.folder.not_empty", http.StatusConflict)
	}

	if err != nil {
		tlog.Errorw("Failed to delete folder",
			"workspace_id", workspaceID,
			"folder_id", folderID,
			"error", err,
		)
		return model.NewAppError("collimato.folder.failed", http.StatusInternalServerError)
	}

	return nil
}

// MoveDataModels puts datasets and views into a folder, or takes them out of
// their folder when folderID is empty. Only their folder changes.
func (a *App) MoveDataModels(ctx context.Context, user model.User, workspaceID string, files []model.DataModelRef, folderID string) *model.AppError {
	if !a.CollimatoWorkspaceHasPermission(user, workspaceID, model.CollimatoPermissions.PermissionEditDataModels) {
		return model.NewAppError("datamodel.forbidden", http.StatusForbidden)
	}

	if folderID != "" {
		folders, appErr := a.workspaceFolders(ctx, workspaceID)
		if appErr != nil {
			return appErr
		}

		if !hasFolder(folders, folderID) {
			return model.NewAppError("collimato.folder.not_found", http.StatusNotFound)
		}
	}

	// A model saved by someone else while these were read makes the whole
	// move start again from what is saved now, so that change is kept.
	for range maxMoveAttempts {
		changes, appErr := a.folderChanges(workspaceID, files, folderID)
		if appErr != nil {
			return appErr
		}

		err := a.changeBuilderModels(ctx, workspaceID, changes)
		if errors.Is(err, model.ErrDataModelChanged) {
			continue
		}

		if err != nil {
			tlog.Errorw("Failed to move data models",
				"workspace_id", workspaceID,
				"error", err,
			)
			return model.NewAppError("datamodel.file_write_failed", http.StatusInternalServerError)
		}

		return nil
	}

	return model.NewAppError("datamodel.changed", http.StatusConflict)
}

const maxMoveAttempts = 3

func (a *App) changeBuilderModels(ctx context.Context, workspaceID string, changes []model.BuilderModelChange) error {
	ctx, cancel := a.dbCtx(ctx)
	defer cancel()

	return a.Store.Collimato.ChangeBuilderModels(ctx, workspaceID, changes)
}

// folderChanges reads each model and works out its builder model with the
// folder set. Every model is checked before any is saved, so a model that
// cannot move leaves the others where they were.
func (a *App) folderChanges(workspaceID string, files []model.DataModelRef, folderID string) ([]model.BuilderModelChange, *model.AppError) {
	changes := make([]model.BuilderModelChange, 0, len(files))

	for _, ref := range files {
		change, appErr := a.folderChange(workspaceID, ref, folderID)
		if appErr != nil {
			return nil, appErr
		}

		changes = append(changes, change)
	}

	return changes, nil
}

func (a *App) folderChange(workspaceID string, ref model.DataModelRef, folderID string) (model.BuilderModelChange, *model.AppError) {
	file, err := a.Store.Collimato.GetWorkspaceFile(workspaceID, ref.Name, ref.FileType)
	if err != nil {
		tlog.Errorw("Failed to read data model",
			"workspace_id", workspaceID,
			"name", ref.Name,
			"error", err,
		)
		return model.BuilderModelChange{}, model.NewAppError("datamodel.file_read_failed", http.StatusInternalServerError)
	}

	// Only models made in the builder have a folder; one written by hand is
	// kept as it is.
	if file == nil || file.BuilderModel == nil {
		return model.BuilderModelChange{}, model.NewAppError("datamodel.invalid_model", http.StatusBadRequest)
	}

	changed, err := withFolder(*file.BuilderModel, ref.FileType, folderID)
	if err != nil {
		return model.BuilderModelChange{}, model.NewAppError("datamodel.invalid_model", http.StatusBadRequest)
	}

	change := model.BuilderModelChange{
		FileID: file.ID,
		Old:    *file.BuilderModel,
		New:    changed,
	}

	return change, nil
}

func withFolder(builderModel, fileType, folderID string) (string, error) {
	var changed any

	switch fileType {
	case model.CollimatoFileTypeDataset:
		var dataset model.Dataset
		if err := json.Unmarshal([]byte(builderModel), &dataset); err != nil {
			return "", err
		}

		dataset.FolderID = folderID
		changed = dataset
	case model.CollimatoFileTypeView:
		var view model.View
		if err := json.Unmarshal([]byte(builderModel), &view); err != nil {
			return "", err
		}

		view.FolderID = folderID
		changed = view
	default:
		return "", errUnknownFileType
	}

	encoded, err := json.Marshal(changed)
	if err != nil {
		return "", err
	}

	return string(encoded), nil
}

func (a *App) checkFolderExists(ctx context.Context, workspaceID, folderID string) *model.AppError {
	if folderID == "" {
		return nil
	}

	folders, appErr := a.workspaceFolders(ctx, workspaceID)
	if appErr != nil {
		return appErr
	}

	if !hasFolder(folders, folderID) {
		return model.NewAppError("collimato.folder.not_found", http.StatusNotFound)
	}

	return nil
}

func (a *App) workspaceFolders(ctx context.Context, workspaceID string) ([]model.CollimatoFolder, *model.AppError) {
	ctx, cancel := a.dbCtx(ctx)
	defer cancel()

	folders, err := a.Store.Collimato.GetFolders(ctx, workspaceID)
	if err != nil {
		tlog.Errorw("Failed to read folders",
			"workspace_id", workspaceID,
			"error", err,
		)
		return nil, model.NewAppError("collimato.folder.failed", http.StatusInternalServerError)
	}

	return folders, nil
}

func folderNameFits(name string) bool {
	length := utf8.RuneCountInString(name)

	return length > 0 && length <= maxFolderNameLength
}

func folderByID(folders []model.CollimatoFolder, folderID string) (model.CollimatoFolder, bool) {
	for _, folder := range folders {
		if folder.ID == folderID {
			return folder, true
		}
	}

	return model.CollimatoFolder{}, false
}

func hasFolder(folders []model.CollimatoFolder, folderID string) bool {
	_, found := folderByID(folders, folderID)

	return found
}

// folderNameTaken says whether another folder in the same parent has the
// name, ignoring case, as the database's unique key does.
func folderNameTaken(folders []model.CollimatoFolder, parentID, name, ownID string) bool {
	for _, folder := range folders {
		sameParent := folder.ParentID == parentID
		sameName := strings.EqualFold(folder.Name, name)

		if sameParent && sameName && folder.ID != ownID {
			return true
		}
	}

	return false
}

// folderIsInside says whether a folder is the other folder or inside it, at
// any depth.
func folderIsInside(folders []model.CollimatoFolder, folderID, otherID string) bool {
	seen := make(map[string]bool)

	for folderID != "" && !seen[folderID] {
		if folderID == otherID {
			return true
		}

		seen[folderID] = true

		folder, found := folderByID(folders, folderID)
		if !found {
			return false
		}

		folderID = folder.ParentID
	}

	return false
}

func folderPaths(folders []model.CollimatoFolder) map[string]string {
	paths := make(map[string]string, len(folders))

	for _, folder := range folders {
		names := []string{}
		seen := make(map[string]bool)
		current := folder

		for {
			names = append([]string{current.Name}, names...)
			seen[current.ID] = true

			parent, found := folderByID(folders, current.ParentID)
			if !found || seen[parent.ID] {
				break
			}

			current = parent
		}

		paths[folder.ID] = strings.Join(names, " / ")
	}

	return paths
}
