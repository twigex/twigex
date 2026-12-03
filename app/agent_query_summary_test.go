// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/twigex/twigex/collimato"
	"github.com/twigex/twigex/model"
)

// fakeAnswerEngine answers the query the agent asked with rows, and the
// totals query, which has no fields to group by, with totals.
type fakeAnswerEngine struct {
	QueryEngine
	columns   []collimato.AnswerColumn
	rows      []map[string]any
	totals    map[string]any
	totalsErr error
	queries   []model.DataQuery
}

func (f *fakeAnswerEngine) Query(_ context.Context, _ string, query model.DataQuery) (*collimato.Answer, error) {
	f.queries = append(f.queries, query)

	isTotals := len(query.Dimensions) == 0 && !hasDateStep(query)

	if isTotals {
		if f.totalsErr != nil {
			return nil, f.totalsErr
		}

		return &collimato.Answer{Columns: f.columns, Rows: []map[string]any{f.totals}}, nil
	}

	return &collimato.Answer{Columns: f.columns, Rows: f.rows}, nil
}

// FieldList lists the answer's columns as one dataset, so a filter can be
// told to be on a field or on a measure.
func (f *fakeAnswerEngine) FieldList(context.Context, string) (*collimato.FieldList, error) {
	dataset := collimato.DatasetFields{Name: "fake"}

	for _, column := range f.columns {
		field := collimato.Field{Key: column.Key, Kind: column.Kind, Type: column.Type}
		dataset.Fields = append(dataset.Fields, field)
	}

	return &collimato.FieldList{Datasets: []collimato.DatasetFields{dataset}}, nil
}

func hasDateStep(query model.DataQuery) bool {
	for _, timeDimension := range query.TimeDimensions {
		if timeDimension.Granularity != "" {
			return true
		}
	}

	return false
}

func fieldColumn(key string, fieldType string) collimato.AnswerColumn {
	return collimato.AnswerColumn{Key: key, Title: key, Kind: collimato.FieldKindDimension, Type: fieldType}
}

func dateColumn(key string, step string) collimato.AnswerColumn {
	return collimato.AnswerColumn{Key: key, Title: key, Kind: collimato.FieldKindDimension, Type: "time", DateStep: step}
}

func measureColumn(key string) collimato.AnswerColumn {
	return collimato.AnswerColumn{Key: key, Title: key, Kind: collimato.FieldKindMeasure, Type: "number"}
}

func summaryApp(engine *fakeAnswerEngine) *App {
	a, _, _ := collimatoToolApp(chartMaker)
	a.QueryEngine = engine

	return a
}

// runSummaryTool runs query_dataset and reads its answer with numbers kept
// as written, so a test sees "0.15" and not a float64 near it.
func runSummaryTool(t *testing.T, a *App, input string) map[string]any {
	t.Helper()

	output, err := a.queryDatasetTool().Run(context.Background(), analyst(), input)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	decoder := json.NewDecoder(bytes.NewReader([]byte(output)))
	decoder.UseNumber()

	result := map[string]any{}

	err = decoder.Decode(&result)
	if err != nil {
		t.Fatalf("decode %s: %v", output, err)
	}

	return result
}

func summaryColumn(t *testing.T, result map[string]any, key string) map[string]any {
	t.Helper()

	columns, _ := result["columns"].([]any)

	for _, column := range columns {
		columnMap := column.(map[string]any)
		if columnMap["key"] == key {
			return columnMap
		}
	}

	t.Fatalf("no column %s in %v", key, result["columns"])

	return nil
}

func numberText(value any) string {
	return fmt.Sprint(value)
}

func regionMonthRows(count int) []map[string]any {
	regions := []string{"North", "South", "East", "West"}
	rows := []map[string]any{}

	for index := range count {
		row := map[string]any{
			"orders.region": regions[index%len(regions)],
			"orders.month":  fmt.Sprintf("2025-%02d-01T00:00:00.000", index%12+1),
			"orders.count":  float64(100 + index),
			"orders.total":  float64(1000 + index*10),
		}

		rows = append(rows, row)
	}

	return rows
}

func TestASmallResultComesBackAsRows(t *testing.T) {
	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("orders.region", "string"), measureColumn("orders.count")},
		rows:    regionMonthRows(30),
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["orders.count"],"fields":["orders.region"]}`)

	rows, _ := result["rows"].([]any)
	if len(rows) != 30 || result["summarized"] != nil {
		t.Errorf("want 30 rows and no summary, got %v", result)
	}

	if len(engine.queries) != 1 {
		t.Errorf("want no totals query for rows, got %d queries", len(engine.queries))
	}
}

func TestRowsOnlyReturnsEveryRow(t *testing.T) {
	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("orders.region", "string"), measureColumn("orders.count")},
		rows:    regionMonthRows(150),
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["orders.count"],"fields":["orders.region"],"rows_only":true,"limit":200}`)

	rows, _ := result["rows"].([]any)
	if len(rows) != 150 {
		t.Errorf("want all 150 rows, got %d", len(rows))
	}
}

func TestALargeResultIsSummarizedWithTheRowsItCameFrom(t *testing.T) {
	rows := []map[string]any{}

	for index := range 300 {
		rows = append(rows, map[string]any{"orders.region": fmt.Sprintf("Region %03d", index), "orders.total": float64(500)})
	}

	rows[17]["orders.total"] = float64(-250.5)
	rows[31]["orders.total"] = float64(9000)

	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("orders.region", "string"), measureColumn("orders.total")},
		rows:    rows,
		totals:  map[string]any{"orders.total": float64(157749.5)},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["orders.total"],"fields":["orders.region"]}`)

	if result["summarized"] != true || numberText(result["row_count"]) != "300" {
		t.Fatalf("want a summary of 300 rows, got %v", result)
	}

	total := summaryColumn(t, result, "orders.total")
	lowest := total["lowest"].(map[string]any)
	highest := total["highest"].(map[string]any)

	if numberText(lowest["value"]) != "-250.5" || lowest["row"].(map[string]any)["orders.region"] != "Region 017" {
		t.Errorf("want the lowest row, Region 017 at -250.5, got %v", lowest)
	}

	if numberText(highest["value"]) != "9000" || highest["row"].(map[string]any)["orders.region"] != "Region 031" {
		t.Errorf("want the highest row, Region 031 at 9000, got %v", highest)
	}

	// (298 * 500 - 250.5 + 9000) / 300 = 157749.5 / 300 = 525.83166…
	if numberText(total["average_of_rows"]) != "525.8317" {
		t.Errorf("want the exact average rounded to 525.8317, got %v", total["average_of_rows"])
	}

	totals := result["totals_all_rows"].(map[string]any)
	if numberText(totals["orders.total"]) != "157749.5" {
		t.Errorf("want the database's total, got %v", totals)
	}

	region := summaryColumn(t, result, "orders.region")
	values, _ := region["values"].([]any)

	if numberText(region["distinct_values"]) != "300" || len(values) != 10 || region["more_values"] != true {
		t.Errorf("want 300 distinct regions, 10 of them shown, got %v", region)
	}

	topRows := result["top_rows"].(map[string]any)["rows"].([]any)
	if topRows[0].(map[string]any)["orders.region"] != "Region 031" {
		t.Errorf("want the top row first, got %v", topRows[0])
	}

	bottomRows := result["bottom_rows"].(map[string]any)["rows"].([]any)
	if bottomRows[0].(map[string]any)["orders.region"] != "Region 017" {
		t.Errorf("want the bottom row first, got %v", bottomRows[0])
	}

	firstRows, _ := result["first_rows"].([]any)
	if len(firstRows) != 5 || firstRows[0].(map[string]any)["orders.region"] != "Region 000" {
		t.Errorf("want the first 5 rows in query order, got %v", firstRows)
	}
}

func TestTheTotalsQueryKeepsTheFiltersAndDateRangeButNotTheGrouping(t *testing.T) {
	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("orders.region", "string"), dateColumn("orders.month", "month"), measureColumn("orders.count")},
		rows:    regionMonthRows(200),
		totals:  map[string]any{"orders.count": float64(1)},
	}

	input := `{
		"workspace_id": "ws",
		"measures": ["orders.count"],
		"fields": ["orders.region"],
		"filters": [{"field": "orders.region", "operator": "notEquals", "values": ["West"]}],
		"time_field": "orders.month",
		"time_granularity": "month",
		"date_range": "last year",
		"order_by": "orders.count"
	}`

	runSummaryTool(t, summaryApp(engine), input)

	if len(engine.queries) != 2 {
		t.Fatalf("want the query and the totals query, got %d", len(engine.queries))
	}

	totalsQuery := engine.queries[1]

	if len(totalsQuery.Dimensions) != 0 || len(totalsQuery.Order) != 0 {
		t.Errorf("want no grouping and no order, got %+v", totalsQuery)
	}

	if !reflect.DeepEqual(totalsQuery.Filters, engine.queries[0].Filters) {
		t.Errorf("want the same filters, got %+v", totalsQuery.Filters)
	}

	wantDate := model.QueryTimeDimension{Dimension: "orders.month", DateRange: model.QueryDateRange{StringValue: "last year"}}
	if len(totalsQuery.TimeDimensions) != 1 || !reflect.DeepEqual(totalsQuery.TimeDimensions[0], wantDate) {
		t.Errorf("want the date range kept as a filter only, got %+v", totalsQuery.TimeDimensions)
	}
}

func TestADateGroupingWithoutARangeIsLeftOutOfTheTotals(t *testing.T) {
	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{dateColumn("orders.month", "month"), measureColumn("orders.count")},
		rows:    regionMonthRows(200),
		totals:  map[string]any{"orders.count": float64(1)},
	}

	runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["orders.count"],"time_field":"orders.month","time_granularity":"month"}`)

	if len(engine.queries[1].TimeDimensions) != 0 {
		t.Errorf("want no date filter when the query had no range, got %+v", engine.queries[1].TimeDimensions)
	}
}

func TestEmptyValuesAreCountedAndNeverTheLowest(t *testing.T) {
	rows := regionMonthRows(200)
	rows[0]["orders.total"] = nil
	rows[1]["orders.total"] = nil
	rows[2]["orders.region"] = nil
	rows[3]["orders.total"] = float64(0)

	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("orders.region", "string"), measureColumn("orders.total")},
		rows:    rows,
		totals:  map[string]any{"orders.total": nil},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["orders.total"],"fields":["orders.region"]}`)

	total := summaryColumn(t, result, "orders.total")
	if numberText(total["empty_values"]) != "2" {
		t.Errorf("want 2 empty totals, got %v", total["empty_values"])
	}

	lowest := total["lowest"].(map[string]any)
	if numberText(lowest["value"]) != "0" {
		t.Errorf("want 0 as the lowest, not an empty value, got %v", lowest)
	}

	region := summaryColumn(t, result, "orders.region")
	if numberText(region["empty_values"]) != "1" || numberText(region["distinct_values"]) != "4" {
		t.Errorf("want 1 empty region and 4 distinct ones, got %v", region)
	}

	bottomRows := result["bottom_rows"].(map[string]any)["rows"].([]any)
	if len(bottomRows) != 5 || bottomRows[0].(map[string]any)["orders.total"] == nil {
		t.Errorf("want rows without a value left out of the bottom rows, got %v", bottomRows)
	}
}

func TestNumbersTooLongForAFloatAreComparedExactly(t *testing.T) {
	rows := []map[string]any{}

	for index := range 200 {
		rows = append(rows, map[string]any{
			"ledger.account": fmt.Sprintf("A%03d", index),
			"ledger.balance": fmt.Sprintf("9007199254740993.%03d", index),
		})
	}

	// One digit more than a float64 holds tells these two apart.
	rows[5]["ledger.balance"] = "12345678901234567890.01"
	rows[9]["ledger.balance"] = "12345678901234567890.02"

	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("ledger.account", "string"), measureColumn("ledger.balance")},
		rows:    rows,
		totals:  map[string]any{"ledger.balance": "24691357802469135780.03"},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["ledger.balance"],"fields":["ledger.account"]}`)

	balance := summaryColumn(t, result, "ledger.balance")
	highest := balance["highest"].(map[string]any)

	if highest["value"] != "12345678901234567890.02" || highest["row"].(map[string]any)["ledger.account"] != "A009" {
		t.Errorf("want A009 as the highest, written exactly, got %v", highest)
	}

	lowest := balance["lowest"].(map[string]any)
	if lowest["value"] != "9007199254740993.000" {
		t.Errorf("want the lowest written exactly, got %v", lowest)
	}

	totals := result["totals_all_rows"].(map[string]any)
	if totals["ledger.balance"] != "24691357802469135780.03" {
		t.Errorf("want the total written exactly, got %v", totals)
	}
}

func TestDecimalsAreAddedAsTheyAreShown(t *testing.T) {
	rows := []map[string]any{}

	for index := range 400 {
		value := 0.1
		if index%2 == 1 {
			value = 0.2
		}

		rows = append(rows, map[string]any{"items.code": fmt.Sprint(index), "items.price": value})
	}

	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("items.code", "string"), measureColumn("items.price")},
		rows:    rows,
		totals:  map[string]any{"items.price": float64(60)},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["items.price"],"fields":["items.code"]}`)

	price := summaryColumn(t, result, "items.price")
	if numberText(price["average_of_rows"]) != "0.15" {
		t.Errorf("want 0.15 exactly, got %v", price["average_of_rows"])
	}
}

func TestTiesKeepTheOrderTheQueryReturned(t *testing.T) {
	rows := []map[string]any{}

	for index := range 300 {
		rows = append(rows, map[string]any{"team.name": fmt.Sprintf("Team %03d", index), "team.score": float64(7)})
	}

	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("team.name", "string"), measureColumn("team.score")},
		rows:    rows,
		totals:  map[string]any{"team.score": float64(2100)},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["team.score"],"fields":["team.name"]}`)

	score := summaryColumn(t, result, "team.score")
	lowest := score["lowest"].(map[string]any)["row"].(map[string]any)
	highest := score["highest"].(map[string]any)["row"].(map[string]any)

	if lowest["team.name"] != "Team 000" || highest["team.name"] != "Team 000" {
		t.Errorf("want the first of equal rows, got lowest %v and highest %v", lowest, highest)
	}

	topRows := result["top_rows"].(map[string]any)["rows"].([]any)
	if topRows[4].(map[string]any)["team.name"] != "Team 004" {
		t.Errorf("want equal rows in query order, got %v", topRows)
	}
}

func TestOverTimeComparesTheFirstAndLastPeriodInTimeOrder(t *testing.T) {
	rows := []map[string]any{}

	firstDay := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	// Newest first, as order_by on the date would return them.
	for index := 120; index >= 1; index-- {
		day := firstDay.AddDate(0, 0, index-1).Format("2006-01-02T15:04:05.000")
		rows = append(rows, map[string]any{"sales.day": day, "sales.revenue": float64(index * 10), "sales.refunds": float64(5)})
	}

	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{dateColumn("sales.day", "day"), measureColumn("sales.revenue"), measureColumn("sales.refunds")},
		rows:    rows,
		totals:  map[string]any{"sales.revenue": float64(72600), "sales.refunds": float64(600)},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["sales.revenue","sales.refunds"],"time_field":"sales.day","time_granularity":"day"}`)

	overTime := result["over_time"].(map[string]any)
	first := overTime["first"].(map[string]any)
	last := overTime["last"].(map[string]any)

	if first["sales.day"] != "2026-01-01T00:00:00.000" || last["sales.day"] != "2026-04-30T00:00:00.000" {
		t.Errorf("want the earliest and latest day, got %v and %v", first["sales.day"], last["sales.day"])
	}

	change := overTime["change"].(map[string]any)
	percent := overTime["change_percent"].(map[string]any)

	// The first day has 10 and the last 1200: a rise of 1190, which is 11900% of 10.
	if numberText(change["sales.revenue"]) != "1190" || numberText(percent["sales.revenue"]) != "11900" {
		t.Errorf("want +1190 and +11900%%, got %v and %v", change["sales.revenue"], percent["sales.revenue"])
	}

	if numberText(change["sales.refunds"]) != "0" || numberText(percent["sales.refunds"]) != "0" {
		t.Errorf("want no change in refunds, got %v and %v", change["sales.refunds"], percent["sales.refunds"])
	}

	day := summaryColumn(t, result, "sales.day")
	if day["earliest"] != "2026-01-01T00:00:00.000" || day["latest"] != "2026-04-30T00:00:00.000" {
		t.Errorf("want the date range, got %v to %v", day["earliest"], day["latest"])
	}
}

func TestAChangeFromZeroOrBelowZeroIsWorkedOutCarefully(t *testing.T) {
	rows := []map[string]any{}

	for index := range 240 {
		month := fmt.Sprintf("%d-%02d-01T00:00:00.000", 2006+index/12, index%12+1)
		rows = append(rows, map[string]any{"pnl.month": month, "pnl.profit": float64(10), "pnl.signups": float64(3)})
	}

	rows[0]["pnl.profit"] = float64(-200)
	rows[239]["pnl.profit"] = float64(100)
	rows[0]["pnl.signups"] = float64(0)

	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{dateColumn("pnl.month", "month"), measureColumn("pnl.profit"), measureColumn("pnl.signups")},
		rows:    rows,
		totals:  map[string]any{"pnl.profit": float64(230), "pnl.signups": float64(102)},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["pnl.profit","pnl.signups"],"time_field":"pnl.month","time_granularity":"month"}`)

	overTime := result["over_time"].(map[string]any)
	change := overTime["change"].(map[string]any)
	percent := overTime["change_percent"].(map[string]any)

	// From -200 to 100 is a rise of 300, which is 150% of 200.
	if numberText(change["pnl.profit"]) != "300" || numberText(percent["pnl.profit"]) != "150" {
		t.Errorf("want +300 and +150%%, got %v and %v", change["pnl.profit"], percent["pnl.profit"])
	}

	if numberText(change["pnl.signups"]) != "3" {
		t.Errorf("want +3 signups, got %v", change["pnl.signups"])
	}

	_, hasPercent := percent["pnl.signups"]
	if hasPercent {
		t.Errorf("want no percentage for a change from zero, got %v", percent["pnl.signups"])
	}
}

func TestOverTimeIsLeftOutWhenRowsAreAlsoGroupedByAField(t *testing.T) {
	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("orders.region", "string"), dateColumn("orders.month", "month"), measureColumn("orders.count")},
		rows:    regionMonthRows(200),
		totals:  map[string]any{"orders.count": float64(1)},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["orders.count"],"fields":["orders.region"],"time_field":"orders.month","time_granularity":"month"}`)

	if result["summarized"] != true {
		t.Fatalf("want a summary, got %v", result)
	}

	_, hasOverTime := result["over_time"]
	if hasOverTime {
		t.Errorf("want no over_time when one period has several rows, got %v", result["over_time"])
	}
}

func TestTopRowsFollowTheOrderByMeasure(t *testing.T) {
	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("orders.region", "string"), measureColumn("orders.count"), measureColumn("orders.total")},
		rows:    regionMonthRows(200),
		totals:  map[string]any{"orders.count": float64(1), "orders.total": float64(1)},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["orders.count","orders.total"],"fields":["orders.region"],"order_by":"orders.total"}`)

	top := result["top_rows"].(map[string]any)
	if top["by"] != "orders.total" {
		t.Errorf("want the top rows ranked by order_by, got %v", top["by"])
	}
}

func TestAResultWithoutMeasuresListsItsValues(t *testing.T) {
	rows := []map[string]any{}

	for index := range 300 {
		rows = append(rows, map[string]any{"people.city": fmt.Sprintf("Rīga %d — 東京", index%15), "people.active": index%3 == 0})
	}

	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("people.city", "string"), fieldColumn("people.active", "boolean")},
		rows:    rows,
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","fields":["people.city","people.active"]}`)

	if len(engine.queries) != 1 {
		t.Errorf("want no totals query without measures, got %d queries", len(engine.queries))
	}

	_, hasTop := result["top_rows"]
	if hasTop {
		t.Error("want no top rows without a measure")
	}

	city := summaryColumn(t, result, "people.city")
	if numberText(city["distinct_values"]) != "15" || !strings.Contains(fmt.Sprint(city["values"]), "Rīga 0 — 東京") {
		t.Errorf("want 15 cities written as they are, got %v", city)
	}

	active := summaryColumn(t, result, "people.active")
	if numberText(active["distinct_values"]) != "2" {
		t.Errorf("want true and false, got %v", active)
	}
}

func TestADateMeasureGetsItsEarliestAndLatest(t *testing.T) {
	rows := []map[string]any{}

	for index := range 300 {
		rows = append(rows, map[string]any{
			"customers.name":       fmt.Sprintf("Customer %d", index),
			"customers.last_order": fmt.Sprintf("2026-%02d-%02dT10:00:00.000", index%12+1, index%27+1),
		})
	}

	lastOrder := collimato.AnswerColumn{Key: "customers.last_order", Kind: collimato.FieldKindMeasure, Type: "time"}

	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("customers.name", "string"), lastOrder},
		rows:    rows,
		totals:  map[string]any{"customers.last_order": "2026-12-27T10:00:00.000"},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["customers.last_order"],"fields":["customers.name"]}`)

	column := summaryColumn(t, result, "customers.last_order")
	if column["earliest"] != "2026-01-01T10:00:00.000" || column["latest"] != "2026-12-27T10:00:00.000" {
		t.Errorf("want the earliest and latest date, got %v and %v", column["earliest"], column["latest"])
	}

	_, hasAverage := column["average_of_rows"]
	if hasAverage {
		t.Error("want no average of dates")
	}
}

func TestASummaryWithoutTotalsStillComesBackWhenTheTotalsQueryFails(t *testing.T) {
	engine := &fakeAnswerEngine{
		columns:   []collimato.AnswerColumn{fieldColumn("orders.region", "string"), measureColumn("orders.count")},
		rows:      regionMonthRows(200),
		totalsErr: errors.New("connection lost"),
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["orders.count"],"fields":["orders.region"]}`)

	if result["summarized"] != true {
		t.Fatalf("want a summary, got %v", result)
	}

	_, hasTotals := result["totals_all_rows"]
	if hasTotals {
		t.Errorf("want no totals when the database could not give them, got %v", result["totals_all_rows"])
	}
}

func TestAResultWithoutColumnsComesBackAsRows(t *testing.T) {
	engine := &fakeAnswerEngine{rows: regionMonthRows(50)}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["orders.count"],"fields":["orders.region"]}`)

	rows, _ := result["rows"].([]any)
	if len(rows) != 50 {
		t.Errorf("want the rows when there are no columns to summarize by, got %v", result)
	}
}

func TestVeryLargeAndVerySmallNumbersAreWrittenExactly(t *testing.T) {
	rows := []map[string]any{}

	for index := range 400 {
		rows = append(rows, map[string]any{"physics.name": fmt.Sprint(index), "physics.value": float64(1)})
	}

	rows[3]["physics.value"] = 1e300
	rows[4]["physics.value"] = -1e-300

	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("physics.name", "string"), measureColumn("physics.value")},
		rows:    rows,
		totals:  map[string]any{"physics.value": 1e300},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["physics.value"],"fields":["physics.name"]}`)

	value := summaryColumn(t, result, "physics.value")

	if numberText(value["highest"].(map[string]any)["value"]) != "1e+300" {
		t.Errorf("want 1e+300 as the highest, got %v", value["highest"])
	}

	if numberText(value["lowest"].(map[string]any)["value"]) != "-1e-300" {
		t.Errorf("want -1e-300 as the lowest, got %v", value["lowest"])
	}

	average := numberText(value["average_of_rows"])
	if !strings.HasPrefix(average, "25000000000000000000") || strings.Contains(average, "e") {
		t.Errorf("want the average written out in full, got %v", average)
	}
}

func TestAColumnWithOnlyEmptyValuesSaysItHasNone(t *testing.T) {
	rows := []map[string]any{}

	for index := range 400 {
		rows = append(rows, map[string]any{"orders.region": nil, "orders.code": fmt.Sprint(index)})
	}

	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("orders.region", "string"), fieldColumn("orders.code", "string")},
		rows:    rows,
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","fields":["orders.region","orders.code"]}`)

	region := summaryColumn(t, result, "orders.region")
	if numberText(region["distinct_values"]) != "0" || numberText(region["empty_values"]) != "400" {
		t.Errorf("want 0 distinct values and 400 empty ones written out, got %v", region)
	}
}

func TestADateRangeFromAndToIsSentAsAStartAndAnEnd(t *testing.T) {
	fromTo := agentDateRange(" From 2025-01-01 to 2025-03-31 ")
	if !fromTo.IsArray || !reflect.DeepEqual(fromTo.ArrayValue, []string{"2025-01-01", "2025-03-31"}) {
		t.Errorf("want a start and an end, got %+v", fromTo)
	}

	withTimes := agentDateRange("from 2025-01-01T00:00:00Z to 2025-03-31T23:59:59Z")
	if !reflect.DeepEqual(withTimes.ArrayValue, []string{"2025-01-01T00:00:00Z", "2025-03-31T23:59:59Z"}) {
		t.Errorf("want the dates kept as written, got %+v", withTimes)
	}

	named := agentDateRange("last 30 days")
	if named.IsArray || named.StringValue != "last 30 days" {
		t.Errorf("want a named range kept, got %+v", named)
	}

	unfinished := agentDateRange("from 2025-01-01")
	if unfinished.IsArray || unfinished.StringValue != "from 2025-01-01" {
		t.Errorf("want a range without an end left for the engine to refuse, got %+v", unfinished)
	}
}

func TestManyShortRowsComeBackAsRows(t *testing.T) {
	rows := []map[string]any{}

	for index := range 120 {
		rows = append(rows, map[string]any{"s.m": fmt.Sprint(index%12 + 1), "s.n": float64(index)})
	}

	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("s.m", "string"), measureColumn("s.n")},
		rows:    rows,
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["s.n"],"fields":["s.m"],"limit":200}`)

	listed, _ := result["rows"].([]any)
	if len(listed) != 120 {
		t.Errorf("want 120 short rows listed, as they fit, got %v", result)
	}
}

func TestRowsComeBackWhenTheyAreShorterThanTheirSummary(t *testing.T) {
	rows := []map[string]any{}

	// A few numbers so long that a summary, which repeats some of them,
	// is longer than the rows themselves.
	for index := range 4 {
		rows = append(rows, map[string]any{"vault.name": fmt.Sprint(index), "vault.total": fmt.Sprintf("%d%s", index+1, strings.Repeat("7", 3000))})
	}

	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("vault.name", "string"), measureColumn("vault.total")},
		rows:    rows,
		totals:  map[string]any{"vault.total": "1"},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["vault.total"],"fields":["vault.name"]}`)

	listed, _ := result["rows"].([]any)
	if len(listed) != 4 {
		t.Errorf("want the 4 rows rather than a longer summary, got %d rows", len(listed))
	}
}

func TestAFewWideRowsWithLongTextAreSummarized(t *testing.T) {
	rows := []map[string]any{}

	for index := range 12 {
		rows = append(rows, map[string]any{
			"tickets.subject": fmt.Sprintf("Ticket %02d: ", index) + strings.Repeat("ā", 300),
			"tickets.body":    strings.Repeat(fmt.Sprintf("line %d of a very long message. ", index), 40),
			"tickets.ledger":  "123456789012345678901234567890123456789012345678901234567890123456789012345678901234567890123456789012345",
			"tickets.count":   float64(index + 1),
		})
	}

	ledger := collimato.AnswerColumn{Key: "tickets.ledger", Kind: collimato.FieldKindDimension, Type: "number"}

	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("tickets.subject", "string"), fieldColumn("tickets.body", "string"), ledger, measureColumn("tickets.count")},
		rows:    rows,
		totals:  map[string]any{"tickets.count": float64(78)},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["tickets.count"],"fields":["tickets.subject","tickets.body","tickets.ledger"]}`)

	if result["summarized"] != true {
		t.Fatalf("want 12 rows of long text summarized, got %d keys", len(result))
	}

	subject := summaryColumn(t, result, "tickets.subject")
	firstSubject := subject["values"].([]any)[0].(string)

	if len([]rune(firstSubject)) != agentSummaryTextMaxLength+1 || !strings.HasPrefix(firstSubject, "Ticket 00: āāā") || !strings.HasSuffix(firstSubject, "…") {
		t.Errorf("want the subject cut to 100 characters and marked, got %q", firstSubject)
	}

	if numberText(subject["distinct_values"]) != "12" {
		t.Errorf("want distinct values counted on the whole text, got %v", subject["distinct_values"])
	}

	highest := summaryColumn(t, result, "tickets.count")["highest"].(map[string]any)
	highestRow := highest["row"].(map[string]any)

	if !strings.HasSuffix(highestRow["tickets.body"].(string), "…") || !strings.HasPrefix(highestRow["tickets.body"].(string), "line 11 of") {
		t.Errorf("want the highest row's body cut short, got %q", highestRow["tickets.body"])
	}

	if highestRow["tickets.ledger"] != rows[0]["tickets.ledger"] {
		t.Errorf("want a long number kept whole, got %v", highestRow["tickets.ledger"])
	}

	topRow := result["top_rows"].(map[string]any)["rows"].([]any)[0].(map[string]any)
	if len(topRow) != 4 || numberText(topRow["tickets.count"]) != "12" {
		t.Errorf("want the top row with its fields and the measure it is ranked by, got %v", topRow)
	}
}

func TestTheLowestAndHighestRowsNameOnlyTheirGroupingFields(t *testing.T) {
	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("orders.region", "string"), fieldColumn("orders.month", "string"), measureColumn("orders.count"), measureColumn("orders.total")},
		rows:    regionMonthRows(200),
		totals:  map[string]any{"orders.count": float64(1), "orders.total": float64(1)},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["orders.count","orders.total"],"fields":["orders.region","orders.month"]}`)

	highest := summaryColumn(t, result, "orders.count")["highest"].(map[string]any)["row"].(map[string]any)

	if len(highest) != 2 || highest["orders.region"] == nil || highest["orders.month"] == nil {
		t.Errorf("want only region and month, got %v", highest)
	}
}

func TestAFilterOnAMeasureLeavesTheTotalsOut(t *testing.T) {
	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("orders.region", "string"), fieldColumn("orders.month", "string"), measureColumn("orders.total")},
		rows:    regionMonthRows(200),
		totals:  map[string]any{"orders.total": float64(1)},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["orders.total"],"fields":["orders.region","orders.month"],"filters":[{"field":"orders.total","operator":"gt","values":["1500"]}]}`)

	if result["summarized"] != true {
		t.Fatalf("want a summary, got %v", result)
	}

	_, hasTotals := result["totals_all_rows"]
	if hasTotals || len(engine.queries) != 1 {
		t.Errorf("want no totals query for a filter on a measure, got %v after %d queries", result["totals_all_rows"], len(engine.queries))
	}
}

func TestAFilterOnAFieldKeepsTheTotals(t *testing.T) {
	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("orders.region", "string"), fieldColumn("orders.month", "string"), measureColumn("orders.total")},
		rows:    regionMonthRows(200),
		totals:  map[string]any{"orders.total": float64(1)},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["orders.total"],"fields":["orders.region","orders.month"],"filters":[{"field":"orders.region","operator":"equals","values":["North"]}]}`)

	_, hasTotals := result["totals_all_rows"]
	if !hasTotals {
		t.Errorf("want totals for a filter on a field, got %v", result)
	}
}

func TestACutOffSummarySaysWhatItsFiguresCover(t *testing.T) {
	engine := &fakeAnswerEngine{
		columns: []collimato.AnswerColumn{fieldColumn("orders.region", "string"), fieldColumn("orders.month", "string"), measureColumn("orders.total")},
		rows:    regionMonthRows(200),
		totals:  map[string]any{"orders.total": float64(1)},
	}

	result := runSummaryTool(t, summaryApp(engine), `{"workspace_id":"ws","measures":["orders.total"],"fields":["orders.region","orders.month"],"limit":200}`)

	about := result["about"].(string)
	if result["maybe_more"] != true || !strings.Contains(about, "only totals_all_rows counts them") {
		t.Errorf("want the cut-off explained, got %v: %q", result["maybe_more"], about)
	}
}

func (*fakeAnswerEngine) Reads(context.Context, string, model.DataQuery) (model.QueryReads, error) {
	return model.QueryReads{}, nil
}
