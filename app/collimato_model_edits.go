// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/twigex/twigex/collimato"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/queryengine"
	"github.com/twigex/twigex/tlog"
)

// DatasetEdit is a change to a saved dataset that keeps every field it has.
// Charts, dashboards and role rules name fields, so removing or renaming one
// is left to the builder, where the person sees what uses it.
type DatasetEdit struct {
	Title    *string
	FolderID *string

	// AddJoins adds joins, or replaces the join to the same dataset.
	AddJoins []model.DatasetJoin

	RemoveJoins []string

	AddFields []string

	// Primary keys start hidden, but the knowledge graph needs one as an
	// entity type's key.
	ShowFields []string

	AddMeasures []model.DatasetMeasure
}

// ViewEdit is a change to a saved view that keeps every field it has: it
// adds parts, adds fields to its parts, or changes its title or folder.
type ViewEdit struct {
	Title    *string
	FolderID *string
	AddParts []model.ViewPart
}

// EditDataset changes a saved dataset and saves it as the builder does, so
// every check of a save applies.
func (a *App) EditDataset(ctx context.Context, user model.User, workspaceID, name string, edit DatasetEdit) (*model.DataModelFile, *model.AppError) {
	if !a.CollimatoWorkspaceHasPermission(user, workspaceID, model.CollimatoPermissions.PermissionEditDataModels) {
		return nil, model.NewAppError("datamodel.forbidden", http.StatusForbidden)
	}

	dataset, appErr := a.savedDataset(workspaceID, name)
	if appErr != nil {
		return nil, appErr
	}

	if edit.Title != nil {
		dataset.Title = *edit.Title
	}

	if edit.FolderID != nil {
		dataset.FolderID = *edit.FolderID
	}

	columns, appErr := a.datasetTableColumns(ctx, user, workspaceID, dataset)
	if appErr != nil {
		return nil, appErr
	}

	for _, target := range edit.RemoveJoins {
		if appErr := a.removeJoin(workspaceID, &dataset, target); appErr != nil {
			return nil, appErr
		}
	}

	for _, join := range edit.AddJoins {
		if appErr := a.addJoin(ctx, user, workspaceID, &dataset, columns, join); appErr != nil {
			return nil, appErr
		}
	}

	for _, fieldName := range edit.ShowFields {
		appErr := showHiddenKey(&dataset, fieldName)
		if appErr != nil {
			return nil, appErr
		}
	}

	for _, columnName := range edit.AddFields {
		if isHiddenKey(dataset, columnName) {
			return nil, hiddenKeyError("datamodel.field_is_hidden_key", columnName)
		}

		dimension, appErr := datasetFieldFromColumn(columns, columnName)
		if appErr != nil {
			return nil, appErr
		}

		dataset.Dimensions = append(dataset.Dimensions, dimension)
	}

	for _, measure := range edit.AddMeasures {
		usesColumn := !measure.Custom && measure.Type != "count"
		if usesColumn && !hasColumn(columns, measure.SQL) {
			return nil, columnNotFound(measure.SQL)
		}

		dataset.Measures = append(dataset.Measures, measure)
	}

	if appErr := a.checkNewModelErrors(workspaceID, model.CollimatoFileTypeDataset, dataset.Name, dataset); appErr != nil {
		return nil, appErr
	}

	return a.SaveDataset(ctx, user, workspaceID, dataset, true)
}

// CreateDataModelView saves a new view after checking it can be used: each path
// follows joins that exist and its fields are there.
func (a *App) CreateDataModelView(ctx context.Context, user model.User, workspaceID string, view model.View) (*model.DataModelFile, *model.AppError) {
	if !a.CollimatoWorkspaceHasPermission(user, workspaceID, model.CollimatoPermissions.PermissionCreateDataModels) {
		return nil, model.NewAppError("datamodel.forbidden", http.StatusForbidden)
	}

	if appErr := a.checkNewModelErrors(workspaceID, model.CollimatoFileTypeView, view.Name, view); appErr != nil {
		return nil, appErr
	}

	return a.SaveView(ctx, user, workspaceID, view, false)
}

// EditView changes a saved view and saves it as the builder does.
func (a *App) EditView(ctx context.Context, user model.User, workspaceID, name string, edit ViewEdit) (*model.DataModelFile, *model.AppError) {
	if !a.CollimatoWorkspaceHasPermission(user, workspaceID, model.CollimatoPermissions.PermissionEditDataModels) {
		return nil, model.NewAppError("datamodel.forbidden", http.StatusForbidden)
	}

	view, appErr := a.savedView(workspaceID, name)
	if appErr != nil {
		return nil, appErr
	}

	if edit.Title != nil {
		view.Title = *edit.Title
	}

	if edit.FolderID != nil {
		view.FolderID = *edit.FolderID
	}

	for _, part := range edit.AddParts {
		view.Parts = withViewPart(view.Parts, part)
	}

	if appErr := a.checkNewModelErrors(workspaceID, model.CollimatoFileTypeView, view.Name, view); appErr != nil {
		return nil, appErr
	}

	return a.SaveView(ctx, user, workspaceID, view, true)
}

// withViewPart adds a part, or adds its fields to the part on the same path.
// A part that shows all fields stays so.
func withViewPart(parts []model.ViewPart, added model.ViewPart) []model.ViewPart {
	for position, part := range parts {
		if part.JoinPath != added.JoinPath {
			continue
		}

		showsAll := slices.Contains(part.Includes, "*")
		if showsAll {
			return parts
		}

		if slices.Contains(added.Includes, "*") {
			parts[position].Includes = []string{"*"}

			return parts
		}

		for _, field := range added.Includes {
			if !slices.Contains(part.Includes, field) {
				parts[position].Includes = append(parts[position].Includes, field)
			}
		}

		return parts
	}

	return append(parts, added)
}

func (a *App) savedDataset(workspaceID, name string) (model.Dataset, *model.AppError) {
	var dataset model.Dataset

	appErr := a.readSavedModel(workspaceID, name, model.CollimatoFileTypeDataset, &dataset)

	return dataset, appErr
}

func (a *App) savedView(workspaceID, name string) (model.View, *model.AppError) {
	var view model.View

	appErr := a.readSavedModel(workspaceID, name, model.CollimatoFileTypeView, &view)

	return view, appErr
}

func (a *App) readSavedModel(workspaceID, name, fileType string, builderModel any) *model.AppError {
	savedName, err := a.savedBuilderFileName(workspaceID, name, fileType)
	if err != nil {
		return model.NewAppError("datamodel.file_read_failed", http.StatusInternalServerError)
	}

	file, err := a.Store.Collimato.GetWorkspaceFile(workspaceID, savedName, fileType)
	if err != nil {
		tlog.Errorw("Failed to read data model",
			"workspace_id", workspaceID,
			"name", name,
			"error", err,
		)
		return model.NewAppError("datamodel.file_read_failed", http.StatusInternalServerError)
	}

	if file == nil || file.BuilderModel == nil {
		return model.NewAppError("datamodel.not_found", http.StatusNotFound)
	}

	if err := json.Unmarshal([]byte(*file.BuilderModel), builderModel); err != nil {
		return model.NewAppError("datamodel.invalid_model", http.StatusBadRequest)
	}

	return nil
}

// datasetTableColumns lists the columns of a dataset's table: from Twigex
// data's catalog, or from the connection's database.
func (a *App) datasetTableColumns(ctx context.Context, user model.User, workspaceID string, dataset model.Dataset) ([]model.ColumnDetail, *model.AppError) {
	if dataset.ConnectionID == model.TwigexDataConnectionID {
		return a.twigexTableColumns(ctx, dataset.SqlTable)
	}

	databases, appErr := a.GetTables(ctx, user, workspaceID)
	if appErr != nil {
		return nil, appErr
	}

	for _, database := range databases {
		if database.Database != dataset.ConnectionID {
			continue
		}

		for _, table := range database.Tables {
			if table.Name == dataset.SqlTable {
				return withSuggestedTypes(database.Type, table.Columns), nil
			}
		}
	}

	return nil, model.NewAppError("datamodel.table_not_found", http.StatusBadRequest)
}

func (a *App) twigexTableColumns(ctx context.Context, tableName string) ([]model.ColumnDetail, *model.AppError) {
	tables, err := a.readTwigexDataCatalog(ctx)
	if err != nil {
		return nil, model.NewAppError("collimato.twigex_data_failed", http.StatusInternalServerError)
	}

	for _, table := range tables {
		if table.name != tableName {
			continue
		}

		listing := twigexDataListing([]twigexDataTable{table})

		return listing.Tables[0].Columns, nil
	}

	return nil, model.NewAppError("datamodel.table_not_found", http.StatusBadRequest)
}

func withSuggestedTypes(connectionType string, columns []model.ColumnDetail) []model.ColumnDetail {
	typed := make([]model.ColumnDetail, 0, len(columns))

	for _, column := range columns {
		if column.SuggestedType == "" {
			column.SuggestedType = collimato.SuggestBuilderType(connectionType, column.Type)
		}

		typed = append(typed, column)
	}

	return typed
}

func hasColumn(columns []model.ColumnDetail, name string) bool {
	return slices.ContainsFunc(columns, func(column model.ColumnDetail) bool {
		return column.Name == name
	})
}

func isHiddenKey(dataset model.Dataset, name string) bool {
	for _, dimension := range dataset.Dimensions {
		if dimension.Name == name {
			return dimension.PrimaryKey && !dimension.Public
		}
	}

	return false
}

func showHiddenKey(dataset *model.Dataset, name string) *model.AppError {
	if !isHiddenKey(*dataset, name) {
		return hiddenKeyError("datamodel.field_not_hidden", name)
	}

	for position := range dataset.Dimensions {
		if dataset.Dimensions[position].Name == name {
			dataset.Dimensions[position].Public = true
		}
	}

	return nil
}

func hiddenKeyError(id string, name string) *model.AppError {
	appErr := model.NewAppError(id, http.StatusBadRequest)
	appErr.Values = map[string]any{"Detail": name}

	return appErr
}

func columnNotFound(name string) *model.AppError {
	appErr := model.NewAppError("datamodel.column_not_found", http.StatusBadRequest)
	appErr.Values = map[string]any{"Detail": name}

	return appErr
}

func datasetFieldFromColumn(columns []model.ColumnDetail, name string) (model.DatasetDimension, *model.AppError) {
	for _, column := range columns {
		if column.Name != name {
			continue
		}

		if !datasetDimensionTypes[column.SuggestedType] {
			return model.DatasetDimension{}, columnNotFound(name)
		}

		dimension := model.DatasetDimension{
			Name:  column.Name,
			SQL:   column.Name,
			Type:  column.SuggestedType,
			Title: column.Title,
		}

		return dimension, nil
	}

	return model.DatasetDimension{}, columnNotFound(name)
}

// addJoin adds a join to another saved dataset on the same connection, both
// columns in their tables, or replaces the join to that dataset.
func (a *App) addJoin(ctx context.Context, user model.User, workspaceID string, dataset *model.Dataset, columns []model.ColumnDetail, join model.DatasetJoin) *model.AppError {
	target, appErr := a.savedDataset(workspaceID, join.Name)
	if appErr != nil {
		return appErr
	}

	if target.ConnectionID != dataset.ConnectionID {
		return model.NewAppError("datamodel.join_other_connection", http.StatusBadRequest)
	}

	if !hasColumn(columns, join.ThisColumn) {
		return columnNotFound(join.ThisColumn)
	}

	targetColumns, appErr := a.datasetTableColumns(ctx, user, workspaceID, target)
	if appErr != nil {
		return appErr
	}

	if !hasColumn(targetColumns, join.OtherColumn) {
		return columnNotFound(join.Name + "." + join.OtherColumn)
	}

	joins := slices.DeleteFunc(dataset.Joins, func(existing model.DatasetJoin) bool {
		return existing.Name == join.Name
	})

	dataset.Joins = append(joins, join)

	return nil
}

// removeJoin takes out the join to a dataset, unless a view follows it.
func (a *App) removeJoin(workspaceID string, dataset *model.Dataset, target string) *model.AppError {
	joined := slices.ContainsFunc(dataset.Joins, func(join model.DatasetJoin) bool {
		return join.Name == target
	})

	if !joined {
		return model.NewAppError("datamodel.join_not_found", http.StatusBadRequest)
	}

	views, err := a.Store.Collimato.GetWorkspaceFiles(workspaceID, model.CollimatoFileTypeView)
	if err != nil {
		return model.NewAppError("datamodel.file_read_failed", http.StatusInternalServerError)
	}

	for _, file := range views {
		if viewFollowsJoin(file, dataset.Name, target) {
			appErr := model.NewAppError("datamodel.join_used_by_view", http.StatusConflict)
			appErr.Values = map[string]any{"Detail": dataModelName(file.Name)}

			return appErr
		}
	}

	dataset.Joins = slices.DeleteFunc(dataset.Joins, func(join model.DatasetJoin) bool {
		return join.Name == target
	})

	return nil
}

func viewFollowsJoin(file model.CollimatoWorkspaceFile, from, to string) bool {
	if file.BuilderModel == nil {
		return false
	}

	var view model.View
	if err := json.Unmarshal([]byte(*file.BuilderModel), &view); err != nil {
		return false
	}

	for _, part := range view.Parts {
		steps := strings.Split(part.JoinPath, ".")

		for position := 1; position < len(steps); position++ {
			if steps[position-1] == from && steps[position] == to {
				return true
			}
		}
	}

	return false
}

// checkNewModelErrors refuses a dataset or view the engine could not use, in
// the workspace as it would be with it saved: an unknown join target, a view
// path that does not follow joins, a field shown twice.
func (a *App) checkNewModelErrors(workspaceID, fileType, name string, builderModel any) *model.AppError {
	files, appErr := a.workspaceModelFiles(workspaceID)
	if appErr != nil {
		return appErr
	}

	encoded, err := json.Marshal(builderModel)
	if err != nil {
		return model.NewAppError("datamodel.invalid_model", http.StatusBadRequest)
	}

	text := string(encoded)
	changed := model.CollimatoWorkspaceFile{Name: name, FileType: fileType, BuilderModel: &text}

	files = slices.DeleteFunc(files, func(file model.CollimatoWorkspaceFile) bool {
		return file.FileType == fileType && dataModelName(file.Name) == name
	})
	files = append(files, changed)

	models, _ := collimato.EngineModels(files)

	for _, source := range queryengine.ListFields(models).Sources {
		if source.Name != name || len(source.Errors) == 0 {
			continue
		}

		appErr := model.NewAppError("datamodel.model_has_errors", http.StatusBadRequest)
		appErr.Values = map[string]any{"Detail": engineErrorsText(source.Errors)}

		return appErr
	}

	return nil
}

func (a *App) workspaceModelFiles(workspaceID string) ([]model.CollimatoWorkspaceFile, *model.AppError) {
	var files []model.CollimatoWorkspaceFile

	for _, fileType := range []string{model.CollimatoFileTypeDataset, model.CollimatoFileTypeView} {
		filesOfType, err := a.Store.Collimato.GetWorkspaceFiles(workspaceID, fileType)
		if err != nil {
			return nil, model.NewAppError("datamodel.file_read_failed", http.StatusInternalServerError)
		}

		files = append(files, filesOfType...)
	}

	return files, nil
}

func engineErrorsText(engineErrors []queryengine.ModelError) string {
	texts := make([]string, 0, len(engineErrors))

	for _, engineError := range engineErrors {
		text := string(engineError.Code)
		if engineError.Field != "" {
			text += ": " + engineError.Field
		}

		texts = append(texts, text)
	}

	return strings.Join(texts, "; ")
}
