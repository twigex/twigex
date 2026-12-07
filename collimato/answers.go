// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package collimato

import (
	"sort"
	"strings"

	"github.com/twigex/twigex/queryengine"
)

var builderMeasureTypes = map[queryengine.MeasureType]string{
	queryengine.MeasureCount:         "count",
	queryengine.MeasureCountDistinct: "count_distinct",
	queryengine.MeasureSum:           "sum",
	queryengine.MeasureAverage:       "avg",
	queryengine.MeasureMinimum:       "min",
	queryengine.MeasureMaximum:       "max",
	queryengine.MeasureFormula:       "number",
}

// FieldListFor writes the engine's field list for the browser, with
// Twigex's titles and folders. A dataset or view with errors is left out;
// ModelErrors lists it.
func FieldListFor(models queryengine.Models, engineFieldList queryengine.FieldList, labels Labels) FieldList {
	usable := make(map[string]bool)
	for _, source := range engineFieldList.Sources {
		if !source.IsView && len(source.Errors) == 0 {
			usable[source.Name] = true
		}
	}

	reaches := reachableDatasets(models, usable)

	fieldList := FieldList{Datasets: []DatasetFields{}}

	for _, dataset := range engineFieldList.Sources {
		if len(dataset.Errors) > 0 {
			continue
		}

		datasetTitle := labels.modelTitle(dataset.Name)

		datasetReaches := reaches[dataset.Name]
		if datasetReaches == nil {
			datasetReaches = []string{}
		}

		datasetFields := DatasetFields{
			Name:     dataset.Name,
			Title:    datasetTitle,
			FolderID: labels.folderIDs[dataset.Name],
			IsView:   dataset.IsView,
			Reaches:  datasetReaches,
			Fields:   []Field{},
		}

		for _, engineField := range dataset.Fields {
			title := labels.fieldTitle(engineField)

			field := Field{
				Key:          engineField.Key,
				Title:        title,
				FullTitle:    datasetTitle + " " + title,
				Kind:         string(engineField.Kind),
				Type:         builderFieldTypes[engineField.Type],
				MeasureType:  builderMeasureTypes[engineField.MeasureType],
				IsPrimaryKey: engineField.IsPrimaryKey,
				Sources:      engineField.Sources,
			}

			datasetFields.Fields = append(datasetFields.Fields, field)
		}

		fieldList.Datasets = append(fieldList.Datasets, datasetFields)
	}

	return fieldList
}

// reachableDatasets gives, for each dataset, the datasets its joins lead to,
// one join after another, in the direction each join was made: the ones a
// query starting from it can read. Datasets that cannot be used are left out.
func reachableDatasets(models queryengine.Models, usable map[string]bool) map[string][]string {
	joinsOf := make(map[string][]string, len(models.Datasets))
	for _, dataset := range models.Datasets {
		for _, join := range dataset.Joins {
			joinsOf[dataset.Name] = append(joinsOf[dataset.Name], join.OtherDataset)
		}
	}

	reaches := make(map[string][]string, len(models.Datasets))

	for _, dataset := range models.Datasets {
		if !usable[dataset.Name] {
			continue
		}

		reached := map[string]bool{dataset.Name: true}
		waiting := []string{dataset.Name}
		found := []string{}

		for len(waiting) > 0 {
			current := waiting[0]
			waiting = waiting[1:]

			for _, other := range joinsOf[current] {
				if reached[other] || !usable[other] {
					continue
				}

				reached[other] = true
				found = append(found, other)
				waiting = append(waiting, other)
			}
		}

		sort.Strings(found)
		reaches[dataset.Name] = found
	}

	return reaches
}

// UnsupportedHasErrors is a model the engine read but cannot use, such as a
// join to a dataset that does not exist.
const UnsupportedHasErrors UnsupportedReason = "has_errors"

// ModelErrors lists the saved files the engine cannot read and the datasets
// and views it read but cannot use.
func ModelErrors(unsupported []UnsupportedFile, engineFieldList queryengine.FieldList) []ModelError {
	var modelErrors []ModelError

	for _, file := range unsupported {
		modelError := ModelError{Name: file.Name, Reason: file.Reason, Detail: file.Detail}
		modelErrors = append(modelErrors, modelError)
	}

	for _, dataset := range engineFieldList.Sources {
		if len(dataset.Errors) == 0 {
			continue
		}

		modelError := ModelError{
			Name:   dataset.Name,
			Reason: UnsupportedHasErrors,
			Detail: modelErrorsText(dataset.Errors),
		}

		modelErrors = append(modelErrors, modelError)
	}

	return modelErrors
}

func modelErrorsText(engineErrors []queryengine.ModelError) string {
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

// AnswerFor writes the engine's result for the browser, with each column's
// titles, as the field list names it, and the builder's word for its type.
func AnswerFor(result queryengine.Result, engineFieldList queryengine.FieldList, labels Labels) Answer {
	answer := Answer{
		Columns:    make([]AnswerColumn, 0, len(result.Columns)),
		Rows:       result.Rows,
		DateRanges: make([]AnswerDateRange, 0, len(result.DateRanges)),
	}

	listedFields := make(map[string]queryengine.Field)

	for _, source := range engineFieldList.Sources {
		for _, field := range source.Fields {
			listedFields[field.Key] = field
		}
	}

	for _, column := range result.Columns {
		datasetName, shownName, _ := strings.Cut(column.Key, ".")

		title := MakeTitle(shownName)

		listed, found := listedFields[column.Key]
		if found {
			title = labels.fieldTitle(listed)
		}

		answerColumn := AnswerColumn{
			Key:       column.Key,
			Title:     title,
			FullTitle: labels.modelTitle(datasetName) + " " + title,
			Kind:      string(column.Kind),
			Type:      builderFieldTypes[column.Type],
			DateStep:  string(column.DateStep),
		}

		answer.Columns = append(answer.Columns, answerColumn)
	}

	for _, dateRange := range result.DateRanges {
		answerRange := AnswerDateRange{Field: dateRange.Field, Start: dateRange.Start, End: dateRange.End}
		answer.DateRanges = append(answer.DateRanges, answerRange)
	}

	return answer
}
