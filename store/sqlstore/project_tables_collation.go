// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package sqlstore

import (
	"database/sql"
	"maps"
	"regexp"
	"slices"
	"strings"
)

var utf8mb4Collation = regexp.MustCompile(`^utf8mb4_[a-z0-9_]+$`)

type rowQuerier interface {
	QueryRow(query string, args ...any) *sql.Row
}

// projectTableOptions gives a project table the character set and collation
// of Twigex's own users table. The migrations' tables take the server's
// default collation for utf8mb4 and a plain CREATE TABLE takes the
// database's; when the two differ, MySQL and MariaDB refuse to compare their
// text, so a task's assignee could not be joined to a user's id.
func projectTableOptions(q rowQuerier) (string, error) {
	collation, err := usersTableCollation(q)
	if err != nil {
		return "", err
	}

	if collation == "" {
		return "", nil
	}

	return " DEFAULT CHARSET=utf8mb4 COLLATE=" + collation, nil
}

// usersTableCollation is the users table's collation, or empty when it is
// not a utf8mb4 one, which leaves project tables to the database's default.
func usersTableCollation(q rowQuerier) (string, error) {
	var collation string

	err := q.QueryRow(`
		SELECT TABLE_COLLATION FROM information_schema.TABLES
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'users'`).Scan(&collation)
	if err != nil {
		return "", err
	}

	if !utf8mb4Collation.MatchString(collation) {
		return "", nil
	}

	return collation, nil
}

// MatchProjectTablesCollation converts the project tables whose collation is
// not the users table's, and returns their names. A table already matching
// is left alone, so running it again converts nothing.
func (w *workspaceRepository) MatchProjectTablesCollation() ([]string, error) {
	collation, err := usersTableCollation(w.Db)
	if err != nil || collation == "" {
		return nil, err
	}

	projectTables, err := w.projectTableNames()
	if err != nil {
		return nil, err
	}

	tableCollations, err := w.tableCollations()
	if err != nil {
		return nil, err
	}

	var converted []string

	for _, name := range slices.Sorted(maps.Keys(tableCollations)) {
		isProjectTable := projectTables[strings.ToLower(name)]

		if !isProjectTable || tableCollations[name] == collation {
			continue
		}

		table, err := quoteIdent(name)
		if err != nil {
			return converted, err
		}

		_, err = w.Db.Exec("ALTER TABLE " + table + " CONVERT TO CHARACTER SET utf8mb4 COLLATE " + collation)
		if err != nil {
			return converted, err
		}

		converted = append(converted, name)
	}

	return converted, nil
}

// projectTableNames are in lower case: a server with lower_case_table_names
// stores the tables so, while workspace_tables keeps the names as made.
func (w *workspaceRepository) projectTableNames() (map[string]bool, error) {
	rows, err := w.Db.Query(`SELECT name FROM workspace_tables`)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	names := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}

		names[strings.ToLower(name)] = true
	}

	return names, rows.Err()
}

func (w *workspaceRepository) tableCollations() (map[string]string, error) {
	rows, err := w.Db.Query(`
		SELECT TABLE_NAME, TABLE_COLLATION FROM information_schema.TABLES
		WHERE TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = 'BASE TABLE'`)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	collations := map[string]string{}
	for rows.Next() {
		var name string
		var collation sql.NullString

		if err := rows.Scan(&name, &collation); err != nil {
			return nil, err
		}

		collations[name] = collation.String
	}

	return collations, rows.Err()
}
