// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package queryengine

import (
	"slices"
	"testing"
)

func restrictedModels(datasets ...Dataset) Models {
	return Models{
		Datasets:      datasets,
		DatabaseTypes: testDatabaseTypes(),
		Restricted: map[string]AllowedTables{
			"connection-1": {
				"orders": {"id", "ordered_at", "country", "amount", "store_id"},
				"stores": {"id", "name"},
			},
		},
	}
}

func allowedOrders() Dataset {
	orders := ordersDataset()

	orders.Measures = []Measure{
		{Name: "count", Type: MeasureCount},
		{Name: "revenue", Type: MeasureSum, SQL: "amount"},
		{Name: "average", Type: MeasureFormula, SQL: "({revenue} / {count}) * 100"},
	}

	return orders
}

func allowedStores() Dataset {
	stores := storesDataset()

	stores.Dimensions = stores.Dimensions[:2]

	return stores
}

func restrictedErrors(t *testing.T, models Models, datasetName string) []ModelError {
	t.Helper()

	list := ListFields(models)

	return findDataset(t, list, datasetName).Errors
}

func restrictedCodes(modelErrors []ModelError) []string {
	codes := make([]string, 0, len(modelErrors))

	for _, modelError := range modelErrors {
		codes = append(codes, string(modelError.Code)+" "+modelError.Field)
	}

	slices.Sort(codes)

	return codes
}

func TestARestrictedDatasetWithinWhatIsAllowedWorks(t *testing.T) {
	models := restrictedModels(allowedOrders(), allowedStores())

	if modelErrors := restrictedErrors(t, models, "orders"); len(modelErrors) > 0 {
		t.Fatalf("want no errors, got %v", modelErrors)
	}

	request := Request{Measures: []string{"orders.average"}, Dimensions: []string{"stores.name"}, RowLimit: 10}

	if _, err := BuildQuery(models, request); err != nil {
		t.Errorf("BuildQuery: %v", err)
	}
}

func TestARestrictedDatasetCannotReadMoreThanAllowed(t *testing.T) {
	orders := allowedOrders()
	orders.Dimensions = append(orders.Dimensions,
		Dimension{Name: "secret", Type: FieldTypeText, SQL: "password"},
		Dimension{Name: "lowered", Type: FieldTypeText, SQL: "LOWER(country)"},
		Dimension{Name: "subquery", Type: FieldTypeText, SQL: "{DATASET}.country"},
	)
	orders.Measures = append(orders.Measures,
		Measure{Name: "profit", Type: MeasureSum, SQL: "amount - cost"},
		Measure{Name: "costs", Type: MeasureSum, SQL: "cost"},
		Measure{Name: "raw", Type: MeasureFormula, SQL: "SUM({DATASET}.cost)"},
		Measure{Name: "function", Type: MeasureFormula, SQL: "COALESCE({revenue}, 0)"},
	)
	orders.Joins = []Join{
		{OtherDataset: "stores", Relationship: ManyToOne, CustomCondition: "{DATASET}.store_id = {stores}.id"},
	}

	got := restrictedCodes(restrictedErrors(t, restrictedModels(orders, allowedStores()), "orders"))

	want := []string{
		"column_not_allowed costs",
		"column_not_allowed secret",
		"sql_not_allowed function",
		"sql_not_allowed lowered",
		"sql_not_allowed profit",
		"sql_not_allowed raw",
		"sql_not_allowed stores",
		"sql_not_allowed subquery",
	}

	if !slices.Equal(got, want) {
		t.Errorf("want\n%v\ngot\n%v", want, got)
	}

	request := Request{Measures: []string{"orders.count"}, RowLimit: 10}

	_, err := BuildQuery(restrictedModels(orders, allowedStores()), request)
	checkRequestError(t, err, ErrorDatasetHasErrors)
}

func TestARestrictedDatasetReadsOnlyListedTables(t *testing.T) {
	users := Dataset{
		Name: "users", Table: "users", ConnectionID: "connection-1",
		Dimensions: []Dimension{{Name: "id", Type: FieldTypeText, SQL: "id"}},
	}

	got := restrictedCodes(restrictedErrors(t, restrictedModels(users), "users"))

	if !slices.Equal(got, []string{"table_not_allowed users"}) {
		t.Errorf("want the table refused, got %v", got)
	}
}

func TestARestrictedJoinUsesOnlyAllowedColumnsOnBothSides(t *testing.T) {
	orders := allowedOrders()
	orders.Joins = []Join{{OtherDataset: "stores", Relationship: ManyToOne, Column: "store_id", OtherColumn: "is_open"}}

	got := restrictedCodes(restrictedErrors(t, restrictedModels(orders, allowedStores()), "orders"))

	if !slices.Equal(got, []string{"column_not_allowed stores"}) {
		t.Errorf("want the join's other column refused, got %v", got)
	}
}

func TestAConnectionThatIsNotRestrictedKeepsItsSQL(t *testing.T) {
	orders := ordersDataset()
	orders.ConnectionID = "connection-2"

	models := restrictedModels(orders, storesDataset())

	if modelErrors := restrictedErrors(t, models, "orders"); len(modelErrors) > 0 {
		t.Errorf("want SQL allowed on another connection, got %v", modelErrors)
	}
}

func TestOnlyArithmeticFormulasAreAllowed(t *testing.T) {
	cases := map[string]bool{
		"{revenue} / {count}":            true,
		"({orders.revenue} - 10.5) * 2":  true,
		"{revenue}":                      true,
		"{DATASET}.amount":               false,
		"SUM({revenue})":                 false,
		"{revenue} / NULLIF({count}, 0)": false,
		"{revenue}; DROP TABLE orders":   false,
		"'text'":                         false,
	}

	for formula, want := range cases {
		if got := isArithmeticFormula(formula); got != want {
			t.Errorf("%q: want %v, got %v", formula, want, got)
		}
	}
}
