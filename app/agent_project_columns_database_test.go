// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/twigex/twigex/model"
)

// A Sales project made with the agent's own tools on a fresh database: two
// tables linked to each other, a select and a number, and tasks that set
// them. It needs a MySQL or MariaDB server in TEST_MYSQL_DSN.
func TestAnAgentMakesLinkedTablesWithCustomColumns(t *testing.T) {
	database := openMigratedDatabase(t)
	a := realTaskApp(t, database)
	ctx := context.Background()

	admin := createRealUser(t, a, "boss", model.SystemAdminRoleId)

	project := runAgentTool(t, a.createProjectTool(), admin, `{"name":"Sales"}`)
	projectID := project["project_id"].(string)

	deals := runAgentTool(t, a.createTableTool(), admin, fmt.Sprintf(`{"project_id":%q,"name":"Deals"}`, projectID))
	dealsID := fmt.Sprint(deals["table_id"])

	clients := runAgentTool(t, a.createTableTool(), admin, fmt.Sprintf(`{"project_id":%q,"name":"Clients"}`, projectID))
	clientsID := fmt.Sprint(clients["table_id"])

	runAgentTool(t, a.addColumnTool(), admin, fmt.Sprintf(
		`{"project_id":%q,"table_id":%q,"name":"Client","type":"link","link_table_id":%q,"link_both_ways":true,"name_in_linked_table":"Deals"}`,
		projectID, dealsID, clientsID))

	stage := runAgentTool(t, a.addColumnTool(), admin, fmt.Sprintf(
		`{"project_id":%q,"table_id":%q,"name":"Stage","type":"select","options":["Lead","Won"]}`, projectID, dealsID))

	value := runAgentTool(t, a.addColumnTool(), admin, fmt.Sprintf(
		`{"project_id":%q,"table_id":%q,"name":"Value","type":"decimal"}`, projectID, dealsID))

	acme := runAgentTool(t, a.createTaskTool(), admin, fmt.Sprintf(`{"project_id":%q,"table_id":%q,"name":"Acme"}`, projectID, clientsID))
	acmeTask, _ := acme["task"].(map[string]any)
	acmeID := fmt.Sprint(acmeTask["id"])

	deal := runAgentTool(t, a.createTaskTool(), admin, fmt.Sprintf(
		`{"project_id":%q,"table_id":%q,"name":"Big order","columns":{"Client":[%q],"stage":"Won","Value":5000}}`,
		projectID, dealsID, acmeID))
	dealTask, _ := deal["task"].(map[string]any)
	dealID := fmt.Sprint(dealTask["id"])

	var dealsTable string
	if err := database.QueryRow("SELECT name FROM workspace_tables WHERE id = ?", dealsID).Scan(&dealsTable); err != nil {
		t.Fatal(err)
	}

	stageKey := fmt.Sprint(stage["key"])
	valueKey := fmt.Sprint(value["key"])

	var stageOption, savedValue string
	err := database.QueryRow("SELECT COALESCE(`"+stageKey+"`, ''), COALESCE(`"+valueKey+"`, '') FROM `"+dealsTable+"` WHERE id = ?", dealID).Scan(&stageOption, &savedValue)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasPrefix(savedValue, "5000") {
		t.Errorf("want the value 5000 saved, got %q", savedValue)
	}

	columnsOutput, err := a.listColumnsTool().Run(ctx, admin, fmt.Sprintf(`{"project_id":%q,"table_id":%q}`, projectID, dealsID))
	if err != nil {
		t.Fatalf("list_columns: %v", err)
	}

	var columns []agentColumn
	if err := json.Unmarshal([]byte(columnsOutput), &columns); err != nil {
		t.Fatal(err)
	}

	byTitle := make(map[string]agentColumn)
	for _, column := range columns {
		byTitle[column.Title] = column
	}

	if byTitle["Client"].Type != "link" || byTitle["Client"].LinkedTableID != clientsID {
		t.Errorf("want Client a link to Clients, got %+v", byTitle["Client"])
	}

	stageOptions := byTitle["Stage"].Options
	if byTitle["Stage"].Type != "select" || !slices.Contains(stageOptions, "Lead") || !slices.Contains(stageOptions, "Won") {
		t.Errorf("want Stage a select with Lead and Won, got %+v", byTitle["Stage"])
	}

	if byTitle["Value"].Type != "decimal" {
		t.Errorf("want Value a decimal, got %+v", byTitle["Value"])
	}

	var wonName string
	if err := database.QueryRow("SELECT name FROM `"+linkedTableName(t, a, dealsID, stageKey)+"` WHERE id = ?", stageOption).Scan(&wonName); err != nil || wonName != "Won" {
		t.Errorf("want the deal's stage Won, got %q (%v)", wonName, err)
	}

	var links int
	err = database.QueryRow("SELECT COUNT(*) FROM `"+linkedTableName(t, a, dealsID, byTitle["Client"].Key)+"` WHERE table_item_id = ? AND parent_table_item_id = ?", dealID, acmeID).Scan(&links)
	if err != nil || links != 1 {
		t.Errorf("want the deal linked to Acme, got %d (%v)", links, err)
	}

	runAgentTool(t, a.updateTaskTool(), admin, fmt.Sprintf(
		`{"project_id":%q,"table_id":%q,"task_id":%q,"columns":{"Stage":"Lost"}}`, projectID, dealsID, dealID))

	if err := database.QueryRow("SELECT `"+stageKey+"` FROM `"+dealsTable+"` WHERE id = ?", dealID).Scan(&stageOption); err != nil {
		t.Fatal(err)
	}

	var lostName string
	if err := database.QueryRow("SELECT name FROM `"+linkedTableName(t, a, dealsID, stageKey)+"` WHERE id = ?", stageOption).Scan(&lostName); err != nil || lostName != "Lost" {
		t.Errorf("want a missing option added and chosen, got %q (%v)", lostName, err)
	}

	_, err = a.updateTaskTool().Run(ctx, admin, fmt.Sprintf(
		`{"project_id":%q,"table_id":%q,"task_id":%q,"columns":{"name":"Renamed"}}`, projectID, dealsID, dealID))
	if err == nil || !strings.Contains(err.Error(), "built-in") {
		t.Errorf("want a built-in column refused here, got %v", err)
	}

	_, err = a.updateTaskTool().Run(ctx, admin, fmt.Sprintf(
		`{"project_id":%q,"table_id":%q,"task_id":%q,"columns":{"Region":"North"}}`, projectID, dealsID, dealID))
	if err == nil || !strings.Contains(err.Error(), "no column Region") {
		t.Errorf("want an unknown column refused, got %v", err)
	}
}

func linkedTableName(t *testing.T, a *App, tableID, column string) string {
	t.Helper()

	linkedID, err := a.Store.Workspace.GetLinkedTableID(tableID, column)
	if err != nil || linkedID == "" {
		t.Fatalf("option table of %s: %v", column, err)
	}

	name, err := a.Store.Workspace.GetTableName(linkedID)
	if err != nil {
		t.Fatal(err)
	}

	return name
}
