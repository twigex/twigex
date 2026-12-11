// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/twigex/twigex/model"
)

const (
	agentTableLimit       = 300
	agentTableColumnLimit = 20

	// Twenty tables can have hundreds of columns each, so the columns shown
	// in all stop here.
	agentShownColumnLimit = 400
)

type agentDatabaseTable struct {
	Name string `json:"name"`

	// Title and Project name a table of Twigex data as its project does.
	Title   string `json:"title,omitempty"`
	Project string `json:"project,omitempty"`

	Columns []string `json:"columns,omitempty"`

	MoreColumns bool `json:"more_columns,omitempty"`
}

type agentDatabaseConnection struct {
	ID       string               `json:"connection_id"`
	Name     string               `json:"name,omitempty"`
	Database string               `json:"database"`
	Type     string               `json:"type"`
	Tables   []agentDatabaseTable `json:"tables"`

	MoreTables bool `json:"more_tables,omitempty"`
}

func (a *App) listDatabaseTablesTool() agentFuncTool {
	type input struct {
		WorkspaceID string `json:"workspace_id"`
		Table       string `json:"table"`
	}

	return newAgentTool(
		"list_database_tables",
		"Lists the database connections of a Collimato workspace and their tables (up to 300 each), for making datasets. The connection twigex is Twigex's own data: projects' tables, listed with their title and project; people; the activity log of who did what in Files and Projects, and when; chat channels, messages (never their text) and channel members; and files and folders with owner, folder, size, type and times (never their names). Tables that are not a project's have People, Activity, Chat or Files as their project. A column marked → table.id holds that table's id: join on it. A links table connects two task tables: join the first to it on id = table_item_id (one_to_many), then it to the second on parent_table_item_id = id (many_to_one). With table text, lists only the tables whose name, title or project contains it, with the columns of the first 20, up to 400 columns in all. more_tables and more_columns mean some were left out; search for a fuller table name to see them.",
		objectSchema(map[string]any{
			"workspace_id": textField("The workspace id from list_collimato_workspaces."),
			"table":        textField("Optional. Part of a table's name, title or project, to find those tables and see their columns."),
		}, "workspace_id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			values := input{}

			err := readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			workspaceID, err := requireToolText(values.WorkspaceID, "workspace_id")
			if err != nil {
				return "", err
			}

			databases, appErr := a.GetTables(ctx, user, workspaceID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			connections := agentDatabaseConnections(databases, values.Table)
			names := a.agentConnectionNames(workspaceID)

			for position := range connections {
				connections[position].Name = names[connections[position].ID]
			}

			return toolOutput(connections)
		},
	)
}

// agentDatabaseConnections lists each connection's tables, and with a search
// the columns of the tables found.
func agentDatabaseConnections(databases []*model.DatabaseTable, tableSearch string) []agentDatabaseConnection {
	search := strings.ToLower(strings.TrimSpace(tableSearch))
	connections := []agentDatabaseConnection{}
	tablesWithColumns := 0
	shownColumns := 0

	// GetTables gives each connection's id as Database and its
	// database name as Name, as the data model screen reads them.
	for _, database := range databases {
		connection := agentDatabaseConnection{
			ID:       database.Database,
			Database: database.Name,
			Type:     database.Type,
			Tables:   []agentDatabaseTable{},
		}

		for _, table := range database.Tables {
			if search != "" && !agentTableMatches(table, search) {
				continue
			}

			if len(connection.Tables) == agentTableLimit {
				connection.MoreTables = true
				break
			}

			listed := agentDatabaseTable{Name: table.Name, Title: table.Title, Project: table.Group}

			if search != "" && tablesWithColumns < agentTableColumnLimit {
				for _, column := range table.Columns {
					if shownColumns == agentShownColumnLimit {
						listed.MoreColumns = true
						break
					}

					listed.Columns = append(listed.Columns, agentColumnText(column))
					shownColumns++
				}

				tablesWithColumns++
			}

			connection.Tables = append(connection.Tables, listed)
		}

		connections = append(connections, connection)
	}

	return connections
}

func agentTableMatches(table model.TableName, search string) bool {
	texts := []string{table.Name, table.Title, table.Group}

	for _, text := range texts {
		if strings.Contains(strings.ToLower(text), search) {
			return true
		}
	}

	return false
}

// agentColumnText names a column with its type, and with its title when its
// own name does not say it, as with a project's custom columns.
func agentColumnText(column model.ColumnDetail) string {
	columnType := column.Type
	if columnType == "" {
		columnType = column.SuggestedType
	}

	text := column.Name + " (" + columnType + ")"

	if column.Title != "" {
		text = column.Name + " \"" + column.Title + "\" (" + columnType + ")"
	}

	if column.PointsTo != "" {
		text += " → " + column.PointsTo + ".id"
	}

	return text
}

func (a *App) createDatasetsFromTablesTool() agentFuncTool {
	type input struct {
		WorkspaceID  string   `json:"workspace_id"`
		ConnectionID string   `json:"connection_id"`
		Tables       []string `json:"tables"`
	}

	return newAgentTool(
		"create_datasets_from_tables",
		"Makes a dataset in Collimato (BI) from each of the given database tables, the way the data model builder does: a field for each column it can use and a count. Only when the user asks for data models or reports; it does not change the tables. Each dataset is named after its table. A table is skipped, and listed as skipped, when it already has a dataset, has no column a dataset can use, or has a name a dataset cannot have.",
		objectSchema(map[string]any{
			"workspace_id":  textField("The workspace id from list_collimato_workspaces."),
			"connection_id": textField("The connection id from list_database_tables."),
			"tables":        textListField("The table names from list_database_tables."),
		}, "workspace_id", "connection_id", "tables"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			values := input{}

			err := readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			workspaceID, err := requireToolText(values.WorkspaceID, "workspace_id")
			if err != nil {
				return "", err
			}

			connectionID, err := requireToolText(values.ConnectionID, "connection_id")
			if err != nil {
				return "", err
			}

			wanted := uniqueValues(values.Tables)
			if len(wanted) == 0 {
				return "", errors.New("give at least one table")
			}

			databases, appErr := a.GetTables(ctx, user, workspaceID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			chosen, err := agentChosenTables(databases, connectionID, wanted)
			if err != nil {
				return "", err
			}

			request := map[string]interface{}{connectionID: chosen}

			result, appErr := a.GenerateDatasets(ctx, user, request, workspaceID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(map[string]any{
				"created":         result.Created,
				"skipped":         result.Skipped,
				"skipped_columns": result.SkippedColumns,
			})
		},
	)
}

// agentChosenTables takes each table's columns from the database's own
// listing, so a dataset is only ever made from columns that exist.
func agentChosenTables(databases []*model.DatabaseTable, connectionID string, wanted []string) (map[string]interface{}, error) {
	for _, database := range databases {
		if database.Database != connectionID {
			continue
		}

		chosen := map[string]interface{}{}

		for _, table := range database.Tables {
			if !slices.Contains(wanted, table.Name) {
				continue
			}

			columns := []interface{}{}

			for _, column := range table.Columns {
				columns = append(columns, map[string]interface{}{"name": column.Name, "type": column.Type})
			}

			chosen[table.Name] = columns
		}

		missing := []string{}

		for _, name := range wanted {
			if _, found := chosen[name]; !found {
				missing = append(missing, name)
			}
		}

		if len(missing) > 0 {
			return nil, errors.New("no such table in this connection: " + strings.Join(missing, ", "))
		}

		return chosen, nil
	}

	return nil, errAgentToolNotFound
}
