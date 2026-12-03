// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package queryengine

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// Stores 1 and 3 are the large ones: their sales are 100, 50, 25.50, 300 and
// 60. Stores 1 and 2 are in the North: 100, 50, 25.50, 10 and 40.

func TestAnAccessFilterOnADatasetLimitsAViewBuiltOnIt(t *testing.T) {
	request := Request{
		Dimensions:    []string{"shop_sales_view.channel"},
		Measures:      []string{"shop_sales_view.revenue"},
		SortBy:        []SortField{{Field: "shop_sales_view.channel"}},
		AccessFilters: []Filter{{Field: "shops.format", Operator: FilterEquals, Values: []string{"Large"}}},
		RowLimit:      100,
	}

	results := runShopQuery(t, request)

	wantRows := []map[string]any{
		{"shop_sales_view.channel": "post", "shop_sales_view.revenue": 60.0},
		{"shop_sales_view.channel": "shop", "shop_sales_view.revenue": 425.5},
		{"shop_sales_view.channel": "web", "shop_sales_view.revenue": 50.0},
	}

	checkRows(t, results, wantRows)
}

func TestAnAccessFilterReachesADatasetAtTheEndOfAViewPath(t *testing.T) {
	request := Request{
		Dimensions:    []string{"shop_sales_view.channel"},
		Measures:      []string{"shop_sales_view.revenue"},
		SortBy:        []SortField{{Field: "shop_sales_view.channel"}},
		AccessFilters: []Filter{{Field: "shop_regions.name", Operator: FilterEquals, Values: []string{"North"}}},
		RowLimit:      100,
	}

	results := runShopQuery(t, request)

	wantRows := []map[string]any{
		{"shop_sales_view.channel": "shop", "shop_sales_view.revenue": 135.5},
		{"shop_sales_view.channel": "web", "shop_sales_view.revenue": 90.0},
	}

	checkRows(t, results, wantRows)
}

// Outside a view, an access filter never adds a join: the application
// limits only datasets the query reads, and a limit on one it does not read
// would limit nothing.
func TestAnAccessFilterOnADatasetTheQueryDoesNotReadIsRefused(t *testing.T) {
	request := Request{
		Dimensions:    []string{"shop_sales.channel"},
		Measures:      []string{"shop_sales.revenue"},
		AccessFilters: []Filter{{Field: "shops.format", Operator: FilterEquals, Values: []string{"Large"}}},
		RowLimit:      100,
	}

	_, err := BuildQuery(shopModels(), request)

	var requestError *RequestError
	if !errors.As(err, &requestError) || requestError.Code != ErrorAccessFilterNotJoined {
		t.Fatalf("want ErrorAccessFilterNotJoined, got %v", err)
	}
}

func TestAnAccessFilterOnADatasetTheQueryJoinsThroughLimitsIt(t *testing.T) {
	request := Request{
		Dimensions:    []string{"shop_regions.name"},
		Measures:      []string{"shop_sales.revenue"},
		SortBy:        []SortField{{Field: "shop_regions.name"}},
		AccessFilters: []Filter{{Field: "shops.format", Operator: FilterEquals, Values: []string{"Large"}}},
		RowLimit:      100,
	}

	results := runShopQuery(t, request)

	wantRows := []map[string]any{
		{"shop_regions.name": "North", "shop_sales.revenue": 175.5},
		{"shop_regions.name": "South", "shop_sales.revenue": 360.0},
	}

	checkRows(t, results, wantRows)
}

// The request's own filters must not reach a dataset under a view: the asker
// could otherwise filter on a field the view leaves out and learn its values.
func TestARequestsOwnFilterCannotNameADatasetUnderAView(t *testing.T) {
	request := Request{
		Measures: []string{"shop_sales_view.revenue"},
		Filters:  []Filter{{Field: "shops.format", Operator: FilterEquals, Values: []string{"Large"}}},
		RowLimit: 100,
	}

	_, err := BuildQuery(shopModels(), request)

	var requestError *RequestError
	if !errors.As(err, &requestError) || requestError.Code != ErrorViewMixedWithOthers {
		t.Fatalf("want ErrorViewMixedWithOthers, got %v", err)
	}
}

func TestAnAccessFilterOutsideTheViewIsRefused(t *testing.T) {
	request := Request{
		Measures:      []string{"shops_view.count"},
		AccessFilters: []Filter{{Field: "shop_sales.channel", Operator: FilterEquals, Values: []string{"web"}}},
		RowLimit:      100,
	}

	_, err := BuildQuery(shopModels(), request)

	var requestError *RequestError
	if !errors.As(err, &requestError) || requestError.Code != ErrorUnknownField {
		t.Fatalf("want ErrorUnknownField, got %v", err)
	}
}

func TestReadsOfAViewListsEveryDatasetItIsBuiltOn(t *testing.T) {
	request := Request{Measures: []string{"shop_sales_view.revenue"}, RowLimit: 100}

	reads, err := ReadsOf(shopModels(), request)
	if err != nil {
		t.Fatalf("ReadsOf: %v", err)
	}

	wantDatasets := []string{"shop_sales", "shops", "shop_regions"}
	if !reflect.DeepEqual(reads.Datasets, wantDatasets) {
		t.Errorf("want datasets %v, got %v", wantDatasets, reads.Datasets)
	}

	wantSources := []string{"shop_sales.revenue"}
	if !reflect.DeepEqual(reads.FieldSources["shop_sales_view.revenue"], wantSources) {
		t.Errorf("want sources %v, got %v", wantSources, reads.FieldSources["shop_sales_view.revenue"])
	}
}

func TestReadsOfAJoinListsTheDatasetsItPassesThrough(t *testing.T) {
	request := Request{
		Dimensions: []string{"shop_regions.name"},
		Measures:   []string{"shop_sales.revenue"},
		RowLimit:   100,
	}

	reads, err := ReadsOf(shopModels(), request)
	if err != nil {
		t.Fatalf("ReadsOf: %v", err)
	}

	for _, name := range []string{"shop_sales", "shops", "shop_regions"} {
		if !slices.Contains(reads.Datasets, name) {
			t.Errorf("want %s among the datasets read, got %v", name, reads.Datasets)
		}
	}
}

func TestReadsOfAFormulaListsTheMeasuresItUses(t *testing.T) {
	request := Request{Measures: []string{"shop_sales.revenue_per_floor_area"}, RowLimit: 100}

	reads, err := ReadsOf(shopModels(), request)
	if err != nil {
		t.Fatalf("ReadsOf: %v", err)
	}

	want := []string{"shop_sales.revenue_per_floor_area", "shop_sales.revenue", "shops.total_floor_area"}
	if !reflect.DeepEqual(reads.FieldSources["shop_sales.revenue_per_floor_area"], want) {
		t.Errorf("want sources %v, got %v", want, reads.FieldSources["shop_sales.revenue_per_floor_area"])
	}
}

// Measures from two datasets are worked out in separate parts, and each part
// must keep the limit. The North's stores have 500 and 120 of floor area.
func TestAnAccessFilterLimitsEveryPartOfACombinedQuery(t *testing.T) {
	request := Request{
		Dimensions:    []string{"shop_sales_view.channel"},
		Measures:      []string{"shop_sales_view.revenue", "shop_sales_view.shops_total_floor_area"},
		SortBy:        []SortField{{Field: "shop_sales_view.channel"}},
		AccessFilters: []Filter{{Field: "shop_regions.name", Operator: FilterEquals, Values: []string{"North"}}},
		RowLimit:      100,
	}

	results := runShopQuery(t, request)

	wantRows := []map[string]any{
		{"shop_sales_view.channel": "shop", "shop_sales_view.revenue": 135.5, "shop_sales_view.shops_total_floor_area": 620.0},
		{"shop_sales_view.channel": "web", "shop_sales_view.revenue": 90.0, "shop_sales_view.shops_total_floor_area": 620.0},
	}

	checkRows(t, results, wantRows)
}

func chainDataset(name string, joinsTo ...string) Dataset {
	dataset := Dataset{
		Name:         name,
		Table:        "t_" + name,
		ConnectionID: "connection-1",
		Dimensions: []Dimension{
			{Name: "id", Type: FieldTypeNumber, SQL: "id", IsPrimaryKey: true},
			{Name: "name", Type: FieldTypeText, SQL: "name"},
		},
		Measures: []Measure{{Name: "count", Type: MeasureCount}},
	}

	for _, other := range joinsTo {
		join := Join{OtherDataset: other, Relationship: ManyToOne, Column: other + "_id", OtherColumn: "id"}
		dataset.Joins = append(dataset.Joins, join)
	}

	return dataset
}

func checkListsDataset(t *testing.T, what string, names []string, wanted string) {
	t.Helper()

	if !slices.Contains(names, wanted) {
		t.Errorf("%s: want %s listed, got %v", what, wanted, names)
	}
}

// Each part of a combined query finds its own joins. Here the part for
// a.count goes from d through x, which the joins for the whole request do
// not use.
func TestReadsOfListsTheDatasetsEveryPartJoins(t *testing.T) {
	models := Models{
		Datasets: []Dataset{
			chainDataset("c", "d", "a"),
			chainDataset("d", "x"),
			chainDataset("x", "a"),
			chainDataset("a"),
		},
		DatabaseTypes: testDatabaseTypes(),
	}

	request := Request{Dimensions: []string{"d.name"}, Measures: []string{"c.count", "a.count"}, RowLimit: 10}

	reads, err := ReadsOf(models, request)
	if err != nil {
		t.Fatalf("ReadsOf: %v", err)
	}

	built, err := BuildQuery(models, request)
	if err != nil {
		t.Fatalf("BuildQuery: %v", err)
	}

	checkListsDataset(t, "ReadsOf", reads.Datasets, "x")
	checkListsDataset(t, "BuildQuery", built.Datasets, "x")
}

// An access filter must not change the joins, or what the application
// checked would no longer be what the query reads. In this ring, a filter on c
// would make the joins start at c and pass through e if it took part in
// choosing them.
func TestAnAccessFilterNeverChangesTheJoins(t *testing.T) {
	models := Models{
		Datasets: []Dataset{
			chainDataset("a", "b"),
			chainDataset("b", "c"),
			chainDataset("c", "e"),
			chainDataset("e", "a"),
		},
		DatabaseTypes: testDatabaseTypes(),
	}

	request := Request{Measures: []string{"a.count", "c.count"}, RowLimit: 10}

	reads, err := ReadsOf(models, request)
	if err != nil {
		t.Fatalf("ReadsOf: %v", err)
	}

	request.AccessFilters = []Filter{{Field: "c.name", Operator: FilterEquals, Values: []string{"x"}}}

	built, err := BuildQuery(models, request)
	if err != nil {
		t.Fatalf("BuildQuery: %v", err)
	}

	for _, name := range built.Datasets {
		checkListsDataset(t, "ReadsOf without the filter", reads.Datasets, name)
	}

	if slices.Contains(built.Datasets, "e") {
		t.Errorf("want e left out, the filter must not lead the joins there: %v", built.Datasets)
	}

	// a and c are counted in parts of their own, and only c's part reads c.
	if strings.Count(built.SQL, "WHERE") != 1 || !strings.Contains(built.SQL, "WHERE `c`.`name` = ?") {
		t.Errorf("want the filter only in the part reading c, got\n%s", built.SQL)
	}
}

// An application's limits may mix a field and a measure in one group that
// must all match: the field's part goes in WHERE, the measure's in HAVING.
func TestAnAccessFilterGroupMayMixAFieldAndAMeasure(t *testing.T) {
	request := Request{
		Dimensions: []string{"shop_sales.channel"},
		Measures:   []string{"shop_sales.revenue"},
		AccessFilters: []Filter{{AllOf: []Filter{
			{Field: "shop_sales.channel", Operator: FilterEquals, Values: []string{"web"}},
			{Field: "shop_sales.revenue", Operator: FilterGreaterThan, Values: []string{"100"}},
		}}},
		RowLimit: 100,
	}

	results := runShopQuery(t, request)

	wantRows := []map[string]any{
		{"shop_sales.channel": "web", "shop_sales.revenue": 175.0},
	}

	checkRows(t, results, wantRows)
}

func TestReadsOfNamesTheViewOfAViewRequest(t *testing.T) {
	reads, err := ReadsOf(shopModels(), Request{Measures: []string{"shop_sales_view.revenue"}, RowLimit: 100})
	if err != nil {
		t.Fatalf("ReadsOf: %v", err)
	}

	if reads.View != "shop_sales_view" {
		t.Errorf("want the view named, got %q", reads.View)
	}
}

// A formula that uses only another dataset's measures reads only that
// dataset. It is still a request on datasets, not a view.
func TestReadsOfAFormulaUsingOnlyAnotherDataset(t *testing.T) {
	request := Request{Measures: []string{"shop_sales.floor_area_doubled"}, RowLimit: 100}

	reads, err := ReadsOf(shopModels(), request)
	if err != nil {
		t.Fatalf("ReadsOf: %v", err)
	}

	built, err := BuildQuery(shopModels(), request)
	if err != nil {
		t.Fatalf("BuildQuery: %v", err)
	}

	if reads.View != "" {
		t.Errorf("want no view, got %q", reads.View)
	}

	if !reflect.DeepEqual(reads.Datasets, built.Datasets) || !reflect.DeepEqual(reads.Datasets, []string{"shops"}) {
		t.Errorf("want shops read, as the SQL does, got %v and %v", reads.Datasets, built.Datasets)
	}
}
