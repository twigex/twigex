// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"testing"

	"github.com/twigex/twigex/model"
)

func TestShowingAHiddenKeyMakesItPublic(t *testing.T) {
	dataset := model.Dataset{Dimensions: []model.DatasetDimension{
		{Name: "id", PrimaryKey: true},
		{Name: "name"},
	}}

	appErr := showHiddenKey(&dataset, "id")
	if appErr != nil {
		t.Fatalf("want the key shown, got %v", appErr)
	}

	if !dataset.Dimensions[0].Public {
		t.Errorf("want id public, got %+v", dataset.Dimensions[0])
	}
}

func TestOnlyAHiddenKeyCanBeShown(t *testing.T) {
	dataset := model.Dataset{Dimensions: []model.DatasetDimension{
		{Name: "id", PrimaryKey: true, Public: true},
		{Name: "name"},
	}}

	for _, name := range []string{"id", "name", "missing"} {
		appErr := showHiddenKey(&dataset, name)
		if appErr == nil || appErr.ID != "datamodel.field_not_hidden" {
			t.Errorf("%s: want field_not_hidden, got %v", name, appErr)
		}
	}
}

func TestAddingAHiddenKeyAgainIsRecognised(t *testing.T) {
	dataset := model.Dataset{Dimensions: []model.DatasetDimension{{Name: "id", PrimaryKey: true}}}

	if !isHiddenKey(dataset, "id") {
		t.Error("want id recognised as a hidden key")
	}

	if isHiddenKey(dataset, "email") {
		t.Error("want a column that is not a field not taken for a hidden key")
	}
}
