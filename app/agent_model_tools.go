// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/twigex/twigex/model"
)

var agentMeasureTypes = map[string]string{
	"sum":            "sum",
	"average":        "avg",
	"minimum":        "min",
	"maximum":        "max",
	"distinct_count": "countDistinct",
	"formula":        "number",
}

var agentRelationships = []string{"many_to_one", "one_to_many", "one_to_one"}

type agentJoinInput struct {
	Dataset      string `json:"dataset"`
	Column       string `json:"column"`
	OtherColumn  string `json:"other_column"`
	Relationship string `json:"relationship"`
}

type agentMeasureInput struct {
	Name    string `json:"name"`
	Type    string `json:"type"`
	Column  string `json:"column"`
	Formula string `json:"formula"`
	Title   string `json:"title"`
}

type agentViewPartInput struct {
	Path   string   `json:"path"`
	Fields []string `json:"fields"`
	Prefix bool     `json:"prefix"`
}

func joinSchema() map[string]any {
	return objectSchema(map[string]any{
		"dataset":      textField("The dataset to join to, by name."),
		"column":       textField("This dataset's column that holds the other's key, such as status."),
		"other_column": textField("The other dataset's column it matches, usually id."),
		"relationship": map[string]any{"type": "string", "enum": agentRelationships, "description": "many_to_one when many of this dataset's rows match one of the other's, as tasks to a status."},
	}, "dataset", "column", "other_column", "relationship")
}

func measureSchema() map[string]any {
	return objectSchema(map[string]any{
		"name":    textField("The new measure's name: letters, digits and _."),
		"type":    map[string]any{"type": "string", "enum": []string{"sum", "average", "minimum", "maximum", "distinct_count", "formula"}},
		"column":  textField("For every type but formula: the column of the dataset's table."),
		"formula": textField("For formula: arithmetic on the dataset's measures, such as {revenue} / {count}."),
		"title":   textField("Optional. The name people see."),
	}, "name", "type")
}

func viewPartSchema() map[string]any {
	return objectSchema(map[string]any{
		"path":   textField("The base dataset, or the datasets to follow from it by their joins, such as tasks or tasks.statuses."),
		"fields": textListField("The fields to show from the last dataset of the path, or [\"*\"] for all."),
		"prefix": map[string]any{"type": "boolean", "description": "Optional. True to put the dataset's name in front of its fields, when two parts have fields of the same name."},
	}, "path", "fields")
}

func (a *App) editDatasetTool() agentFuncTool {
	type input struct {
		WorkspaceID string              `json:"workspace_id"`
		Dataset     string              `json:"dataset"`
		Title       *string             `json:"title"`
		Folder      *string             `json:"folder"`
		AddJoins    []agentJoinInput    `json:"add_joins"`
		RemoveJoins []string            `json:"remove_joins"`
		AddFields   []string            `json:"add_fields"`
		ShowFields  []string            `json:"show_fields"`
		AddMeasures []agentMeasureInput `json:"add_measures"`
	}

	return newAgentTool(
		"edit_dataset",
		"Changes a dataset in a Collimato workspace: joins it to other datasets on the same connection (also of other projects), takes joins out, adds fields from its table's columns, shows a hidden primary key, adds measures, or changes its title or folder. It never removes or renames a field: charts and access rules use them. A dataset's primary key, usually id, is a field hidden from charts and the knowledge graph; adding it again fails with field_is_hidden_key, so show it with show_fields instead. A column marked → table.id in list_database_tables holds that table's id: join it to that table's dataset on id.",
		objectSchema(map[string]any{
			"workspace_id": textField("The workspace id from list_collimato_workspaces."),
			"dataset":      textField("The dataset's name from list_datasets."),
			"title":        textField("Optional. A new title."),
			"folder":       textField("Optional. The folder by its path from list_datasets, such as Marketing; empty to take it out of its folder."),
			"add_joins":    map[string]any{"type": "array", "items": joinSchema(), "description": "Optional. Joins to add; one to a dataset already joined replaces it."},
			"remove_joins": textListField("Optional. The datasets whose joins to take out."),
			"add_fields":   textListField("Optional. Columns of the dataset's table to add as fields."),
			"show_fields":  textListField("Optional. Hidden primary key fields to show, such as id. Do it when a knowledge graph entity type needs it as its key; it then also shows in charts."),
			"add_measures": map[string]any{"type": "array", "items": measureSchema(), "description": "Optional. Measures to add."},
		}, "workspace_id", "dataset"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			values := input{}

			if err := readToolInput(inputJSON, &values); err != nil {
				return "", err
			}

			workspaceID, err := requireToolText(values.WorkspaceID, "workspace_id")
			if err != nil {
				return "", err
			}

			datasetName, err := requireToolText(values.Dataset, "dataset")
			if err != nil {
				return "", err
			}

			edit := DatasetEdit{
				Title:       values.Title,
				RemoveJoins: uniqueValues(values.RemoveJoins),
				AddFields:   uniqueValues(values.AddFields),
				ShowFields:  uniqueValues(values.ShowFields),
			}

			edit.FolderID, err = a.agentFolderID(ctx, workspaceID, values.Folder)
			if err != nil {
				return "", err
			}

			for _, join := range values.AddJoins {
				edit.AddJoins = append(edit.AddJoins, model.DatasetJoin{
					Name:         strings.TrimSpace(join.Dataset),
					Relationship: join.Relationship,
					ThisColumn:   strings.TrimSpace(join.Column),
					OtherColumn:  strings.TrimSpace(join.OtherColumn),
				})
			}

			for _, measure := range values.AddMeasures {
				datasetMeasure, err := agentMeasure(measure)
				if err != nil {
					return "", err
				}

				edit.AddMeasures = append(edit.AddMeasures, datasetMeasure)
			}

			saved, appErr := a.EditDataset(ctx, user, workspaceID, datasetName, edit)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(map[string]any{"dataset": dataModelName(saved.Name), "saved": true})
		},
	)
}

func agentMeasure(measure agentMeasureInput) (model.DatasetMeasure, error) {
	builderType, known := agentMeasureTypes[measure.Type]
	if !known {
		return model.DatasetMeasure{}, errors.New("unknown measure type " + measure.Type)
	}

	datasetMeasure := model.DatasetMeasure{
		Name:  strings.TrimSpace(measure.Name),
		Type:  builderType,
		SQL:   strings.TrimSpace(measure.Column),
		Title: strings.TrimSpace(measure.Title),
	}

	if measure.Type == "formula" {
		datasetMeasure.SQL = strings.TrimSpace(measure.Formula)
		datasetMeasure.Custom = true
	}

	if datasetMeasure.SQL == "" {
		return model.DatasetMeasure{}, errors.New("measure " + datasetMeasure.Name + " needs a column or formula")
	}

	return datasetMeasure, nil
}

func (a *App) createViewTool() agentFuncTool {
	type input struct {
		WorkspaceID string               `json:"workspace_id"`
		Name        string               `json:"name"`
		Title       string               `json:"title"`
		Folder      *string              `json:"folder"`
		Parts       []agentViewPartInput `json:"parts"`
	}

	return newAgentTool(
		"create_view",
		"Makes a view in a Collimato workspace: one object people can be given access to, showing chosen fields of a base dataset and of the datasets joined to it. Every path starts at the same base dataset and follows its joins, which edit_dataset adds. A view adds no data of its own.",
		objectSchema(map[string]any{
			"workspace_id": textField("The workspace id from list_collimato_workspaces."),
			"name":         textField("The view's name: letters, digits and _, not used by any dataset or view."),
			"title":        textField("Optional. The name people see."),
			"folder":       textField("Optional. The folder by its path from list_datasets."),
			"parts":        map[string]any{"type": "array", "items": viewPartSchema(), "description": "What the view shows: the base dataset first, then the datasets joined to it."},
		}, "workspace_id", "name", "parts"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			values := input{}

			if err := readToolInput(inputJSON, &values); err != nil {
				return "", err
			}

			workspaceID, err := requireToolText(values.WorkspaceID, "workspace_id")
			if err != nil {
				return "", err
			}

			name, err := requireToolText(values.Name, "name")
			if err != nil {
				return "", err
			}

			if len(values.Parts) == 0 {
				return "", errors.New("give at least one part")
			}

			folderID, err := a.agentFolderID(ctx, workspaceID, values.Folder)
			if err != nil {
				return "", err
			}

			view := model.View{
				Name:  name,
				Title: strings.TrimSpace(values.Title),
				Parts: agentViewParts(values.Parts),
			}

			if folderID != nil {
				view.FolderID = *folderID
			}

			saved, appErr := a.CreateDataModelView(ctx, user, workspaceID, view)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(map[string]any{"view": dataModelName(saved.Name), "saved": true})
		},
	)
}

func (a *App) editViewTool() agentFuncTool {
	type input struct {
		WorkspaceID string               `json:"workspace_id"`
		View        string               `json:"view"`
		Title       *string              `json:"title"`
		Folder      *string              `json:"folder"`
		AddParts    []agentViewPartInput `json:"add_parts"`
	}

	return newAgentTool(
		"edit_view",
		"Changes a view in a Collimato workspace: adds fields of a dataset already in it, adds another joined dataset with its fields, or changes its title or folder. It never removes or renames a field: charts and access rules use them.",
		objectSchema(map[string]any{
			"workspace_id": textField("The workspace id from list_collimato_workspaces."),
			"view":         textField("The view's name from list_datasets."),
			"title":        textField("Optional. A new title."),
			"folder":       textField("Optional. The folder by its path from list_datasets; empty to take it out of its folder."),
			"add_parts":    map[string]any{"type": "array", "items": viewPartSchema(), "description": "Optional. Fields to add: on a path the view has, they join its fields; on a new path, it becomes a new part."},
		}, "workspace_id", "view"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			values := input{}

			if err := readToolInput(inputJSON, &values); err != nil {
				return "", err
			}

			workspaceID, err := requireToolText(values.WorkspaceID, "workspace_id")
			if err != nil {
				return "", err
			}

			viewName, err := requireToolText(values.View, "view")
			if err != nil {
				return "", err
			}

			edit := ViewEdit{
				Title:    values.Title,
				AddParts: agentViewParts(values.AddParts),
			}

			edit.FolderID, err = a.agentFolderID(ctx, workspaceID, values.Folder)
			if err != nil {
				return "", err
			}

			saved, appErr := a.EditView(ctx, user, workspaceID, viewName, edit)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(map[string]any{"view": dataModelName(saved.Name), "saved": true})
		},
	)
}

func agentViewParts(parts []agentViewPartInput) []model.ViewPart {
	viewParts := make([]model.ViewPart, 0, len(parts))

	for _, part := range parts {
		viewPart := model.ViewPart{
			JoinPath: strings.TrimSpace(part.Path),
			Includes: uniqueValues(part.Fields),
			Prefix:   part.Prefix,
		}

		viewParts = append(viewParts, viewPart)
	}

	return viewParts
}

// agentFolderID finds a folder by the path list_datasets shows, such as
// "Marketing / Campaigns". No folder given leaves it as it is; an empty one
// takes the dataset or view out of its folder.
func (a *App) agentFolderID(ctx context.Context, workspaceID string, folder *string) (*string, error) {
	if folder == nil {
		return nil, nil
	}

	path := strings.TrimSpace(*folder)
	if path == "" {
		return &path, nil
	}

	folders, appErr := a.workspaceFolders(ctx, workspaceID)
	if appErr != nil {
		return nil, agentToolError(appErr)
	}

	for folderID, folderPath := range folderPaths(folders) {
		if strings.EqualFold(folderPath, path) {
			return &folderID, nil
		}
	}

	return nil, agentToolError(model.NewAppError("collimato.folder.not_found", http.StatusBadRequest))
}
