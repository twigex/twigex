// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package collimato

import (
	"encoding/json"
	"strings"

	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/queryengine"
)

// Labels are what people named datasets, views and their fields, and the
// folders they keep them in. They are Twigex's own: the engine works with
// names and keys only.
type Labels struct {
	modelTitles map[string]string
	fieldTitles map[string]string
	folderIDs   map[string]string
}

func LabelsOf(files []model.CollimatoWorkspaceFile) Labels {
	labels := Labels{
		modelTitles: make(map[string]string),
		fieldTitles: make(map[string]string),
		folderIDs:   make(map[string]string),
	}

	for _, file := range files {
		if file.BuilderModel == nil {
			continue
		}

		var saved struct {
			Name       string                   `json:"name"`
			Title      string                   `json:"title"`
			FolderID   string                   `json:"folder_id"`
			Dimensions []model.DatasetDimension `json:"dimensions"`
			Measures   []model.DatasetMeasure   `json:"measures"`
		}

		if err := json.Unmarshal([]byte(*file.BuilderModel), &saved); err != nil {
			continue
		}

		labels.modelTitles[saved.Name] = saved.Title
		labels.folderIDs[saved.Name] = saved.FolderID

		for _, dimension := range saved.Dimensions {
			labels.fieldTitles[saved.Name+"."+dimension.Name] = dimension.Title
		}

		for _, measure := range saved.Measures {
			labels.fieldTitles[saved.Name+"."+measure.Name] = measure.Title
		}
	}

	return labels
}

func (labels Labels) modelTitle(name string) string {
	return titleOrMadeFromName(labels.modelTitles[name], name)
}

// fieldTitle titles a listed field by the dataset field it comes from, its
// first source.
//
// A view part shown with its dataset's name in front of each field
// ("clients_name") gets the dataset's title in front of the field's title
// too, "Clients Name", so two parts' fields of the same title can be told
// apart. A title that already starts with the dataset's title is kept.
func (labels Labels) fieldTitle(engineField queryengine.Field) string {
	_, shownName, _ := strings.Cut(engineField.Key, ".")

	if len(engineField.Sources) == 0 {
		return MakeTitle(shownName)
	}

	source := engineField.Sources[0]
	sourceDataset, sourceField, _ := strings.Cut(source, ".")

	fieldTitle := titleOrMadeFromName(labels.fieldTitles[source], sourceField)

	if shownName == sourceField {
		return fieldTitle
	}

	datasetTitle := labels.modelTitle(sourceDataset)

	if strings.HasPrefix(strings.ToLower(fieldTitle), strings.ToLower(datasetTitle)) {
		return fieldTitle
	}

	return datasetTitle + " " + fieldTitle
}

func titleOrMadeFromName(title string, name string) string {
	if title != "" {
		return title
	}

	return MakeTitle(name)
}
