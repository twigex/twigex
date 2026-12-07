// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package sqlstore

import (
	"slices"
	"testing"
)

// otherCollation gives the test database a default collation other than the
// users table's, as an installation gets when its database was created with
// one collation and the server defaults to another. It is put back after.
func otherCollation(t *testing.T) (usersCollation, other string) {
	t.Helper()

	usersCollation, err := usersTableCollation(testDB)
	if err != nil || usersCollation == "" {
		t.Fatalf("users table collation: %q, %v", usersCollation, err)
	}

	other = "utf8mb4_unicode_ci"
	if usersCollation == other {
		other = "utf8mb4_general_ci"
	}

	var databaseCollation string

	err = testDB.QueryRow("SELECT DEFAULT_COLLATION_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME = DATABASE()").Scan(&databaseCollation)
	if err != nil {
		t.Fatalf("database collation: %v", err)
	}

	mustExec(t, "ALTER DATABASE `"+testDBName+"` COLLATE "+other)
	t.Cleanup(func() { _, _ = testDB.Exec("ALTER DATABASE `" + testDBName + "` COLLATE " + databaseCollation) })

	return usersCollation, other
}

func tableCollation(t *testing.T, table string) string {
	t.Helper()

	var collation string

	err := testDB.QueryRow("SELECT TABLE_COLLATION FROM information_schema.TABLES WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = ?", table).Scan(&collation)
	if err != nil {
		t.Fatalf("collation of %s: %v", table, err)
	}

	return collation
}

func TestNewProjectTablesJoinTwigexsOwnTables(t *testing.T) {
	requireDB(t)

	usersCollation, _ := otherCollation(t)

	createDynamicTable(t, "zz_collation_task", func(w *workspaceRepository, name string) error {
		tx, err := w.Db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if err := w.createTaskTableDDLTx(tx, name); err != nil {
			return err
		}
		return tx.Commit()
	})

	if got := tableCollation(t, "zz_collation_task"); got != usersCollation {
		t.Errorf("want the task table in the users table's collation %s, got %s", usersCollation, got)
	}

	_, err := testDB.Exec("SELECT COUNT(*) FROM `zz_collation_task` t JOIN users u ON t.assignee = u.id")
	if err != nil {
		t.Errorf("want a task's assignee joinable to a user, got %v", err)
	}
}

func TestOldProjectTablesAreConvertedWithTheirDataUnchanged(t *testing.T) {
	requireDB(t)

	usersCollation, other := otherCollation(t)

	mustExec(t, "DROP TABLE IF EXISTS `zz_collation_old`, `zz_collation_unrelated`")
	t.Cleanup(func() { _, _ = testDB.Exec("DROP TABLE IF EXISTS `zz_collation_old`, `zz_collation_unrelated`") })

	mustExec(t, "CREATE TABLE `zz_collation_old` (id VARCHAR(36) NOT NULL PRIMARY KEY, name VARCHAR(255), assignee VARCHAR(255), description TEXT) COLLATE "+other)
	mustExec(t, "CREATE TABLE `zz_collation_unrelated` (id VARCHAR(36) NOT NULL PRIMARY KEY) COLLATE "+other)
	mustExec(t, "INSERT INTO `zz_collation_old` VALUES ('1', 'Ābols', 'u1', 'Grüße'), ('2', 'naïve café', NULL, '😀 done'), ('3', 'ZEBRA', 'u2', NULL)")
	mustExec(t, "DELETE FROM workspace_tables WHERE id = 'zz-collation'")
	mustExec(t, "INSERT INTO workspace_tables (id, workspace_id, name, linked, single_select, both_direction_link) VALUES ('zz-collation', 'w', 'zz_collation_old', 0, 0, 0)")
	t.Cleanup(func() { _, _ = testDB.Exec("DELETE FROM workspace_tables WHERE id = 'zz-collation'") })

	_, err := testDB.Exec("SELECT COUNT(*) FROM `zz_collation_old` t JOIN users u ON t.assignee = u.id")
	if err == nil {
		t.Fatal("want the old table unable to join users before it is converted")
	}

	rowsOf := func() string {
		var rows string
		err := testDB.QueryRow("SELECT GROUP_CONCAT(HEX(CONCAT_WS('|', id, IFNULL(name, '-'), IFNULL(assignee, '-'), IFNULL(description, '-'))) ORDER BY id) FROM `zz_collation_old`").Scan(&rows)
		if err != nil {
			t.Fatalf("read rows: %v", err)
		}
		return rows
	}

	before := rowsOf()

	w := &workspaceRepository{Db: testDB}

	converted, err := w.MatchProjectTablesCollation()
	if err != nil {
		t.Fatalf("MatchProjectTablesCollation: %v", err)
	}

	if !slices.Contains(converted, "zz_collation_old") || slices.Contains(converted, "zz_collation_unrelated") {
		t.Errorf("want only the project table converted, got %v", converted)
	}

	if got := tableCollation(t, "zz_collation_old"); got != usersCollation {
		t.Errorf("want the old table in %s, got %s", usersCollation, got)
	}

	if got := tableCollation(t, "zz_collation_unrelated"); got != other {
		t.Errorf("want a table that is not a project's left alone, got %s", got)
	}

	if after := rowsOf(); after != before {
		t.Errorf("the rows changed in the conversion:\nbefore %s\nafter  %s", before, after)
	}

	_, err = testDB.Exec("SELECT COUNT(*) FROM `zz_collation_old` t JOIN users u ON t.assignee = u.id")
	if err != nil {
		t.Errorf("want the converted table joinable to users, got %v", err)
	}

	again, err := w.MatchProjectTablesCollation()
	if err != nil || slices.Contains(again, "zz_collation_old") {
		t.Errorf("want nothing converted a second time, got %v, %v", again, err)
	}
}
