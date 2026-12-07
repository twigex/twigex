// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package collimato

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"github.com/twigex/twigex/queryengine"
)

func answerModels() queryengine.Models {
	orders := queryengine.Dataset{
		Name:         "orders",
		Table:        "orders",
		ConnectionID: "connection-1",
		Dimensions: []queryengine.Dimension{
			{Name: "id", Type: queryengine.FieldTypeNumber, SQL: "id", IsPrimaryKey: true},
			{Name: "ordered_at", Type: queryengine.FieldTypeTime, SQL: "ordered_at"},
			{Name: "country", Type: queryengine.FieldTypeText, SQL: "country"},
		},
		Measures: []queryengine.Measure{
			{Name: "count", Type: queryengine.MeasureCount},
			{Name: "revenue", Type: queryengine.MeasureSum, SQL: "amount"},
		},
		Joins: []queryengine.Join{
			{OtherDataset: "stores", Relationship: queryengine.ManyToOne, Column: "store_id", OtherColumn: "id"},
		},
	}

	stores := queryengine.Dataset{
		Name:         "stores",
		Table:        "stores",
		ConnectionID: "connection-1",
		Dimensions: []queryengine.Dimension{
			{Name: "is_open", Type: queryengine.FieldTypeYesNo, SQL: "is_open"},
		},
	}

	visits := queryengine.Dataset{
		Name:         "website_visits",
		Table:        "website_visits",
		ConnectionID: "connection-1",
		Measures: []queryengine.Measure{
			{Name: "visits", Type: queryengine.MeasureAverage, SQL: "visits"},
		},
	}

	broken := queryengine.Dataset{
		Name:         "returns",
		Table:        "returns",
		ConnectionID: "connection-1",
		Joins: []queryengine.Join{
			{OtherDataset: "missing", Relationship: queryengine.ManyToOne, Column: "a", OtherColumn: "b"},
		},
	}

	sales := queryengine.View{
		Name:  "sales",
		Parts: []queryengine.ViewPart{{Path: []string{"orders"}, ChosenFields: []string{"country", "count"}}},
	}

	return queryengine.Models{
		Datasets: []queryengine.Dataset{orders, stores, visits, broken},
		Views:    []queryengine.View{sales},
	}
}

func answerLabels() Labels {
	labels := Labels{
		fieldTitles: map[string]string{
			"orders.ordered_at": "Order date",
			"orders.count":      "Orders",
		},
	}

	return labels
}

func findDatasetFields(t *testing.T, fieldList FieldList, name string) DatasetFields {
	t.Helper()

	for _, dataset := range fieldList.Datasets {
		if dataset.Name == name {
			return dataset
		}
	}

	t.Fatalf("%s is not in the field list", name)

	return DatasetFields{}
}

func TestFieldListForDataset(t *testing.T) {
	models := answerModels()
	fieldList := FieldListFor(models, queryengine.ListFields(models), answerLabels())

	orders := findDatasetFields(t, fieldList, "orders")

	if orders.Title != "Orders" || orders.IsView {
		t.Errorf("orders: %+v", orders)
	}

	want := []Field{
		{Key: "orders.id", Title: "ID", FullTitle: "Orders ID", Kind: "dimension", Type: "number", IsPrimaryKey: true, Sources: []string{"orders.id"}},
		{Key: "orders.ordered_at", Title: "Order date", FullTitle: "Orders Order date", Kind: "dimension", Type: "time", Sources: []string{"orders.ordered_at"}},
		{Key: "orders.country", Title: "Country", FullTitle: "Orders Country", Kind: "dimension", Type: "string", Sources: []string{"orders.country"}},
		{Key: "orders.count", Title: "Orders", FullTitle: "Orders Orders", Kind: "measure", Type: "number", MeasureType: "count", Sources: []string{"orders.count"}},
		{Key: "orders.revenue", Title: "Revenue", FullTitle: "Orders Revenue", Kind: "measure", Type: "number", MeasureType: "sum", Sources: []string{"orders.revenue"}},
	}

	if !reflect.DeepEqual(orders.Fields, want) {
		t.Errorf("want fields\n%+v\ngot\n%+v", want, orders.Fields)
	}

	stores := findDatasetFields(t, fieldList, "stores")
	if stores.Fields[0].Type != "boolean" {
		t.Errorf("want a yes/no field as the builder's boolean, got %q", stores.Fields[0].Type)
	}

	sales := findDatasetFields(t, fieldList, "sales")
	if !sales.IsView || sales.Fields[1].MeasureType != "count" {
		t.Errorf("sales: %+v", sales)
	}
}

// A chart on a dataset may use the datasets its joins lead to, one join
// after another, but not the ones that only join to it: a query follows
// joins only in the direction they were made.
func TestFieldListSaysWhichDatasetsEachReaches(t *testing.T) {
	models := answerModels()

	regions := queryengine.Dataset{
		Name: "regions", Table: "regions", ConnectionID: "connection-1",
		Dimensions: []queryengine.Dimension{{Name: "id", Type: queryengine.FieldTypeNumber, SQL: "id", IsPrimaryKey: true}},
	}

	for position, dataset := range models.Datasets {
		if dataset.Name == "stores" {
			models.Datasets[position].Joins = []queryengine.Join{
				{OtherDataset: "regions", Relationship: queryengine.ManyToOne, Column: "region_id", OtherColumn: "id"},
				{OtherDataset: "returns", Relationship: queryengine.ManyToOne, Column: "id", OtherColumn: "store_id"},
			}
		}
	}

	models.Datasets = append(models.Datasets, regions)

	fieldList := FieldListFor(models, queryengine.ListFields(models), answerLabels())

	want := map[string][]string{
		"orders":         {"regions", "stores"},
		"stores":         {"regions"},
		"regions":        {},
		"website_visits": {},
		"sales":          {},
	}

	for name, wantReaches := range want {
		got := findDatasetFields(t, fieldList, name).Reaches
		if !slices.Equal(got, wantReaches) {
			t.Errorf("%s: want it to reach %v, got %v", name, wantReaches, got)
		}
	}
}

func TestFieldListLeavesOutModelsWithErrors(t *testing.T) {
	models := answerModels()
	engineFieldList := queryengine.ListFields(models)
	fieldList := FieldListFor(models, engineFieldList, answerLabels())

	for _, dataset := range fieldList.Datasets {
		if dataset.Name == "returns" {
			t.Errorf("a dataset with errors is listed: %+v", dataset)
		}
	}

	unsupported := []UnsupportedFile{
		{Name: "legacy.js", Reason: UnsupportedWrittenByHand},
		{Name: "odd", Reason: UnsupportedCannotRead, Detail: `measure "b" has unknown type "median"`},
	}

	modelErrors := ModelErrors(unsupported, engineFieldList)

	want := []ModelError{
		{Name: "legacy.js", Reason: UnsupportedWrittenByHand},
		{Name: "odd", Reason: UnsupportedCannotRead, Detail: `measure "b" has unknown type "median"`},
		{Name: "returns", Reason: UnsupportedHasErrors, Detail: "unknown_join_target: missing"},
	}

	if !reflect.DeepEqual(modelErrors, want) {
		t.Errorf("want model errors\n%+v\ngot\n%+v", want, modelErrors)
	}
}

func TestModelsThatMayComeBack(t *testing.T) {
	writtenByHand := FieldList{ModelErrors: []ModelError{{Name: "legacy.js", Reason: UnsupportedWrittenByHand}}}
	if writtenByHand.HasModelsThatMayComeBack() {
		t.Error("a file written by hand stays unsupported, so it cannot come back")
	}

	withErrors := FieldList{ModelErrors: []ModelError{{Name: "returns", Reason: UnsupportedHasErrors}}}
	if !withErrors.HasModelsThatMayComeBack() {
		t.Error("a model with errors comes back once fixed")
	}
}

func TestAnswerFor(t *testing.T) {
	result := queryengine.Result{
		Columns: []queryengine.Column{
			{Key: "orders.ordered_at", Kind: queryengine.FieldKindDimension, Type: queryengine.FieldTypeTime, DateStep: queryengine.DateStepMonth},
			{Key: "stores.is_open", Kind: queryengine.FieldKindDimension, Type: queryengine.FieldTypeYesNo},
			{Key: "orders.revenue", Kind: queryengine.FieldKindMeasure, Type: queryengine.FieldTypeNumber},
			{Key: "sales.count", Kind: queryengine.FieldKindMeasure, Type: queryengine.FieldTypeNumber},
		},
		Rows: []map[string]any{
			{"orders.ordered_at": "2025-11-01T00:00:00Z", "stores.is_open": true, "orders.revenue": 43412.27, "sales.count": 12},
		},
		DateRanges: []queryengine.ResolvedDateRange{
			{Field: "orders.ordered_at", Start: "2025-01-01T00:00:00Z", End: "2025-12-31T23:59:59.999Z"},
		},
	}

	models := answerModels()
	answer := AnswerFor(result, queryengine.ListFields(models), answerLabels())

	encoded, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}

	want := `{"columns":[` +
		`{"key":"orders.ordered_at","title":"Order date","fullTitle":"Orders Order date","kind":"dimension","type":"time","dateStep":"month"},` +
		`{"key":"stores.is_open","title":"Is Open","fullTitle":"Stores Is Open","kind":"dimension","type":"boolean"},` +
		`{"key":"orders.revenue","title":"Revenue","fullTitle":"Orders Revenue","kind":"measure","type":"number"},` +
		`{"key":"sales.count","title":"Orders","fullTitle":"Sales Orders","kind":"measure","type":"number"}],` +
		`"rows":[{"orders.ordered_at":"2025-11-01T00:00:00Z","orders.revenue":43412.27,"sales.count":12,"stores.is_open":true}],` +
		`"dateRanges":[{"field":"orders.ordered_at","start":"2025-01-01T00:00:00Z","end":"2025-12-31T23:59:59.999Z"}]}`

	if string(encoded) != want {
		t.Errorf("want\n%s\ngot\n%s", want, encoded)
	}
}

func TestAnswerForNoRowsHasEmptyLists(t *testing.T) {
	answer := AnswerFor(queryengine.Result{Rows: []map[string]any{}}, queryengine.FieldList{}, Labels{})

	encoded, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}

	want := `{"columns":[],"rows":[],"dateRanges":[]}`
	if string(encoded) != want {
		t.Errorf("want %s, got %s", want, encoded)
	}
}

// A prefixed part of a view shows which dataset each field comes from by the
// dataset's title, also for datasets with generated names.
func TestPrefixedViewFieldsStartWithTheirDatasetsTitle(t *testing.T) {
	orders := queryengine.Dataset{
		Name: "orders", Table: "orders", ConnectionID: "c1",
		Dimensions: []queryengine.Dimension{
			{Name: "id", Type: queryengine.FieldTypeText, SQL: "id", IsPrimaryKey: true, IsHidden: true},
			{Name: "order_date", Type: queryengine.FieldTypeText, SQL: "order_date"},
			{Name: "client_id", Type: queryengine.FieldTypeText, SQL: "client_id"},
		},
		Joins: []queryengine.Join{{OtherDataset: "AbCd_t1", Relationship: queryengine.ManyToOne, Column: "client_id", OtherColumn: "id"}},
	}

	clients := queryengine.Dataset{
		Name: "AbCd_t1", Table: "clients", ConnectionID: "c1",
		Dimensions: []queryengine.Dimension{
			{Name: "id", Type: queryengine.FieldTypeText, SQL: "id", IsPrimaryKey: true, IsHidden: true},
			{Name: "name", Type: queryengine.FieldTypeText, SQL: "name"},
		},
		Measures: []queryengine.Measure{
			{Name: "count", Type: queryengine.MeasureCount},
			{Name: "clients", Type: queryengine.MeasureCount},
		},
	}

	order := queryengine.Dataset{Name: "order", Table: "order_table", ConnectionID: "c1",
		Dimensions: []queryengine.Dimension{{Name: "date", Type: queryengine.FieldTypeText, SQL: "date"}}}

	view := queryengine.View{
		Name: "crm",
		Parts: []queryengine.ViewPart{
			{Path: []string{"orders"}, ChosenFields: []string{"order_date"}},
			{Path: []string{"orders", "AbCd_t1"}, ChosenFields: []string{"name", "count", "clients"}, AddPrefix: true},
		},
	}

	labels := Labels{
		modelTitles: map[string]string{"AbCd_t1": "Clients"},
		fieldTitles: map[string]string{
			"AbCd_t1.name":    "Name",
			"AbCd_t1.clients": "Clients total",
		},
	}

	models := queryengine.Models{Datasets: []queryengine.Dataset{orders, clients, order}, Views: []queryengine.View{view}}
	fieldList := FieldListFor(models, queryengine.ListFields(models), labels)

	titles := []string{}
	for _, dataset := range fieldList.Datasets {
		if dataset.Name != "crm" {
			continue
		}

		for _, field := range dataset.Fields {
			titles = append(titles, field.Title)
		}
	}

	want := []string{"Order Date", "Clients Name", "Clients Count", "Clients total"}
	if !slices.Equal(titles, want) {
		t.Errorf("want %v, got %v", want, titles)
	}
}
