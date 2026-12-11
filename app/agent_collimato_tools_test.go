// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/twigex/twigex/collimato"
	"github.com/twigex/twigex/config"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/store"
)

type fakeChartStore struct {
	fakeFieldListCollimatoStore

	savedCharts     []model.NewChart
	updatedCharts   []model.Chart
	savedDashboards []model.Dashboard
}

func (f *fakeChartStore) CreateChart(chart model.NewChart) (*model.Chart, error) {
	f.savedCharts = append(f.savedCharts, chart)

	saved := model.Chart{ID: "chart-new", Name: chart.Name, ChartType: chart.ChartType, WorkspaceID: chart.WorkspaceID}

	return &saved, nil
}

func (f *fakeChartStore) CreateDashboard(dashboard model.Dashboard) (*model.Dashboard, error) {
	f.savedDashboards = append(f.savedDashboards, dashboard)

	dashboard.ID = "dashboard-new"

	return &dashboard, nil
}

type fakeChartEngine struct {
	fakeRowsEngine
}

func (*fakeChartEngine) FieldList(context.Context, string) (*collimato.FieldList, error) {
	orders := collimato.DatasetFields{
		Name:     "orders",
		Title:    "Orders",
		FolderID: "folder-sales",
		Fields: []collimato.Field{
			{Key: "orders.status", Kind: collimato.FieldKindDimension, Type: "string"},
			{Key: "orders.created_at", Kind: collimato.FieldKindDimension, Type: "time"},
			{Key: "orders.count", Kind: collimato.FieldKindMeasure, Type: "number"},
			{Key: "orders.total", Kind: collimato.FieldKindMeasure, Type: "number"},
		},
	}

	salesView := collimato.DatasetFields{
		Name:   "sales_view",
		Title:  "Sales view",
		IsView: true,
		Fields: []collimato.Field{
			{Key: "sales_view.status", Kind: collimato.FieldKindDimension, Type: "string"},
		},
	}

	return &collimato.FieldList{Datasets: []collimato.DatasetFields{orders, salesView}}, nil
}

var chartMaker = []string{
	model.CollimatoPermissions.PermissionViewCharts.Id,
	model.CollimatoPermissions.PermissionCreateCharts.Id,
	model.CollimatoPermissions.PermissionCreateDashboards.Id,
}

func collimatoToolApp(permissions []string) (*App, *fakeChartStore, *fakeChartEngine) {
	collimatoStore := &fakeChartStore{
		fakeFieldListCollimatoStore: fakeFieldListCollimatoStore{permissions: permissions},
	}

	rows := []map[string]any{{"orders.status": "paid", "orders.count": "12"}}
	engine := &fakeChartEngine{fakeRowsEngine: fakeRowsEngine{rows: rows}}

	a := &App{
		Store:       store.Store{Collimato: collimatoStore},
		QueryEngine: engine,
		ConfigStore: config.ConfigStore{
			Config: &model.ServerConfig{
				SqlSettings:  model.SqlSettings{QueryTimeout: model.NewInt(25)},
				FeatureFlags: model.FeatureFlags{KnowledgeGraph: model.NewBool(false)},
			},
		},
	}

	return a, collimatoStore, engine
}

func analyst() model.User {
	return model.User{ID: "user-a", Role: model.SystemUserRoleId}
}

func TestQueryDatasetSendsTheAgentsQuestion(t *testing.T) {
	a, _, engine := collimatoToolApp(chartMaker)

	input := `{
		"workspace_id": "ws",
		"measures": ["orders.count"],
		"fields": ["orders.status"],
		"filters": [{"field": "orders.status", "operator": "notEquals", "values": ["cancelled"]}],
		"time_field": "orders.created_at",
		"time_granularity": "month",
		"date_range": "this year",
		"order_by": "orders.count"
	}`

	output, err := a.queryDatasetTool().Run(context.Background(), analyst(), input)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !strings.Contains(output, `"orders.status":"paid"`) || !strings.Contains(output, `"row_count":1`) {
		t.Errorf("want the rows returned, got %s", output)
	}

	sent := engine.queries[0]

	if !slices.Equal(sent.Measures, []string{"orders.count"}) || !slices.Equal(sent.Dimensions, []string{"orders.status"}) {
		t.Errorf("want the measures and fields sent, got %+v", sent)
	}

	if len(sent.Filters) != 1 || sent.Filters[0].Member != "orders.status" || sent.Filters[0].Operator != "notEquals" {
		t.Errorf("want the filter sent, got %+v", sent.Filters)
	}

	time := sent.TimeDimensions[0]
	if time.Dimension != "orders.created_at" || time.Granularity != "month" || time.DateRange.StringValue != "this year" {
		t.Errorf("want the time grouping sent, got %+v", time)
	}

	if len(sent.Order) != 1 || sent.Order[0][0] != "orders.count" || sent.Order[0][1] != "desc" {
		t.Errorf("want the newest-first order sent, got %v", sent.Order)
	}

	if sent.Limit != agentQueryRowLimit {
		t.Errorf("want the default limit %d, got %d", agentQueryRowLimit, sent.Limit)
	}
}

func TestQueryDatasetKeepsTheRowLimit(t *testing.T) {
	a, _, engine := collimatoToolApp(chartMaker)

	_, err := a.queryDatasetTool().Run(context.Background(), analyst(), `{"workspace_id":"ws","measures":["orders.count"],"limit":100000}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if engine.queries[0].Limit != agentQueryRowLimitMax {
		t.Errorf("want at most %d rows asked for, got %d", agentQueryRowLimitMax, engine.queries[0].Limit)
	}
}

func TestQueryDatasetRefusesTimeOptionsWithoutATimeField(t *testing.T) {
	a, _, engine := collimatoToolApp(chartMaker)

	_, err := a.queryDatasetTool().Run(context.Background(), analyst(), `{"workspace_id":"ws","measures":["orders.count"],"date_range":"last 30 days"}`)
	if err == nil || !strings.Contains(err.Error(), "time_field") {
		t.Fatalf("want the missing time_field named, got %v", err)
	}

	if len(engine.queries) != 0 {
		t.Errorf("want nothing queried, got %d queries", len(engine.queries))
	}
}

func TestQueryDatasetNeedsAccessToTheWorkspace(t *testing.T) {
	a, _, engine := collimatoToolApp(nil)

	_, err := a.queryDatasetTool().Run(context.Background(), analyst(), `{"workspace_id":"ws","measures":["orders.count"]}`)
	if !errors.Is(err, errAgentToolNotFound) {
		t.Fatalf("want not found, got %v", err)
	}

	if len(engine.queries) != 0 {
		t.Errorf("want nothing queried, got %d queries", len(engine.queries))
	}
}

func TestQueryDatasetNeedsSomethingToCount(t *testing.T) {
	a, _, engine := collimatoToolApp(chartMaker)

	_, err := a.queryDatasetTool().Run(context.Background(), analyst(), `{"workspace_id":"ws"}`)
	if err == nil {
		t.Fatalf("want an error without measures or fields")
	}

	if len(engine.queries) != 0 {
		t.Errorf("want nothing queried, got %d queries", len(engine.queries))
	}
}

func TestCreateChartSavesWhatTheChartEditorWould(t *testing.T) {
	a, collimatoStore, engine := collimatoToolApp(chartMaker)

	input := `{"workspace_id":"ws","name":"Orders by status","chart_type":"bar","dataset":"orders","measures":["orders.count"],"fields":["orders.status"]}`

	output, err := a.createChartTool().Run(context.Background(), analyst(), input)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !strings.Contains(output, `"chart_id":"chart-new"`) {
		t.Errorf("want the new chart id, got %s", output)
	}

	if len(engine.queries) != 1 || engine.queries[0].Limit != 1 {
		t.Errorf("want the query tried once before saving, got %+v", engine.queries)
	}

	if len(collimatoStore.savedCharts) != 1 {
		t.Fatalf("want one chart saved, got %d", len(collimatoStore.savedCharts))
	}

	saved := collimatoStore.savedCharts[0]

	if saved.Name != "Orders by status" || saved.ChartType != "bar" || saved.Model != "orders" || saved.OwnerID != "user-a" {
		t.Errorf("want the chart described, got %+v", saved)
	}

	if saved.Query.Limit != model.CollimatoMaxQueryLimit || !slices.Equal(saved.Query.Dimensions, []string{"orders.status"}) {
		t.Errorf("want the editor's query limit and fields, got %+v", saved.Query)
	}
}

func TestCreateChartCannotPutTheChartOnADashboard(t *testing.T) {
	a, _, _ := collimatoToolApp(chartMaker)

	properties := a.createChartTool().Definition().InputSchema["properties"].(map[string]any)

	_, takesDashboard := properties["dashboard_id"]
	if takesDashboard {
		t.Errorf("want create_chart to only create the chart")
	}
}

func TestCreateChartRefusesQueriesTheChartCannotDraw(t *testing.T) {
	cases := map[string]string{
		"time on a bar chart":     `{"workspace_id":"ws","name":"x","chart_type":"bar","dataset":"orders","measures":["orders.count"],"time_field":"orders.created_at"}`,
		"time bar without time":   `{"workspace_id":"ws","name":"x","chart_type":"time_bar","dataset":"orders","measures":["orders.count"]}`,
		"pie with two measures":   `{"workspace_id":"ws","name":"x","chart_type":"pie","dataset":"orders","measures":["orders.count","orders.total"]}`,
		"big number without sums": `{"workspace_id":"ws","name":"x","chart_type":"big_number","dataset":"orders","fields":["orders.status"]}`,
		"unknown chart type":      `{"workspace_id":"ws","name":"x","chart_type":"radar","dataset":"orders","measures":["orders.count"]}`,
		"unknown dataset":         `{"workspace_id":"ws","name":"x","chart_type":"bar","dataset":"salaries","measures":["orders.count"]}`,
	}

	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			a, collimatoStore, engine := collimatoToolApp(chartMaker)

			_, err := a.createChartTool().Run(context.Background(), analyst(), input)
			if err == nil {
				t.Fatalf("want the chart refused")
			}

			if len(engine.queries) != 0 || len(collimatoStore.savedCharts) != 0 {
				t.Errorf("want nothing queried or saved, got %d queries and %d charts", len(engine.queries), len(collimatoStore.savedCharts))
			}
		})
	}
}

func TestCreateChartDoesNotSaveAQueryThatFails(t *testing.T) {
	a, collimatoStore, engine := collimatoToolApp(chartMaker)
	engine.err = newQueryError(queryErrorUnknownField, "orders.colour")

	input := `{"workspace_id":"ws","name":"x","chart_type":"bar","dataset":"orders","measures":["orders.count"],"fields":["orders.colour"]}`

	_, err := a.createChartTool().Run(context.Background(), analyst(), input)
	if err == nil || !strings.Contains(err.Error(), "unknown field: orders.colour") {
		t.Fatalf("want the engine's reason and the field passed on, got %v", err)
	}

	if len(collimatoStore.savedCharts) != 0 {
		t.Errorf("want nothing saved, got %d charts", len(collimatoStore.savedCharts))
	}
}

func TestCreateDashboard(t *testing.T) {
	a, collimatoStore, _ := collimatoToolApp(chartMaker)

	output, err := a.createDashboardTool().Run(context.Background(), analyst(), `{"workspace_id":"ws","title":"Sales"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	created := map[string]string{}

	err = json.Unmarshal([]byte(output), &created)
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}

	if created["dashboard_id"] != "dashboard-new" || created["title"] != "Sales" {
		t.Errorf("want the new dashboard described, got %s", output)
	}

	if len(collimatoStore.savedDashboards) != 1 || collimatoStore.savedDashboards[0].OwnerID != "user-a" {
		t.Errorf("want one dashboard saved for the user, got %+v", collimatoStore.savedDashboards)
	}
}

func TestListDatasetsSeparatesTimeFields(t *testing.T) {
	a, _, _ := collimatoToolApp(chartMaker)

	output, err := a.listDatasetsTool().Run(context.Background(), analyst(), `{"workspace_id":"ws"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !strings.Contains(output, `"fields":["orders.status"]`) || !strings.Contains(output, `"time_fields":["orders.created_at"]`) {
		t.Errorf("want time fields listed apart, got %s", output)
	}
}

func TestQueryDatasetSaysWhenTheQueryTakesTooLong(t *testing.T) {
	a, _, engine := collimatoToolApp(chartMaker)
	engine.err = newQueryError(queryErrorTimeLimit, "")

	_, err := a.queryDatasetTool().Run(context.Background(), analyst(), `{"workspace_id":"ws","measures":["orders.count"]}`)
	if err == nil || !strings.Contains(err.Error(), "took too long") {
		t.Fatalf("want the time limit explained, got %v", err)
	}
}

func TestListDatasetsGivesEachDatasetsTitleAndFolder(t *testing.T) {
	a, collimatoStore, _ := collimatoToolApp(chartMaker)

	collimatoStore.folders = []model.CollimatoFolder{
		{ID: "folder-shop", Name: "Shop"},
		{ID: "folder-sales", ParentID: "folder-shop", Name: "Sales"},
	}

	output, err := a.listDatasetsTool().Run(context.Background(), analyst(), `{"workspace_id":"ws"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !strings.Contains(output, `"title":"Orders","folder":"Shop / Sales"`) || !strings.Contains(output, `"measures":["orders.count","orders.total"]`) {
		t.Errorf("want the title, the folder and the measures, got %s", output)
	}

	output, err = a.listDatasetsTool().Run(context.Background(), analyst(), `{"workspace_id":"ws","dataset":"sales"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !strings.Contains(output, `"name":"orders"`) {
		t.Errorf("want a dataset found by its folder, got %s", output)
	}
}

// databaseListing is shaped the way GetTables returns it: the connection's id
// as Database and its database name as Name.
func databaseListing() []*model.DatabaseTable {
	zones := model.TableName{Name: "taxi_zones", Columns: []model.ColumnDetail{{Name: "location_id", Type: "int"}, {Name: "zone", Type: "varchar"}}}
	trips := model.TableName{Name: "taxi_trips", Columns: []model.ColumnDetail{{Name: "trip_id", Type: "bigint"}}}

	return []*model.DatabaseTable{{Name: "taxi", Database: "conn-1", Type: "mysql", Tables: []model.TableName{zones, trips}}}
}

func TestDatasetsAreMadeOnlyFromColumnsTheDatabaseHas(t *testing.T) {
	chosen, err := agentChosenTables(databaseListing(), "conn-1", []string{"taxi_zones"})
	if err != nil {
		t.Fatalf("agentChosenTables: %v", err)
	}

	columns, _ := chosen["taxi_zones"].([]interface{})
	if len(chosen) != 1 || len(columns) != 2 {
		t.Fatalf("want taxi_zones with its 2 columns, got %v", chosen)
	}

	first, _ := columns[0].(map[string]interface{})
	if first["name"] != "location_id" || first["type"] != "int" {
		t.Errorf("want the database's own column, got %v", first)
	}
}

func TestDatasetsFromAnUnknownTableOrConnectionAreRefused(t *testing.T) {
	_, err := agentChosenTables(databaseListing(), "conn-1", []string{"taxi_zones", "taxi_ghosts"})
	if err == nil || !strings.Contains(err.Error(), "taxi_ghosts") {
		t.Errorf("want the unknown table named, got %v", err)
	}

	_, err = agentChosenTables(databaseListing(), "conn-other", []string{"taxi_zones"})
	if !errors.Is(err, errAgentToolNotFound) {
		t.Errorf("want an unknown connection not found, got %v", err)
	}
}

func TestCreateDatasetsNeedsATable(t *testing.T) {
	a, _, _ := collimatoToolApp(chartMaker)

	_, err := a.createDatasetsFromTablesTool().Run(context.Background(), analyst(), `{"workspace_id":"ws","connection_id":"conn-1","tables":[]}`)
	if err == nil || err.Error() != "give at least one table" {
		t.Fatalf("want a table asked for, got %v", err)
	}
}

func TestDatabaseToolsNeedDataModelAccess(t *testing.T) {
	a, _, _ := collimatoToolApp(chartMaker)

	_, err := a.listDatabaseTablesTool().Run(context.Background(), analyst(), `{"workspace_id":"ws"}`)
	if !errors.Is(err, errAgentToolNotFound) {
		t.Errorf("want no access without a data model permission, got %v", err)
	}

	_, err = a.createDatasetsFromTablesTool().Run(context.Background(), analyst(), `{"workspace_id":"ws","connection_id":"conn-1","tables":["taxi_zones"]}`)
	if !errors.Is(err, errAgentToolNotFound) {
		t.Errorf("want no access without a data model permission, got %v", err)
	}
}

func TestQueryResultsShortenLongTextCells(t *testing.T) {
	long := strings.Repeat("x", agentQueryCellMaxLength+50)

	shortened := shortenQueryCell(long)
	if len([]rune(shortened)) != agentQueryCellMaxLength+1 || !strings.HasSuffix(shortened, "…") {
		t.Errorf("want the cell cut to %d characters plus …, got %d", agentQueryCellMaxLength, len([]rune(shortened)))
	}

	if shortQueryCell := shortenQueryCell("Riga"); shortQueryCell != "Riga" {
		t.Errorf("want short cells left alone, got %q", shortQueryCell)
	}
}

func (*fakeChartEngine) Reads(context.Context, string, model.DataQuery) (model.QueryReads, error) {
	return model.QueryReads{}, nil
}

func TestTheAgentFindsTwigexDataTablesByTheirProject(t *testing.T) {
	twigexTables := []twigexDataTable{
		{
			name:    "AbCd_t1",
			title:   "Campaigns",
			group:   "Marketing",
			columns: []twigexDataColumn{{name: "c1", title: "Budget", builderType: builderNumber}},
		},
		{name: "users", title: "Users", group: "People"},
	}

	listing := []*model.DatabaseTable{twigexDataListing(twigexTables)}

	connections := agentDatabaseConnections(listing, "marketing")

	if len(connections) != 1 || len(connections[0].Tables) != 1 {
		t.Fatalf("want the one Marketing table found, got %+v", connections)
	}

	found := connections[0].Tables[0]

	if found.Name != "AbCd_t1" || found.Title != "Campaigns" || found.Project != "Marketing" {
		t.Errorf("want the table with its title and project, got %+v", found)
	}

	if len(found.Columns) != 1 || found.Columns[0] != `c1 "Budget" (number)` {
		t.Errorf("want the column with its title, got %v", found.Columns)
	}
}

type fakeDatasetConnectionStore struct {
	*fakeCollimatoStore
}

func (f fakeDatasetConnectionStore) GetConnections(_ string) ([]model.Connection, error) {
	connection := model.Connection{ID: "conn-1", DisplayName: "Woodlspace", Database: "woodlspace"}

	return []model.Connection{connection}, nil
}

func (f fakeDatasetConnectionStore) GetWorkspaceFiles(_ string, _ string) ([]model.CollimatoWorkspaceFile, error) {
	routes := `{"name":"routes","sql_table":"routes","connection_id":"conn-1","measures":[{"name":"count","type":"count"}]}`
	posts := `{"name":"posts","sql_table":"posts","connection_id":"twigex","measures":[{"name":"count","type":"count"}]}`

	files := []model.CollimatoWorkspaceFile{
		{Name: "routes", FileType: model.CollimatoFileTypeDataset, BuilderModel: &routes},
		{Name: "posts", FileType: model.CollimatoFileTypeDataset, BuilderModel: &posts},
	}

	return files, nil
}

func TestDatasetsNameTheConnectionTheyRead(t *testing.T) {
	roles := memberWithPermission(model.CollimatoPermissions.PermissionEditDataModels.Id)
	a := collimatoApp(roles, &fakeGroupStore{})
	a.Store.Collimato = fakeDatasetConnectionStore{fakeCollimatoStore: roles}

	connections := a.agentDatasetConnections(regularUser(), "ws-1")

	if connections["routes"] != "Woodlspace (woodlspace)" {
		t.Errorf("want routes on Woodlspace, got %q", connections["routes"])
	}

	if connections["posts"] != "Twigex data" {
		t.Errorf("want posts on Twigex data, got %q", connections["posts"])
	}
}

func TestDatasetConnectionsAreLeftOutForThoseWhoCannotChangeModels(t *testing.T) {
	roles := memberWithPermission(model.CollimatoPermissions.PermissionViewDashboards.Id)
	a := collimatoApp(roles, &fakeGroupStore{})
	a.Store.Collimato = fakeDatasetConnectionStore{fakeCollimatoStore: roles}

	connections := a.agentDatasetConnections(regularUser(), "ws-1")

	if len(connections) != 0 {
		t.Errorf("want no connection names, got %v", connections)
	}
}

func TestListDatasetsMarksViews(t *testing.T) {
	a, _, _ := collimatoToolApp(chartMaker)

	output, err := a.listDatasetsTool().Run(context.Background(), analyst(), `{"workspace_id":"ws"}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if !strings.Contains(output, `"name":"sales_view","title":"Sales view","view":true`) {
		t.Errorf("want the view marked, got %s", output)
	}

	if strings.Contains(output, `"name":"orders","title":"Orders","view"`) {
		t.Errorf("want a dataset not marked as a view, got %s", output)
	}
}
