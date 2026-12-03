// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/twigex/twigex/collimato"
	"github.com/twigex/twigex/model"
)

// manyDatasetsEngine lists a workspace with many datasets, each with many
// fields, as a large data model has.
type manyDatasetsEngine struct {
	fakeRowsEngine
	datasets int
	fields   int
}

func (f *manyDatasetsEngine) FieldList(context.Context, string) (*collimato.FieldList, error) {
	fieldList := collimato.FieldList{}

	for datasetIndex := range f.datasets {
		name := fmt.Sprintf("orders_%02d", datasetIndex)

		dataset := collimato.DatasetFields{Name: name, Title: fmt.Sprintf("Orders %02d", datasetIndex)}

		for fieldIndex := range f.fields {
			field := collimato.Field{Key: fmt.Sprintf("%s.field_%02d", name, fieldIndex), Kind: collimato.FieldKindDimension, Type: "string"}
			dataset.Fields = append(dataset.Fields, field)
		}

		dataset.Fields = append(dataset.Fields,
			collimato.Field{Key: name + ".created_at", Kind: collimato.FieldKindDimension, Type: "time"},
			collimato.Field{Key: name + ".count", Kind: collimato.FieldKindMeasure, Type: "number"},
		)

		fieldList.Datasets = append(fieldList.Datasets, dataset)
	}

	return &fieldList, nil
}

func manyDatasetsApp(datasets int, fields int) *App {
	a, _, _ := collimatoToolApp(chartMaker)
	a.QueryEngine = &manyDatasetsEngine{datasets: datasets, fields: fields}

	return a
}

func TestListDatasetsListsNamesWhenTheFieldsWouldNotFit(t *testing.T) {
	a := manyDatasetsApp(60, 30)

	output, err := a.listDatasetsTool().Run(context.Background(), analyst(), `{"workspace_id":"ws"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	result := struct {
		About    string             `json:"about"`
		Datasets []agentDatasetName `json:"datasets"`
	}{}

	err = json.Unmarshal([]byte(output), &result)
	if err != nil {
		t.Fatalf("want the names, got %.300s", output)
	}

	want := agentDatasetName{Name: "orders_07", Title: "Orders 07", Fields: 30, TimeFields: 1, Measures: 1}

	if len(result.Datasets) != 60 || result.Datasets[7] != want {
		t.Errorf("want 60 datasets with their field counts, got %d, the eighth %+v", len(result.Datasets), result.Datasets[7])
	}

	if !strings.Contains(result.About, "dataset set to a name") {
		t.Errorf("want the agent told how to see fields, got %q", result.About)
	}

	if len(output) > agentResultMaxBytes {
		t.Errorf("want the names to fit, got %d bytes", len(output))
	}
}

func TestListDatasetsWithANameListsItsFieldsHoweverMany(t *testing.T) {
	a := manyDatasetsApp(60, 400)

	output, err := a.listDatasetsTool().Run(context.Background(), analyst(), `{"workspace_id":"ws","dataset":"Orders 07"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	datasets := []agentDataset{}

	err = json.Unmarshal([]byte(output), &datasets)
	if err != nil || len(datasets) != 1 {
		t.Fatalf("want only Orders 07, got %.300s", output)
	}

	if datasets[0].Name != "orders_07" || len(datasets[0].Fields) != 400 || len(datasets[0].Measures) != 1 {
		t.Errorf("want all its fields, got %d fields", len(datasets[0].Fields))
	}
}

func TestASmallWorkspaceListsEveryDatasetWithItsFields(t *testing.T) {
	a := manyDatasetsApp(3, 5)

	output, err := a.listDatasetsTool().Run(context.Background(), analyst(), `{"workspace_id":"ws"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	datasets := []agentDataset{}

	err = json.Unmarshal([]byte(output), &datasets)
	if err != nil || len(datasets) != 3 || len(datasets[2].Fields) != 5 {
		t.Errorf("want 3 datasets with their fields, got %.300s", output)
	}
}

func wideTables(count int, columns int) []*model.DatabaseTable {
	tables := []model.TableName{}

	for tableIndex := range count {
		table := model.TableName{Name: fmt.Sprintf("sales_%02d", tableIndex)}

		for columnIndex := range columns {
			table.Columns = append(table.Columns, model.ColumnDetail{Name: fmt.Sprintf("column_%03d", columnIndex), Type: "varchar"})
		}

		tables = append(tables, table)
	}

	tables = append(tables, model.TableName{Name: "customers", Columns: []model.ColumnDetail{{Name: "id", Type: "int"}}})

	return []*model.DatabaseTable{{Name: "shop", Database: "conn-1", Type: "mysql", Tables: tables}}
}

func TestTableColumnsStopAfterFourHundredInAll(t *testing.T) {
	connections := agentDatabaseConnections(wideTables(20, 150), "sales")

	tables := connections[0].Tables
	shown := 0

	for _, table := range tables {
		shown += len(table.Columns)
	}

	if len(tables) != 20 || shown != agentShownColumnLimit {
		t.Fatalf("want 20 tables and 400 columns, got %d tables and %d columns", len(tables), shown)
	}

	if len(tables[1].Columns) != 150 || tables[1].MoreColumns {
		t.Errorf("want the second table whole, got %d columns", len(tables[1].Columns))
	}

	if len(tables[2].Columns) != 100 || !tables[2].MoreColumns {
		t.Errorf("want the third table cut at 100 columns and marked, got %d (%v)", len(tables[2].Columns), tables[2].MoreColumns)
	}

	if len(tables[3].Columns) != 0 || !tables[3].MoreColumns {
		t.Errorf("want later tables marked as having columns left out, got %d (%v)", len(tables[3].Columns), tables[3].MoreColumns)
	}
}

func TestTablesWithoutASearchAreListedByNameOnly(t *testing.T) {
	connections := agentDatabaseConnections(wideTables(20, 150), "")

	for _, table := range connections[0].Tables {
		if len(table.Columns) != 0 || table.MoreColumns {
			t.Fatalf("want names only, got %+v", table)
		}
	}

	if len(connections[0].Tables) != 21 {
		t.Errorf("want all 21 tables, got %d", len(connections[0].Tables))
	}
}

func (*manyDatasetsEngine) Reads(context.Context, string, model.DataQuery) (model.QueryReads, error) {
	return model.QueryReads{}, nil
}
