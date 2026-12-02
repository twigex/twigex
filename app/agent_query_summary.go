// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/twigex/twigex/collimato"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/tlog"
)

// A tool result longer than this many bytes, about 2,000 tokens, is
// summarized instead of listed, unless the agent asks for the whole list. It
// is a size and not a number of rows, because a few rows with long text can
// be larger than many rows of figures.
const agentResultMaxBytes = 8000

// Text in a summary is cut to this many characters. Figures never are.
const agentSummaryTextMaxLength = 100

const (
	agentSummaryShownValues = 10
	agentSummaryEdgeRows    = 5
	agentSummaryFirstRows   = 5
	agentSummaryDecimals    = 4
)

const agentSummaryAbout = "%d rows, described instead of listed; every figure comes from all of them. " +
	"totals_all_rows is the database's total for every row the query matches. average_of_rows is the plain average of the rows' values. " +
	"Text longer than 100 characters is cut and ends with …. " +
	"For exact rows, query again with filters, order_by and a smaller limit, or with rows_only true."

const agentSummaryMaybeMore = "The query may match more rows than these, which hit the limit; " +
	"only totals_all_rows counts them, and every other figure is of these rows."

// agentQuerySummary describes a result the way a person would skim it: what
// it is grouped by, each measure's lowest and highest row, the totals for
// everything the query matches, and the first, top and bottom rows. All of it
// is worked out from the rows, so the agent reads exact figures without
// reading every row.
type agentQuerySummary struct {
	RowCount      int                    `json:"row_count"`
	MaybeMore     bool                   `json:"maybe_more"`
	Summarized    bool                   `json:"summarized"`
	About         string                 `json:"about"`
	Columns       []agentSummaryColumn   `json:"columns"`
	TotalsAllRows map[string]any         `json:"totals_all_rows,omitempty"`
	OverTime      *agentSummaryOverTime  `json:"over_time,omitempty"`
	TopRows       *agentSummaryEdgeGroup `json:"top_rows,omitempty"`
	BottomRows    *agentSummaryEdgeGroup `json:"bottom_rows,omitempty"`
	FirstRows     []map[string]any       `json:"first_rows"`
}

type agentSummaryColumn struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
	Type  string `json:"type"`
	Step  string `json:"step,omitempty"`

	EmptyValues int `json:"empty_values"`

	// For fields the rows are grouped by.
	DistinctValues *int  `json:"distinct_values,omitempty"`
	Values         []any `json:"values,omitempty"`
	MoreValues     bool  `json:"more_values,omitempty"`

	// For time fields, and for measures.
	Earliest any `json:"earliest,omitempty"`
	Latest   any `json:"latest,omitempty"`

	// For measures.
	Lowest        *agentSummaryRowValue `json:"lowest,omitempty"`
	Highest       *agentSummaryRowValue `json:"highest,omitempty"`
	AverageOfRows json.Number           `json:"average_of_rows,omitempty"`
}

// agentSummaryRowValue is a value together with the fields of the row it is
// in, so "highest 612" also says which region and month.
type agentSummaryRowValue struct {
	Value any            `json:"value"`
	Row   map[string]any `json:"row"`
}

type agentSummaryOverTime struct {
	TimeField     string                 `json:"time_field"`
	Step          string                 `json:"step"`
	Periods       int                    `json:"periods"`
	First         map[string]any         `json:"first"`
	Last          map[string]any         `json:"last"`
	Change        map[string]json.Number `json:"change,omitempty"`
	ChangePercent map[string]json.Number `json:"change_percent,omitempty"`
}

type agentSummaryEdgeGroup struct {
	By   string           `json:"by"`
	Rows []map[string]any `json:"rows"`
}

func needsAgentSummary(listBytes int, wholeListAsked bool) bool {
	return !wholeListAsked && listBytes > agentResultMaxBytes
}

func (a *App) summarizeAgentQuery(ctx context.Context, user model.User, workspaceID string, query model.DataQuery, answer *collimato.Answer, maybeMore bool) agentQuerySummary {
	rowCount := len(answer.Rows)

	about := fmt.Sprintf(agentSummaryAbout, rowCount)
	if maybeMore {
		about += " " + agentSummaryMaybeMore
	}

	summary := agentQuerySummary{
		RowCount:   rowCount,
		MaybeMore:  maybeMore,
		Summarized: true,
		About:      about,
		Columns:    []agentSummaryColumn{},
		FirstRows:  firstSummaryRows(answer),
	}

	for _, column := range answer.Columns {
		summary.Columns = append(summary.Columns, summarizeColumn(column, answer))
	}

	summary.TotalsAllRows = a.agentQueryTotals(ctx, user, workspaceID, query, answer.Columns)
	summary.OverTime = summarizeOverTime(answer)

	edgeMeasure := summaryEdgeMeasure(query, answer.Columns)
	if edgeMeasure != "" {
		summary.TopRows = edgeRows(answer, edgeMeasure, true)
		summary.BottomRows = edgeRows(answer, edgeMeasure, false)
	}

	return summary
}

func summarizeColumn(column collimato.AnswerColumn, answer *collimato.Answer) agentSummaryColumn {
	summary := agentSummaryColumn{
		Key:   column.Key,
		Title: column.Title,
		Kind:  column.Kind,
		Type:  column.Type,
		Step:  column.DateStep,
	}

	values := []any{}

	for _, row := range answer.Rows {
		value := row[column.Key]

		if value == nil {
			summary.EmptyValues++
			continue
		}

		values = append(values, value)
	}

	if column.Kind == collimato.FieldKindMeasure {
		summarizeMeasure(&summary, column, answer)
		return summary
	}

	distinct := distinctValues(values)
	distinctCount := len(distinct)
	summary.DistinctValues = &distinctCount

	// The earliest and latest say more about dates than a list of them.
	if column.Type == "time" {
		summary.Earliest, summary.Latest = earliestAndLatest(values)
		return summary
	}

	shown := distinct

	if len(distinct) > agentSummaryShownValues {
		shown = distinct[:agentSummaryShownValues]
		summary.MoreValues = true
	}

	summary.Values = []any{}

	for _, value := range shown {
		summary.Values = append(summary.Values, shortenSummaryValue(column, value))
	}

	return summary
}

// summarizeMeasure finds the lowest and highest row and the average of the
// rows. Numbers too long for a float64 arrive as text, so every number is
// compared and added as an exact fraction.
func summarizeMeasure(summary *agentSummaryColumn, column collimato.AnswerColumn, answer *collimato.Answer) {
	rows := answer.Rows

	if column.Type != "number" {
		values := []any{}

		for _, row := range rows {
			if row[column.Key] != nil {
				values = append(values, row[column.Key])
			}
		}

		summary.Earliest, summary.Latest = earliestAndLatest(values)

		return
	}

	var lowestRow, highestRow map[string]any
	var lowest, highest *big.Rat

	sum := new(big.Rat)
	counted := 0

	for _, row := range rows {
		number, isNumber := exactNumber(row[column.Key])
		if !isNumber {
			continue
		}

		sum.Add(sum, number)
		counted++

		if lowest == nil || number.Cmp(lowest) < 0 {
			lowest = number
			lowestRow = row
		}

		if highest == nil || number.Cmp(highest) > 0 {
			highest = number
			highestRow = row
		}
	}

	if counted == 0 {
		return
	}

	summary.Lowest = &agentSummaryRowValue{Value: lowestRow[column.Key], Row: summaryRow(lowestRow, answer.Columns, nil)}
	summary.Highest = &agentSummaryRowValue{Value: highestRow[column.Key], Row: summaryRow(highestRow, answer.Columns, nil)}

	average := new(big.Rat).Quo(sum, big.NewRat(int64(counted), 1))
	summary.AverageOfRows = decimalNumber(average)
}

// summaryRow is a row as a summary shows it: the fields it is grouped by,
// with long text cut short, and only the measures named.
func summaryRow(row map[string]any, columns []collimato.AnswerColumn, measures []string) map[string]any {
	shown := map[string]any{}

	for _, column := range columns {
		value := row[column.Key]

		if column.Kind != collimato.FieldKindMeasure {
			shown[column.Key] = shortenSummaryValue(column, value)
			continue
		}

		if slices.Contains(measures, column.Key) {
			shown[column.Key] = value
		}
	}

	return shown
}

// shortenSummaryValue cuts long text. A number the engine sent as text
// because it is too long for a float64 is a figure, and is never cut.
func shortenSummaryValue(column collimato.AnswerColumn, value any) any {
	text, isText := value.(string)
	if !isText || column.Type != "string" {
		return value
	}

	return shortenSummaryText(text)
}

func measureKeys(columns []collimato.AnswerColumn) []string {
	keys := []string{}

	for _, column := range columns {
		if column.Kind == collimato.FieldKindMeasure {
			keys = append(keys, column.Key)
		}
	}

	return keys
}

// agentQueryTotals asks the database for the same measures without the
// grouping, which gives the true total even for averages and distinct counts
// and for rows past the limit. Adding up the rows would get those wrong.
func (a *App) agentQueryTotals(ctx context.Context, user model.User, workspaceID string, query model.DataQuery, columns []collimato.AnswerColumn) map[string]any {
	if len(query.Measures) == 0 {
		return nil
	}

	if a.filtersOnMeasures(ctx, user, workspaceID, query.Filters) {
		return nil
	}

	// The data rules add their filters to the query they check, so the
	// totals get their own list.
	totalsQuery := model.DataQuery{
		Measures:       query.Measures,
		Dimensions:     []string{},
		Filters:        slices.Clone(query.Filters),
		TimeDimensions: []model.QueryTimeDimension{},
		Order:          [][]string{},
		Limit:          1,
	}

	// A date field without a step only filters, so the date range still
	// applies without grouping by it.
	for _, timeDimension := range query.TimeDimensions {
		if timeDimension.DateRange.StringValue == "" && !timeDimension.DateRange.IsArray {
			continue
		}

		filterOnly := model.QueryTimeDimension{
			Dimension: timeDimension.Dimension,
			DateRange: timeDimension.DateRange,
		}

		totalsQuery.TimeDimensions = append(totalsQuery.TimeDimensions, filterOnly)
	}

	answer, appErr := a.queryData(ctx, user, workspaceID, totalsQuery)
	if appErr != nil {
		tlog.Infow("Failed to get the totals for an agent query summary", "workspace_id", workspaceID, "error", appErr.ID)
		return nil
	}

	if len(answer.Rows) != 1 {
		return nil
	}

	totals := map[string]any{}

	for _, column := range columns {
		if column.Kind != collimato.FieldKindMeasure {
			continue
		}

		totals[column.Key] = answer.Rows[0][column.Key]
	}

	return totals
}

// filtersOnMeasures says whether the query filters on a measure. Grouped, such
// a filter keeps only some groups, such as regions with revenue over 1000;
// without the grouping it would test the grand total instead, so no query for
// totals asks the same question.
func (a *App) filtersOnMeasures(ctx context.Context, user model.User, workspaceID string, filters []model.QueryFilter) bool {
	if len(filters) == 0 {
		return false
	}

	// Without the field list the kind of a filtered field is unknown, so
	// there are no totals rather than perhaps wrong ones.
	fieldList, appErr := a.GetWorkspaceFieldList(ctx, user, workspaceID)
	if appErr != nil {
		return true
	}

	measures := map[string]bool{}

	for _, dataset := range fieldList.Datasets {
		for _, field := range dataset.Fields {
			if field.Kind == collimato.FieldKindMeasure {
				measures[field.Key] = true
			}
		}
	}

	return anyFilterOn(filters, measures)
}

func anyFilterOn(filters []model.QueryFilter, fields map[string]bool) bool {
	for _, filter := range filters {
		if fields[filter.Member] {
			return true
		}

		if anyFilterOn(filter.And, fields) || anyFilterOn(filter.Or, fields) {
			return true
		}
	}

	return false
}

// summarizeOverTime compares the first and last period, when the rows are
// grouped by a date and by nothing else, so each row is one period.
func summarizeOverTime(answer *collimato.Answer) *agentSummaryOverTime {
	timeColumn := ""
	step := ""
	measures := []string{}

	for _, column := range answer.Columns {
		if column.Kind == collimato.FieldKindMeasure {
			if column.Type == "number" {
				measures = append(measures, column.Key)
			}

			continue
		}

		if column.Type != "time" || column.DateStep == "" || timeColumn != "" {
			return nil
		}

		timeColumn = column.Key
		step = column.DateStep
	}

	if timeColumn == "" || len(measures) == 0 {
		return nil
	}

	periodRows := []map[string]any{}

	for _, row := range answer.Rows {
		if row[timeColumn] != nil {
			periodRows = append(periodRows, row)
		}
	}

	if len(periodRows) < 2 {
		return nil
	}

	slices.SortStableFunc(periodRows, func(first map[string]any, second map[string]any) int {
		return strings.Compare(fmt.Sprint(first[timeColumn]), fmt.Sprint(second[timeColumn]))
	})

	firstRow := periodRows[0]
	lastRow := periodRows[len(periodRows)-1]

	overTime := &agentSummaryOverTime{
		TimeField:     timeColumn,
		Step:          step,
		First:         firstRow,
		Last:          lastRow,
		Change:        map[string]json.Number{},
		ChangePercent: map[string]json.Number{},
		Periods:       len(periodRows),
	}

	for _, measure := range measures {
		firstValue, firstIsNumber := exactNumber(firstRow[measure])
		lastValue, lastIsNumber := exactNumber(lastRow[measure])

		if !firstIsNumber || !lastIsNumber {
			continue
		}

		change := new(big.Rat).Sub(lastValue, firstValue)
		overTime.Change[measure] = decimalNumber(change)

		// A change from zero has no percentage.
		if firstValue.Sign() == 0 {
			continue
		}

		percent := new(big.Rat).Quo(change, new(big.Rat).Abs(firstValue))
		percent.Mul(percent, big.NewRat(100, 1))
		overTime.ChangePercent[measure] = decimalNumber(percent)
	}

	return overTime
}

// summaryEdgeMeasure is the measure the top and bottom rows are ranked by:
// the one the query is ordered by, else the first.
func summaryEdgeMeasure(query model.DataQuery, columns []collimato.AnswerColumn) string {
	numberMeasures := []string{}

	for _, column := range columns {
		if column.Kind == collimato.FieldKindMeasure && column.Type == "number" {
			numberMeasures = append(numberMeasures, column.Key)
		}
	}

	if len(numberMeasures) == 0 {
		return ""
	}

	for _, order := range query.Order {
		if len(order) > 0 && slices.Contains(numberMeasures, order[0]) {
			return order[0]
		}
	}

	return numberMeasures[0]
}

// edgeRows are the rows with the highest or the lowest value. Rows without a
// value are left out, and ties keep the order the query returned them in.
func edgeRows(answer *collimato.Answer, measure string, highestFirst bool) *agentSummaryEdgeGroup {
	ranked := []map[string]any{}

	for _, row := range answer.Rows {
		_, isNumber := exactNumber(row[measure])
		if isNumber {
			ranked = append(ranked, row)
		}
	}

	slices.SortStableFunc(ranked, func(first map[string]any, second map[string]any) int {
		firstValue, _ := exactNumber(first[measure])
		secondValue, _ := exactNumber(second[measure])

		if highestFirst {
			return secondValue.Cmp(firstValue)
		}

		return firstValue.Cmp(secondValue)
	})

	if len(ranked) > agentSummaryEdgeRows {
		ranked = ranked[:agentSummaryEdgeRows]
	}

	shown := []map[string]any{}

	for _, row := range ranked {
		shown = append(shown, summaryRow(row, answer.Columns, []string{measure}))
	}

	return &agentSummaryEdgeGroup{By: measure, Rows: shown}
}

func firstSummaryRows(answer *collimato.Answer) []map[string]any {
	rows := answer.Rows

	if len(rows) > agentSummaryFirstRows {
		rows = rows[:agentSummaryFirstRows]
	}

	measures := measureKeys(answer.Columns)
	shown := []map[string]any{}

	for _, row := range rows {
		shown = append(shown, summaryRow(row, answer.Columns, measures))
	}

	return shown
}

// exactNumber reads a value as an exact fraction. The engine sends numbers as
// float64, or as text when a float64 would lose digits. A float64 is read
// from its shortest decimal text, so 0.1 counts as one tenth, as it is shown.
func exactNumber(value any) (*big.Rat, bool) {
	switch typed := value.(type) {
	case float64:
		text := strconv.FormatFloat(typed, 'g', -1, 64)
		number, isNumber := new(big.Rat).SetString(text)

		return number, isNumber

	case string:
		number, isNumber := new(big.Rat).SetString(strings.TrimSpace(typed))

		return number, isNumber
	}

	return nil, false
}

// decimalNumber writes a fraction rounded to a few decimals, without
// trailing zeros, as a JSON number.
func decimalNumber(number *big.Rat) json.Number {
	text := number.FloatString(agentSummaryDecimals)

	if strings.Contains(text, ".") {
		text = strings.TrimRight(text, "0")
		text = strings.TrimSuffix(text, ".")
	}

	if text == "-0" {
		text = "0"
	}

	return json.Number(text)
}

// earliestAndLatest compares dates as the engine writes them, which sorts in
// time order as text.
func earliestAndLatest(values []any) (any, any) {
	var earliest, latest any

	for _, value := range values {
		text := fmt.Sprint(value)

		if earliest == nil || text < fmt.Sprint(earliest) {
			earliest = value
		}

		if latest == nil || text > fmt.Sprint(latest) {
			latest = value
		}
	}

	return earliest, latest
}

// distinctValues keeps each value once, in the order the rows have them.
func distinctValues(values []any) []any {
	seen := map[string]bool{}
	distinct := []any{}

	for _, value := range values {
		key := fmt.Sprintf("%T:%v", value, value)

		if seen[key] {
			continue
		}

		seen[key] = true
		distinct = append(distinct, value)
	}

	return distinct
}
