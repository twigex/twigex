// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"

	"github.com/twigex/twigex/interfaces"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/queryengine"
	"github.com/twigex/twigex/store"
)

// These tests answer a query through queryData on a real MySQL or MariaDB
// database in TEST_MYSQL_DSN, with datasets joined in a ring:
//
//	a ──▶ b ──▶ c ──▶ e ──▶ a
//
// Counting a and c joins a, b and c. A rule on c must not change that: if it
// chose the joins, they would start at c and pass through e, which the role
// check never saw.

func ringDataset(name string, joinsTo string) queryengine.Dataset {
	return queryengine.Dataset{
		Name:         name,
		Table:        "t_" + name,
		ConnectionID: summaryConnection,
		Dimensions: []queryengine.Dimension{
			{Name: "id", Type: queryengine.FieldTypeNumber, SQL: "id", IsPrimaryKey: true},
			{Name: "name", Type: queryengine.FieldTypeText, SQL: "name"},
		},
		Measures: []queryengine.Measure{{Name: "count", Type: queryengine.MeasureCount}},
		Joins: []queryengine.Join{
			{OtherDataset: joinsTo, Relationship: queryengine.ManyToOne, Column: joinsTo + "_id", OtherColumn: "id"},
		},
	}
}

func ringModels() queryengine.Models {
	return queryengine.Models{
		Datasets: []queryengine.Dataset{
			ringDataset("a", "b"),
			ringDataset("b", "c"),
			ringDataset("c", "e"),
			ringDataset("e", "a"),
		},
		DatabaseTypes: map[string]queryengine.DatabaseType{summaryConnection: queryengine.DatabaseMySQL},
	}
}

func openRingDatabase(t *testing.T) *sql.DB {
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

	root, err := sql.Open("mysql", settings.FormatDSN())
	if err != nil {
		t.Fatalf("open: %v", err)
	}

	databaseName := fmt.Sprintf("role_reads_test_%d", time.Now().UnixNano())

	_, err = root.Exec("CREATE DATABASE `" + databaseName + "`")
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

	data := `
		CREATE TABLE t_a (id INT PRIMARY KEY, name VARCHAR(10), b_id INT);
		CREATE TABLE t_b (id INT PRIMARY KEY, name VARCHAR(10), c_id INT);
		CREATE TABLE t_c (id INT PRIMARY KEY, name VARCHAR(10), e_id INT);
		CREATE TABLE t_e (id INT PRIMARY KEY, name VARCHAR(10), a_id INT);

		INSERT INTO t_a VALUES (1, 'a1', 1), (2, 'a2', 2), (3, 'a3', 2), (4, 'a4', NULL);
		INSERT INTO t_b VALUES (1, 'b1', 1), (2, 'b2', 2);
		INSERT INTO t_c VALUES (1, 'x', 1), (2, 'y', 2), (3, 'x', 3);
		INSERT INTO t_e VALUES (1, 'e1', 1), (2, 'e2', 2), (3, 'e3', 3);`

	_, err = database.Exec(data)
	if err != nil {
		t.Fatalf("fill: %v", err)
	}

	return database
}

// grantingRoles allows a query only when every dataset it reads is granted,
// and limits c to the rows named x, as the enterprise role check would.
type grantingRoles struct {
	interfaces.CollimatoRoles
	granted []string
}

func (roles grantingRoles) HasPermissionToFields(_ []model.CollimatoRole, query *model.DataQuery) (bool, error) {
	for _, name := range query.Reads.Datasets {
		if !slices.Contains(roles.granted, name) {
			return false, errors.New("no access for table " + name)
		}
	}

	rule := model.QueryFilter{Member: "c.name", Operator: "equals", Values: []string{"x"}}
	query.RoleFilters = append(query.RoleFilters, rule)

	return true, nil
}

func ringApp(database *sql.DB, granted []string) *App {
	a := &App{
		Store: store.Store{
			Collimato: &fakeFieldListCollimatoStore{permissions: []string{model.CollimatoPermissions.PermissionViewCharts.Id}},
		},
		QueryEngine:    &databaseEngine{database: database, models: ringModels()},
		CollimatoRoles: grantingRoles{granted: granted},
	}

	return a
}

func ringQuery() model.DataQuery {
	return model.DataQuery{Measures: []string{"a.count", "c.count"}, Limit: 10}
}

func TestARuleDoesNotLeadTheJoinsThroughAnotherDataset(t *testing.T) {
	database := openRingDatabase(t)
	a := ringApp(database, []string{"a", "b", "c"})

	answer, appErr := a.QueryData(context.Background(), model.User{ID: "u1"}, "ws", ringQuery())
	if appErr != nil {
		t.Fatalf("want the query answered without reaching e, got %v", appErr)
	}

	var wantA, wantC int

	err := database.QueryRow(`SELECT COUNT(*) FROM t_a`).Scan(&wantA)
	if err != nil {
		t.Fatalf("count a: %v", err)
	}

	err = database.QueryRow(`SELECT COUNT(*) FROM t_c WHERE name = 'x'`).Scan(&wantC)
	if err != nil {
		t.Fatalf("count c: %v", err)
	}

	// a is counted in a part of its own, which does not read c, so the rule on
	// c does not limit it.
	row := answer.Rows[0]

	if fmt.Sprint(row["a.count"]) != fmt.Sprint(wantA) || fmt.Sprint(row["c.count"]) != fmt.Sprint(wantC) {
		t.Errorf("want a %d and c %d, got %v", wantA, wantC, row)
	}
}

// Counting a by c's name joins a to c through b.
func TestAJoinThroughAnUngrantedDatasetIsRefused(t *testing.T) {
	database := openRingDatabase(t)
	a := ringApp(database, []string{"a", "c"})

	query := model.DataQuery{Dimensions: []string{"c.name"}, Measures: []string{"a.count"}, Limit: 10}

	_, appErr := a.QueryData(context.Background(), model.User{ID: "u1"}, "ws", query)
	if appErr == nil || appErr.Status != http.StatusForbidden {
		t.Fatalf("want the query refused because it reads b, got %v", appErr)
	}
}
