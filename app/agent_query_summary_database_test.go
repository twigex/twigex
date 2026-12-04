// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"database/sql"
	"fmt"
	"math/big"
	"math/rand/v2"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/twigex/twigex/collimato"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/queryengine"
)

// These tests run query_dataset on real data through the real query engine,
// and check every figure of each summary twice: against the rows the same
// query returns, and against the database's own answer to SQL written here
// by hand. They need a MySQL or MariaDB server in TEST_MYSQL_DSN.

// databaseEngine answers queries the way the engine adapter does, from
// models given here instead of a workspace's saved files.
type databaseEngine struct {
	QueryEngine
	database *sql.DB
	models   queryengine.Models
}

func (engine *databaseEngine) Query(ctx context.Context, _ string, query model.DataQuery) (*collimato.Answer, error) {
	request, err := collimato.EngineRequest(query)
	if err != nil {
		return nil, err
	}

	builtQuery, err := queryengine.BuildQuery(engine.models, request)
	if err != nil {
		return nil, err
	}

	if !joinsOnlyCheckedDatasets(builtQuery, query) {
		return nil, errJoinsUncheckedDataset
	}

	result, err := queryengine.RunQuery(ctx, engine.database, builtQuery)
	if err != nil {
		return nil, err
	}

	answer := collimato.AnswerFor(result, queryengine.ListFields(engine.models), collimato.Labels{})

	return &answer, nil
}

func (engine *databaseEngine) Reads(_ context.Context, _ string, query model.DataQuery) (model.QueryReads, error) {
	request, err := collimato.EngineRequest(query)
	if err != nil {
		return model.QueryReads{}, err
	}

	reads, err := queryengine.ReadsOf(engine.models, request)
	if err != nil {
		return model.QueryReads{}, err
	}

	return model.QueryReads{View: reads.View, Datasets: reads.Datasets, FieldSources: reads.FieldSources}, nil
}

// FieldList is what the engine adapter lists for a workspace.
func (engine *databaseEngine) FieldList(context.Context, string) (*collimato.FieldList, error) {
	engineFieldList := queryengine.ListFields(engine.models)
	fieldList := collimato.FieldListFor(engine.models, engineFieldList, collimato.Labels{})

	return &fieldList, nil
}

const summaryConnection = "summary-connection"

func summaryModels() queryengine.Models {
	sales := queryengine.Dataset{
		Name:         "sales",
		Table:        "sales",
		ConnectionID: summaryConnection,
		Dimensions: []queryengine.Dimension{
			{Name: "id", Type: queryengine.FieldTypeNumber, SQL: "id", IsPrimaryKey: true, IsHidden: true},
			{Name: "region", Type: queryengine.FieldTypeText, SQL: "region"},
			{Name: "product", Type: queryengine.FieldTypeText, SQL: "product"},
			{Name: "sold_at", Type: queryengine.FieldTypeTime, SQL: "sold_at"},
		},
		Measures: []queryengine.Measure{
			{Name: "count", Type: queryengine.MeasureCount},
			{Name: "revenue", Type: queryengine.MeasureSum, SQL: "amount"},
			{Name: "average_sale", Type: queryengine.MeasureAverage, SQL: "amount"},
			{Name: "customers", Type: queryengine.MeasureCountDistinct, SQL: "customer_id"},
			{Name: "units", Type: queryengine.MeasureSum, SQL: "quantity"},
			{Name: "smallest_sale", Type: queryengine.MeasureMinimum, SQL: "amount"},
			{Name: "average_discount", Type: queryengine.MeasureAverage, SQL: "discount"},
		},
	}

	ledger := queryengine.Dataset{
		Name:         "ledger",
		Table:        "ledger",
		ConnectionID: summaryConnection,
		Dimensions: []queryengine.Dimension{
			{Name: "id", Type: queryengine.FieldTypeNumber, SQL: "id", IsPrimaryKey: true, IsHidden: true},
			{Name: "account", Type: queryengine.FieldTypeText, SQL: "account"},
		},
		Measures: []queryengine.Measure{
			{Name: "balance", Type: queryengine.MeasureSum, SQL: "balance"},
			{Name: "largest_entry", Type: queryengine.MeasureMaximum, SQL: "balance"},
		},
	}

	sensors := queryengine.Dataset{
		Name:         "sensors",
		Table:        "sensors",
		ConnectionID: summaryConnection,
		Dimensions: []queryengine.Dimension{
			{Name: "id", Type: queryengine.FieldTypeNumber, SQL: "id", IsPrimaryKey: true, IsHidden: true},
			{Name: "device", Type: queryengine.FieldTypeText, SQL: "device"},
			{Name: "healthy", Type: queryengine.FieldTypeYesNo, SQL: "healthy"},
			{Name: "taken_at", Type: queryengine.FieldTypeTime, SQL: "taken_at"},
		},
		Measures: []queryengine.Measure{
			{Name: "readings", Type: queryengine.MeasureCount},
			{Name: "mean", Type: queryengine.MeasureAverage, SQL: "reading"},
			{Name: "peak", Type: queryengine.MeasureMaximum, SQL: "reading"},
			{Name: "lowest", Type: queryengine.MeasureMinimum, SQL: "reading"},
			{Name: "total", Type: queryengine.MeasureSum, SQL: "reading"},
		},
	}

	tickets := queryengine.Dataset{
		Name:         "tickets",
		Table:        "tickets",
		ConnectionID: summaryConnection,
		Dimensions: []queryengine.Dimension{
			{Name: "id", Type: queryengine.FieldTypeNumber, SQL: "id", IsPrimaryKey: true, IsHidden: true},
			{Name: "subject", Type: queryengine.FieldTypeText, SQL: "subject"},
			{Name: "body", Type: queryengine.FieldTypeText, SQL: "body"},
			{Name: "status", Type: queryengine.FieldTypeText, SQL: "status"},
		},
		Measures: []queryengine.Measure{
			{Name: "count", Type: queryengine.MeasureCount},
			{Name: "hours", Type: queryengine.MeasureSum, SQL: "hours"},
		},
	}

	return queryengine.Models{
		Datasets:      []queryengine.Dataset{sales, ledger, sensors, tickets},
		DatabaseTypes: map[string]queryengine.DatabaseType{summaryConnection: queryengine.DatabaseMySQL},
	}
}

func openSummaryDatabase(t *testing.T) *sql.DB {
	t.Helper()

	link := os.Getenv("TEST_MYSQL_DSN")
	if link == "" {
		t.Skip("TEST_MYSQL_DSN is not set")
	}

	settings, err := mysql.ParseDSN(link)
	if err != nil {
		t.Fatalf("TEST_MYSQL_DSN: %v", err)
	}

	settings.MultiStatements = true
	settings.DBName = ""
	settings.Params = map[string]string{"time_zone": "'+00:00'"}

	root, err := sql.Open("mysql", settings.FormatDSN())
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	databaseName := fmt.Sprintf("agent_summary_test_%d", time.Now().UnixNano())

	_, err = root.Exec("CREATE DATABASE `" + databaseName + "` CHARACTER SET utf8mb4")
	if err != nil {
		t.Fatalf("create database: %v", err)
	}

	t.Cleanup(func() {
		_, _ = root.Exec("DROP DATABASE `" + databaseName + "`")
		root.Close()
	})

	settings.DBName = databaseName

	database, err := sql.Open("mysql", settings.FormatDSN())
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	t.Cleanup(func() { database.Close() })

	fillSummaryTables(t, database)

	return database
}

// fillSummaryTables writes data that is as unlike itself as data gets:
// refunds below zero, zero sales, missing regions and discounts, names in
// several scripts, a ledger whose sums need more digits than a float64 holds,
// and sensor readings from a trillionth to a quadrillion.
func fillSummaryTables(t *testing.T, database *sql.DB) {
	t.Helper()

	schema := `
		CREATE TABLE sales (
			id INT PRIMARY KEY, region VARCHAR(40) NULL, product VARCHAR(60) NOT NULL,
			sold_at DATETIME NOT NULL, amount DECIMAL(12,2) NOT NULL, quantity INT NOT NULL,
			customer_id INT NOT NULL, discount DECIMAL(5,2) NULL
		);
		CREATE TABLE ledger (id INT PRIMARY KEY, account VARCHAR(40) NOT NULL, balance DECIMAL(38,6) NOT NULL);
		CREATE TABLE sensors (
			id INT PRIMARY KEY, device VARCHAR(40) NOT NULL, healthy TINYINT(1) NOT NULL,
			taken_at DATETIME NOT NULL, reading DOUBLE NULL
		);
		CREATE TABLE tickets (
			id INT PRIMARY KEY, subject VARCHAR(400) NOT NULL, body TEXT NOT NULL,
			status VARCHAR(20) NOT NULL, hours DECIMAL(6,2) NOT NULL
		);`

	_, err := database.Exec(schema)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}

	random := rand.New(rand.NewPCG(7, 11))
	regions := []any{"North", "South", "East", "West", "Rīga", "東京", "São Paulo", "O'Brien's", "", nil}
	start := time.Date(2023, 1, 1, 0, 0, 0, 0, time.UTC)

	sales := [][]any{}

	for id := 1; id <= 6000; id++ {
		amount := fmt.Sprintf("%.2f", random.Float64()*9999.99)

		switch {
		case id%10 == 0:
			amount = fmt.Sprintf("-%.2f", random.Float64()*500)
		case id%97 == 0:
			amount = "0.00"
		}

		product := random.IntN(250)

		// Products from 240 on never have a discount, so their average
		// discount is empty.
		var discount any
		if id%3 != 0 && product < 240 {
			discount = fmt.Sprintf("%.2f", random.Float64()*40)
		}

		soldAt := start.Add(time.Duration(random.IntN(3*365*24)) * time.Hour)

		sales = append(sales, []any{
			id, regions[random.IntN(len(regions))], fmt.Sprintf("Product %03d", product),
			soldAt, amount, random.IntN(51), random.IntN(900) + 1, discount,
		})
	}

	insertRows(t, database, "sales", 8, sales)

	ledger := [][]any{}

	for id := 1; id <= 400; id++ {
		balance := fmt.Sprintf("%d%015d.%06d", 1+random.IntN(9), random.Int64N(1e15), random.IntN(1e6))
		if id%7 == 0 {
			balance = "-" + balance
		}

		ledger = append(ledger, []any{id, fmt.Sprintf("Account %03d", id), balance})
	}

	insertRows(t, database, "ledger", 3, ledger)

	sensors := [][]any{}
	magnitudes := []float64{1e-12, 1e-3, 1, 1e3, 1e9, 1e15}

	for id := 1; id <= 3000; id++ {
		var reading any = (random.Float64()*2 - 1) * magnitudes[random.IntN(len(magnitudes))]
		if id%11 == 0 {
			reading = nil
		}

		takenAt := start.Add(time.Duration(random.IntN(90*24*60)) * time.Minute)
		sensors = append(sensors, []any{id, fmt.Sprintf("device-%d", id%120), id%4 != 0, takenAt, reading})
	}

	insertRows(t, database, "sensors", 5, sensors)

	// Tickets with long text: a few of them are larger than many rows of
	// figures.
	tickets := [][]any{}
	pieces := []string{"Rēķins nav saņemts", "請求書が届いていません", "Payment failed 💳", "He said \"it's broken\"", "Line one\nline two"}
	statuses := []string{"open", "closed", "waiting"}

	for id := 1; id <= 75; id++ {
		subject := fmt.Sprintf("#%d %s ", id, pieces[id%len(pieces)]) + strings.Repeat(pieces[(id+1)%len(pieces)]+" ", 5+random.IntN(10))
		body := strings.Repeat(pieces[(id+2)%len(pieces)]+". ", 20+random.IntN(80))
		hours := fmt.Sprintf("%.2f", random.Float64()*40)

		tickets = append(tickets, []any{id, subject, body, statuses[id%len(statuses)], hours})
	}

	insertRows(t, database, "tickets", 5, tickets)
}

func insertRows(t *testing.T, database *sql.DB, table string, columnCount int, rows [][]any) {
	t.Helper()

	placeholders := "(" + strings.TrimSuffix(strings.Repeat("?,", columnCount), ",") + ")"

	for start := 0; start < len(rows); start += 500 {
		end := min(start+500, len(rows))
		values := []any{}
		groups := []string{}

		for _, row := range rows[start:end] {
			values = append(values, row...)
			groups = append(groups, placeholders)
		}

		_, err := database.Exec("INSERT INTO "+table+" VALUES "+strings.Join(groups, ","), values...)
		if err != nil {
			t.Fatalf("insert into %s: %v", table, err)
		}
	}
}

type summaryCase struct {
	name  string
	input string

	// totalsSQL selects, with the query's filters, one column for each
	// measure in the order measures lists them.
	totalsSQL string
	measures  []string

	// periodSQL selects each period with each measure, oldest first, when the
	// rows are one period each.
	periodSQL string
}

func TestQuerySummariesMatchTheDatabase(t *testing.T) {
	database := openSummaryDatabase(t)

	a, _, _ := collimatoToolApp(chartMaker)
	a.QueryEngine = &databaseEngine{database: database, models: summaryModels()}

	cases := []summaryCase{
		{
			name:      "region and product, cut off at 200 rows",
			input:     `{"workspace_id":"ws","measures":["sales.revenue","sales.average_sale","sales.customers"],"fields":["sales.region","sales.product"],"order_by":"sales.revenue","limit":200}`,
			totalsSQL: "SELECT SUM(amount), AVG(amount), COUNT(DISTINCT customer_id) FROM sales",
			measures:  []string{"sales.revenue", "sales.average_sale", "sales.customers"},
		},
		{
			name:      "weeks over three years",
			input:     `{"workspace_id":"ws","measures":["sales.revenue","sales.count","sales.customers","sales.average_discount"],"time_field":"sales.sold_at","time_granularity":"week","limit":200}`,
			totalsSQL: "SELECT SUM(amount), COUNT(*), COUNT(DISTINCT customer_id), AVG(discount) FROM sales",
			measures:  []string{"sales.revenue", "sales.count", "sales.customers", "sales.average_discount"},
			periodSQL: "SELECT DATE_FORMAT(sold_at - INTERVAL WEEKDAY(sold_at) DAY, '%Y-%m-%d'), SUM(amount), COUNT(*), COUNT(DISTINCT customer_id), AVG(discount) FROM sales GROUP BY 1 ORDER BY 1",
		},
		{
			name:      "filtered to half a year without two regions",
			input:     `{"workspace_id":"ws","measures":["sales.units","sales.smallest_sale"],"fields":["sales.product"],"filters":[{"field":"sales.region","operator":"notEquals","values":["North","東京"]}],"time_field":"sales.sold_at","date_range":"from 2024-01-01 to 2024-06-30","limit":200}`,
			totalsSQL: "SELECT SUM(quantity), MIN(amount) FROM sales WHERE (region IS NULL OR region NOT IN ('North', '東京')) AND sold_at >= '2024-01-01' AND sold_at < '2024-07-01'",
			measures:  []string{"sales.units", "sales.smallest_sale"},
		},
		{
			name:      "ledger sums longer than a float64",
			input:     `{"workspace_id":"ws","measures":["ledger.balance","ledger.largest_entry"],"fields":["ledger.account"],"limit":200}`,
			totalsSQL: "SELECT SUM(balance), MAX(balance) FROM ledger",
			measures:  []string{"ledger.balance", "ledger.largest_entry"},
		},
		{
			name:      "sensor readings from a trillionth to a quadrillion",
			input:     `{"workspace_id":"ws","measures":["sensors.mean","sensors.peak","sensors.lowest","sensors.readings"],"fields":["sensors.device","sensors.healthy"],"limit":200}`,
			totalsSQL: "SELECT AVG(reading), MAX(reading), MIN(reading), COUNT(*) FROM sensors",
			measures:  []string{"sensors.mean", "sensors.peak", "sensors.lowest", "sensors.readings"},
		},
		{
			name:      "days, newest first",
			input:     `{"workspace_id":"ws","measures":["sensors.total","sensors.readings"],"time_field":"sensors.taken_at","time_granularity":"day","order_by":"sensors.taken_at","order_direction":"desc"}`,
			totalsSQL: "SELECT SUM(reading), COUNT(*) FROM sensors",
			measures:  []string{"sensors.total", "sensors.readings"},
			periodSQL: "SELECT DATE_FORMAT(taken_at, '%Y-%m-%d'), SUM(reading), COUNT(*) FROM sensors GROUP BY 1 ORDER BY 1",
		},
		{
			name:      "products, some never discounted",
			input:     `{"workspace_id":"ws","measures":["sales.average_discount","sales.count"],"fields":["sales.product"],"order_by":"sales.product","order_direction":"desc","limit":200}`,
			totalsSQL: "SELECT AVG(discount), COUNT(*) FROM sales",
			measures:  []string{"sales.average_discount", "sales.count"},
		},
		{
			name:      "a few open tickets with long text",
			input:     `{"workspace_id":"ws","measures":["tickets.hours","tickets.count"],"fields":["tickets.subject","tickets.body","tickets.status"],"filters":[{"field":"tickets.status","operator":"equals","values":["open"]}]}`,
			totalsSQL: "SELECT SUM(hours), COUNT(*) FROM tickets WHERE status = 'open'",
			measures:  []string{"tickets.hours", "tickets.count"},
		},
		{
			// Filtered by a measure, the rows are the groups over 20000; no
			// query for totals asks that, so there are none.
			name:  "region and product with revenue over 20000",
			input: `{"workspace_id":"ws","measures":["sales.revenue","sales.count"],"fields":["sales.region","sales.product"],"filters":[{"field":"sales.revenue","operator":"gt","values":["20000"]}],"limit":200}`,
		},
		{
			name:  "fields only, no measures",
			input: `{"workspace_id":"ws","fields":["sales.product","sales.region"],"limit":200}`,
		},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			rowsInput := strings.TrimSuffix(test.input, "}") + `,"rows_only":true}`

			rows := runSummaryTool(t, a, rowsInput)
			summary := runSummaryTool(t, a, test.input)

			if summary["summarized"] != true {
				t.Fatalf("want a summary, got %v", summary)
			}

			rowsOutput, _ := a.queryDatasetTool().Run(context.Background(), analyst(), rowsInput)
			summaryOutput, _ := a.queryDatasetTool().Run(context.Background(), analyst(), test.input)

			if len(summaryOutput) >= len(rowsOutput) || len(rowsOutput) <= agentResultMaxBytes {
				t.Errorf("want rows over %d bytes and a shorter summary, got %d and %d", agentResultMaxBytes, len(rowsOutput), len(summaryOutput))
			}

			checkSummaryAgainstRows(t, summary, rows)
			checkTotalsAgainstSQL(t, database, summary, test)
			checkPeriodsAgainstSQL(t, database, summary, test)
		})
	}
}

// checkSummaryAgainstRows works every figure out again from the full rows,
// in plain code kept apart from the summary's own.
func checkSummaryAgainstRows(t *testing.T, summary map[string]any, result map[string]any) {
	t.Helper()

	rows := result["rows"].([]any)

	if fmt.Sprint(summary["row_count"]) != fmt.Sprint(len(rows)) || summary["maybe_more"] != result["maybe_more"] {
		t.Errorf("want %d rows (maybe more: %v), summary says %v (%v)", len(rows), result["maybe_more"], summary["row_count"], summary["maybe_more"])
	}

	firstRows := summary["first_rows"].([]any)
	for index, row := range firstRows {
		checkShownRow(t, fmt.Sprintf("first row %d", index), row.(map[string]any), rows[index].(map[string]any))
	}

	for _, columnValue := range summary["columns"].([]any) {
		column := columnValue.(map[string]any)
		key := column["key"].(string)

		values := []any{}
		empty := 0

		for _, row := range rows {
			value := row.(map[string]any)[key]
			if value == nil {
				empty++
				continue
			}

			values = append(values, value)
		}

		if fmt.Sprint(column["empty_values"]) != fmt.Sprint(empty) {
			t.Errorf("%s: want %d empty values, got %v", key, empty, column["empty_values"])
		}

		if column["kind"] == collimato.FieldKindMeasure {
			checkMeasureAgainstRows(t, column, rows, values)
			continue
		}

		distinct := map[string]bool{}
		shownInOrder := []string{}

		for _, value := range values {
			text := fmt.Sprint(value)
			if !distinct[text] {
				distinct[text] = true
				shownInOrder = append(shownInOrder, text)
			}
		}

		if fmt.Sprint(column["distinct_values"]) != fmt.Sprint(len(distinct)) {
			t.Errorf("%s: want %d distinct values, got %v", key, len(distinct), column["distinct_values"])
		}

		shown, _ := column["values"].([]any)
		for index, value := range shown {
			if !sameOrCutShort(shownInOrder[index], value) {
				t.Errorf("%s: value %d: want %s, got %v", key, index, shownInOrder[index], value)
			}
		}
	}
}

func checkMeasureAgainstRows(t *testing.T, column map[string]any, rows []any, values []any) {
	t.Helper()

	key := column["key"].(string)

	if len(values) == 0 {
		return
	}

	lowestIndex, highestIndex := -1, -1
	var lowest, highest, sum big.Rat

	for index, row := range rows {
		value := row.(map[string]any)[key]
		if value == nil {
			continue
		}

		number := readNumber(t, value)
		sum.Add(&sum, number)

		if lowestIndex < 0 || number.Cmp(&lowest) < 0 {
			lowest.Set(number)
			lowestIndex = index
		}

		if highestIndex < 0 || number.Cmp(&highest) > 0 {
			highest.Set(number)
			highestIndex = index
		}
	}

	lowestRow := rows[lowestIndex].(map[string]any)
	highestRow := rows[highestIndex].(map[string]any)

	summaryLowest := column["lowest"].(map[string]any)
	summaryHighest := column["highest"].(map[string]any)

	if fmt.Sprint(summaryLowest["value"]) != fmt.Sprint(lowestRow[key]) {
		t.Errorf("%s: want lowest %v, got %v", key, lowestRow[key], summaryLowest["value"])
	}

	if fmt.Sprint(summaryHighest["value"]) != fmt.Sprint(highestRow[key]) {
		t.Errorf("%s: want highest %v, got %v", key, highestRow[key], summaryHighest["value"])
	}

	checkShownRow(t, key+": the lowest row", summaryLowest["row"].(map[string]any), lowestRow)
	checkShownRow(t, key+": the highest row", summaryHighest["row"].(map[string]any), highestRow)

	average := new(big.Rat).Quo(&sum, big.NewRat(int64(len(values)), 1))
	summaryAverage := readNumber(t, column["average_of_rows"])

	difference := new(big.Rat).Sub(average, summaryAverage)
	if difference.Abs(difference).Cmp(big.NewRat(1, 20000)) > 0 {
		t.Errorf("%s: want an average of %s, got %v", key, average.FloatString(6), column["average_of_rows"])
	}
}

// checkShownRow checks that every value a summary shows for a row is the
// row's own, or the start of its text cut at 100 characters.
func checkShownRow(t *testing.T, what string, shown map[string]any, row map[string]any) {
	t.Helper()

	for field, value := range shown {
		if !sameOrCutShort(fmt.Sprint(row[field]), value) {
			t.Errorf("%s: %s should be %v, got %v", what, field, row[field], value)
		}
	}
}

func sameOrCutShort(full string, shown any) bool {
	shownText := fmt.Sprint(shown)
	if shownText == full {
		return true
	}

	start, wasCut := strings.CutSuffix(shownText, "…")

	return wasCut && len([]rune(start)) == agentSummaryTextMaxLength && strings.HasPrefix(full, start)
}

// checkTotalsAgainstSQL compares the totals with the database's answer to
// the same question asked directly.
func checkTotalsAgainstSQL(t *testing.T, database *sql.DB, summary map[string]any, test summaryCase) {
	t.Helper()

	// Without measures, or filtered by one, there are no totals to check.
	if test.totalsSQL == "" {
		_, hasTotals := summary["totals_all_rows"]
		if hasTotals {
			t.Errorf("want no totals, got %v", summary["totals_all_rows"])
		}

		return
	}

	want := queryOneRow(t, database, test.totalsSQL)
	totals := summary["totals_all_rows"].(map[string]any)

	for index, measure := range test.measures {
		checkSameNumber(t, "total of "+measure, want[index], totals[measure])
	}
}

// checkPeriodsAgainstSQL compares the first and last period, and the change
// between them, with the database's own grouping by period.
func checkPeriodsAgainstSQL(t *testing.T, database *sql.DB, summary map[string]any, test summaryCase) {
	t.Helper()

	if test.periodSQL == "" {
		return
	}

	periods := queryRows(t, database, test.periodSQL)
	overTime := summary["over_time"].(map[string]any)

	if fmt.Sprint(overTime["periods"]) != fmt.Sprint(len(periods)) {
		t.Errorf("want %d periods, got %v", len(periods), overTime["periods"])
	}

	first := periods[0]
	last := periods[len(periods)-1]

	summaryFirst := overTime["first"].(map[string]any)
	summaryLast := overTime["last"].(map[string]any)

	timeField := overTime["time_field"].(string)

	if !strings.HasPrefix(fmt.Sprint(summaryFirst[timeField]), *first[0]) || !strings.HasPrefix(fmt.Sprint(summaryLast[timeField]), *last[0]) {
		t.Errorf("want periods %s to %s, got %v to %v", *first[0], *last[0], summaryFirst[timeField], summaryLast[timeField])
	}

	for index, measure := range test.measures {
		checkSameNumber(t, "first period "+measure, first[index+1], summaryFirst[measure])
		checkSameNumber(t, "last period "+measure, last[index+1], summaryLast[measure])

		if first[index+1] == nil || last[index+1] == nil {
			continue
		}

		firstValue := readNumber(t, *first[index+1])
		lastValue := readNumber(t, *last[index+1])
		change := new(big.Rat).Sub(lastValue, firstValue)

		summaryChange := overTime["change"].(map[string]any)[measure]
		difference := new(big.Rat).Sub(change, readNumber(t, summaryChange))

		if difference.Abs(difference).Cmp(big.NewRat(1, 20000)) > 0 {
			t.Errorf("change in %s: want %s, got %v", measure, change.FloatString(6), summaryChange)
		}
	}
}

// checkSameNumber allows for the last digits a float64 cannot hold, and
// nothing else.
func checkSameNumber(t *testing.T, what string, want *string, got any) {
	t.Helper()

	if want == nil {
		if got != nil {
			t.Errorf("%s: want no value, got %v", what, got)
		}

		return
	}

	wantNumber := readNumber(t, *want)
	gotNumber := readNumber(t, got)

	difference := new(big.Rat).Sub(wantNumber, gotNumber)
	difference.Abs(difference)

	allowed := new(big.Rat).Abs(wantNumber)
	allowed.Mul(allowed, big.NewRat(1, 1e12))

	if difference.Cmp(allowed) > 0 {
		t.Errorf("%s: want %s, got %v", what, *want, got)
	}
}

func readNumber(t *testing.T, value any) *big.Rat {
	t.Helper()

	number, isNumber := new(big.Rat).SetString(strings.TrimSpace(fmt.Sprint(value)))
	if !isNumber {
		t.Fatalf("%v is not a number", value)
	}

	return number
}

func queryOneRow(t *testing.T, database *sql.DB, query string) []*string {
	t.Helper()

	rows := queryRows(t, database, query)
	if len(rows) != 1 {
		t.Fatalf("want one row from %s, got %d", query, len(rows))
	}

	return rows[0]
}

func queryRows(t *testing.T, database *sql.DB, query string) [][]*string {
	t.Helper()

	result, err := database.Query(query)
	if err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	defer result.Close()

	columns, _ := result.Columns()
	rows := [][]*string{}

	for result.Next() {
		texts := make([]sql.NullString, len(columns))
		targets := make([]any, len(columns))

		for index := range texts {
			targets[index] = &texts[index]
		}

		err = result.Scan(targets...)
		if err != nil {
			t.Fatalf("scan: %v", err)
		}

		row := make([]*string, len(columns))

		for index, text := range texts {
			if text.Valid {
				value := text.String
				row[index] = &value
			}
		}

		rows = append(rows, row)
	}

	return rows
}
