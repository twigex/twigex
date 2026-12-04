// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/go-sql-driver/mysql"
	"github.com/twigex/twigex/collimato"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/queryengine"
	"github.com/twigex/twigex/tlog"
)

// twigexDataTable is a table of Twigex's own data that BI may model.
type twigexDataTable struct {
	name  string
	title string
	group string

	columns []twigexDataColumn
}

type twigexDataColumn struct {
	name        string
	title       string
	builderType string

	// pointsTo is the table whose id the column holds, such as a task's
	// status, or empty.
	pointsTo string
}

const (
	builderText   = "string"
	builderNumber = "number"
	builderTime   = "time"
	builderYesNo  = "boolean"
)

// taskColumns are the columns every task table is made with. Times kept as
// Unix seconds are numbers to the builder.
var taskColumns = []twigexDataColumn{
	{name: "id", title: "ID", builderType: builderText},
	{name: "name", title: "Name", builderType: builderText},
	{name: "start_date", title: "Start date", builderType: builderTime},
	{name: "due_date", title: "Due date", builderType: builderTime},
	{name: "assignee", title: "Assignee", builderType: builderText},
	{name: "status", title: "Status", builderType: builderText},
	{name: "description", title: "Description", builderType: builderText},
	{name: "created_at", title: "Created at", builderType: builderNumber},
	{name: "updated_at", title: "Updated at", builderType: builderNumber},
	{name: "deleted_at", title: "Deleted at", builderType: builderNumber},
	{name: "created_by", title: "Created by", builderType: builderText},
	{name: "parent_task_id", title: "Parent task", builderType: builderText},
}

var selectColumns = []twigexDataColumn{
	{name: "id", title: "ID", builderType: builderText},
	{name: "name", title: "Name", builderType: builderText},
	{name: "color", title: "Color", builderType: builderText},
}

var linkColumns = []twigexDataColumn{
	{name: "id", title: "ID", builderType: builderText},
	{name: "table_id", title: "Table", builderType: builderText},
	{name: "table_item_id", title: "Task", builderType: builderText},
	{name: "parent_table_id", title: "Linked table", builderType: builderText},
	{name: "parent_table_item_id", title: "Linked task", builderType: builderText},
}

// peopleTables are the tables of people any Twigex data may join to. Never
// passwords, sign-in details or email.
var peopleTables = []twigexDataTable{
	{
		name:  "users",
		title: "Users",
		group: "People",
		columns: []twigexDataColumn{
			{name: "id", title: "ID", builderType: builderText},
			{name: "name", title: "First name", builderType: builderText},
			{name: "lastname", title: "Last name", builderType: builderText},
			{name: "username", title: "Username", builderType: builderText},
			{name: "deactivated_at", title: "Deactivated at", builderType: builderNumber},
		},
	},
	{
		name:  "user_groups",
		title: "Groups",
		group: "People",
		columns: []twigexDataColumn{
			{name: "id", title: "ID", builderType: builderText},
			{name: "name", title: "Name", builderType: builderText},
			{name: "deleted_at", title: "Deleted at", builderType: builderNumber},
		},
	},
	{
		name:  "group_members",
		title: "Group members",
		group: "People",
		columns: []twigexDataColumn{
			{name: "group_id", title: "Group", builderType: builderText},
			{name: "user_id", title: "User", builderType: builderText},
			{name: "role", title: "Role", builderType: builderText},
		},
	},
}

// activityTables are the log of what people did in Files and Projects. Its
// parameters are left out: they are free text that can hold file names and
// other details, and affected_user is always written as user_id.
var activityTables = []twigexDataTable{
	{
		name:  "activity",
		title: "Activity log",
		group: "Activity",
		columns: []twigexDataColumn{
			{name: "id", title: "ID", builderType: builderText},
			{name: "app", title: "App", builderType: builderText},
			{name: "type", title: "Action", builderType: builderText},
			{name: "user_id", title: "User", builderType: builderText, pointsTo: "users"},
			{name: "item_id", title: "Item", builderType: builderText},
			{name: "parent_id", title: "Parent", builderType: builderText},
			{name: "created_at", title: "Created at", builderType: builderNumber},
		},
	},
}

// chatTables are channels, messages and who is in which channel. Never a
// message's text, a channel's header or description, or what someone has
// read. Times are Unix seconds or milliseconds, as the title says. A
// channel's msg_count is never lowered when a message is deleted.
var chatTables = []twigexDataTable{
	{
		name:  "channels",
		title: "Channels",
		group: "Chat",
		columns: []twigexDataColumn{
			{name: "id", title: "ID", builderType: builderText},
			{name: "display_name", title: "Name", builderType: builderText},
			{name: "type", title: "Type (O public, P private, D direct)", builderType: builderText},
			{name: "msg_count", title: "Messages ever sent", builderType: builderNumber},
			{name: "last_post", title: "Last message at (Unix ms)", builderType: builderNumber},
			{name: "created_by", title: "Created by", builderType: builderText, pointsTo: "users"},
			{name: "created_at", title: "Created at (Unix s)", builderType: builderNumber},
			{name: "deleted_at", title: "Archived at (Unix s, 0 if not)", builderType: builderNumber},
		},
	},
	{
		name:  "posts",
		title: "Messages",
		group: "Chat",
		columns: []twigexDataColumn{
			{name: "id", title: "ID", builderType: builderText},
			{name: "channel_id", title: "Channel", builderType: builderText, pointsTo: "channels"},
			{name: "user_id", title: "Sent by", builderType: builderText, pointsTo: "users"},
			{name: "reply_id", title: "Reply to", builderType: builderText, pointsTo: "posts"},
			{name: "type", title: "Kind", builderType: builderText},
			{name: "created_at", title: "Sent at (Unix ms)", builderType: builderNumber},
		},
	},
	{
		name:  "channel_members",
		title: "Channel members",
		group: "Chat",
		columns: []twigexDataColumn{
			{name: "id", title: "ID", builderType: builderText},
			{name: "channel_id", title: "Channel", builderType: builderText, pointsTo: "channels"},
			{name: "user_id", title: "Member", builderType: builderText, pointsTo: "users"},
			{name: "role", title: "Role", builderType: builderText},
			{name: "date_joined", title: "Joined at (Unix ms)", builderType: builderNumber},
		},
	},
}

// filesTables are files and folders: who owns them, where, how big, what
// kind and when. Never their names, which can be private, nor locks; the
// drives' own settings hold credentials and stay out. Times are Unix seconds.
var filesTables = []twigexDataTable{
	{
		name:  "files",
		title: "Files and folders",
		group: "Files",
		columns: []twigexDataColumn{
			{name: "id", title: "ID", builderType: builderText},
			{name: "owner", title: "Owner", builderType: builderText, pointsTo: "users"},
			{name: "parent", title: "Folder", builderType: builderText, pointsTo: "files"},
			{name: "storage", title: "Drive", builderType: builderText},
			{name: "is_folder", title: "Is folder", builderType: builderYesNo},
			{name: "type", title: "Type", builderType: builderText},
			{name: "size", title: "Size (bytes)", builderType: builderNumber},
			{name: "created_at", title: "Created at (Unix s)", builderType: builderNumber},
			{name: "modified_at", title: "Modified at (Unix s)", builderType: builderNumber},
			{name: "deleted_at", title: "In trash since (Unix s, 0 if not)", builderType: builderNumber},
		},
	},
}

// customColumnTypes are the custom columns that hold plain values. Calculated
// and file columns do not, and a link column's links are in its own table.
var customColumnTypes = map[string]string{
	"text":          builderText,
	"url":           builderText,
	"single select": builderText,
	"assignee":      builderText,
	"number":        builderNumber,
	"decimal":       builderNumber,
	"date":          builderTime,
	"bool":          builderYesNo,
}

// twigexDataCatalog lists every table of Twigex data that may be modelled,
// with readable names: the live projects' tables, then the tables of people.
func twigexDataCatalog(catalog *model.ProjectCatalog) []twigexDataTable {
	projectTitles := make(map[string]string, len(catalog.Projects))
	for _, project := range catalog.Projects {
		projectTitles[project.ID] = project.Title
	}

	tablesByID := make(map[string]model.CatalogTable, len(catalog.Tables))
	for _, table := range catalog.Tables {
		tablesByID[table.ID] = table
	}

	fieldsByTable := make(map[string][]model.CatalogField)
	for _, field := range catalog.Fields {
		fieldsByTable[field.TableID] = append(fieldsByTable[field.TableID], field)
	}

	// The column of a task table each table of links or options belongs to.
	fieldOfTable := make(map[string]model.CatalogRelationship)
	for _, relationship := range catalog.Relationships {
		fieldOfTable[relationship.LinkedTableID] = relationship
	}

	pointers := columnPointers(catalog, tablesByID)

	tables := []twigexDataTable{}

	for _, table := range catalog.Tables {
		projectTitle, projectLive := projectTitles[table.ProjectID]
		if !projectLive {
			continue
		}

		dataTable, ok := projectDataTable(table, projectTitle, tablesByID, fieldsByTable, fieldOfTable)
		if ok {
			addColumnPointers(&dataTable, table, pointers[table.ID])
		}

		if !ok {
			continue
		}

		tables = append(tables, dataTable)
	}

	slices.SortFunc(tables, func(first, second twigexDataTable) int {
		if first.group != second.group {
			return strings.Compare(first.group, second.group)
		}

		return strings.Compare(first.title, second.title)
	})

	tables = append(tables, activityTables...)
	tables = append(tables, chatTables...)
	tables = append(tables, filesTables...)
	tables = append(tables, peopleTables...)

	return tables
}

func projectDataTable(table model.CatalogTable, projectTitle string, tablesByID map[string]model.CatalogTable, fieldsByTable map[string][]model.CatalogField, fieldOfTable map[string]model.CatalogRelationship) (twigexDataTable, bool) {
	dataTable := twigexDataTable{
		name:  table.Name,
		group: projectTitle,
	}

	isTaskTable := !table.Linked && !table.SingleSelect
	if isTaskTable {
		dataTable.title = tableTitle(table)
		dataTable.columns = append(dataTable.columns, taskColumns...)

		for _, field := range fieldsByTable[table.ID] {
			builderType, plain := customColumnTypes[field.Type]
			if !plain {
				continue
			}

			column := twigexDataColumn{name: field.Name, title: fieldTitle(field), builderType: builderType}

			if field.Type == "assignee" {
				column.pointsTo = "users"
			}

			dataTable.columns = append(dataTable.columns, column)
		}

		return dataTable, true
	}

	// A table of statuses names the task table it belongs to; a table of
	// options or links is tied to the task table's column instead.
	relationship, forColumn := fieldOfTable[table.ID]

	taskTableID := table.ParentTableID
	if forColumn {
		taskTableID = relationship.TableID
	}

	taskTable, taskTableLive := tablesByID[taskTableID]
	if !taskTableLive {
		return twigexDataTable{}, false
	}

	what := "Status"
	if forColumn {
		what = columnTitle(relationship.FieldName, taskTable.ID, fieldsByTable)
	}

	if table.Linked {
		dataTable.title = fmt.Sprintf("%s › %s links", tableTitle(taskTable), what)
		dataTable.columns = linkTableColumns(table, taskTable, forColumn, tablesByID)

		return dataTable, true
	}

	dataTable.title = fmt.Sprintf("%s › %s", tableTitle(taskTable), what)
	dataTable.columns = selectColumns

	return dataTable, true
}

// columnPointers finds, for each task table, which of its columns hold the
// id of a row of another table: the statuses and the options of a select
// column. Tables of links are left out; a link is a row of its own.
func columnPointers(catalog *model.ProjectCatalog, tablesByID map[string]model.CatalogTable) map[string]map[string]string {
	pointers := make(map[string]map[string]string)

	for _, relationship := range catalog.Relationships {
		target, live := tablesByID[relationship.LinkedTableID]
		if !live || target.Linked {
			continue
		}

		if pointers[relationship.TableID] == nil {
			pointers[relationship.TableID] = make(map[string]string)
		}

		pointers[relationship.TableID][relationship.FieldName] = target.Name
	}

	// A status table made before its column was recorded still names the
	// task table it belongs to.
	for _, table := range catalog.Tables {
		isStatusTable := table.SingleSelect && table.ParentTableID != ""
		if !isStatusTable {
			continue
		}

		if pointers[table.ParentTableID] == nil {
			pointers[table.ParentTableID] = make(map[string]string)
		}

		if _, known := pointers[table.ParentTableID]["status"]; !known {
			pointers[table.ParentTableID]["status"] = table.Name
		}
	}

	return pointers
}

var peopleColumns = []string{"assignee", "created_by"}

func addColumnPointers(dataTable *twigexDataTable, table model.CatalogTable, tablePointers map[string]string) {
	isTaskTable := !table.Linked && !table.SingleSelect
	if !isTaskTable {
		return
	}

	for position, column := range dataTable.columns {
		target := tablePointers[column.name]

		if slices.Contains(peopleColumns, column.name) || column.pointsTo == "users" {
			target = "users"
		}

		if column.name == "parent_task_id" {
			target = table.Name
		}

		dataTable.columns[position].pointsTo = target
	}
}

// linkTableColumns points a links table's two task columns at their tables:
// a link is written with table_item_id the task whose column has it, and
// parent_table_item_id the task it links to, in the table the links table
// names as its parent. A side that cannot be told gets no pointer.
func linkTableColumns(table, ownerTable model.CatalogTable, ownerKnown bool, tablesByID map[string]model.CatalogTable) []twigexDataColumn {
	columns := slices.Clone(linkColumns)

	linkedTable, linkedLive := tablesByID[table.ParentTableID]

	for position, column := range columns {
		if column.name == "table_item_id" && ownerKnown {
			columns[position].pointsTo = ownerTable.Name
		}

		if column.name == "parent_table_item_id" && linkedLive {
			columns[position].pointsTo = linkedTable.Name
		}
	}

	return columns
}

func tableTitle(table model.CatalogTable) string {
	if table.DisplayName != "" {
		return table.DisplayName
	}

	return table.Name
}

func fieldTitle(field model.CatalogField) string {
	if field.DisplayName != "" {
		return field.DisplayName
	}

	return field.Name
}

// columnTitle names a task table's column: a column every task table has by
// its fixed title, a custom one as the project names it.
func columnTitle(columnName, tableID string, fieldsByTable map[string][]model.CatalogField) string {
	for _, column := range taskColumns {
		if column.name == columnName {
			return column.title
		}
	}

	for _, field := range fieldsByTable[tableID] {
		if field.Name == columnName {
			return fieldTitle(field)
		}
	}

	return columnName
}

func (a *App) twigexDataEnabled() bool {
	return *a.ConfigStore.Config.FeatureFlags.TwigexData
}

func (a *App) readTwigexDataCatalog(ctx context.Context) ([]twigexDataTable, error) {
	ctx, cancel := a.dbCtx(ctx)
	defer cancel()

	catalog, err := a.Store.Collimato.GetProjectCatalog(ctx)
	if err != nil {
		return nil, err
	}

	return twigexDataCatalog(catalog), nil
}

// twigexDataAllowedTables gives the engine every table of Twigex data, with
// its columns: all a dataset on Twigex data may read.
func twigexDataAllowedTables(tables []twigexDataTable) queryengine.AllowedTables {
	allowed := make(queryengine.AllowedTables, len(tables))

	for _, table := range tables {
		columns := make([]string, 0, len(table.columns))
		for _, column := range table.columns {
			columns = append(columns, column.name)
		}

		allowed[table.name] = columns
	}

	return allowed
}

// twigexDataTables lists every table of Twigex data. Anyone whose workspace
// role may build data models may use all of it; the workspace's roles decide
// who sees each dataset.
func (a *App) twigexDataTables(ctx context.Context, workspaceID string) ([]twigexDataTable, *model.AppError) {
	if !a.twigexDataEnabled() {
		return nil, nil
	}

	tables, err := a.readTwigexDataCatalog(ctx)
	if err != nil {
		tlog.Errorw("Failed to read the projects for Twigex data",
			"workspace_id", workspaceID,
			"error", err,
		)
		return nil, model.NewAppError("collimato.twigex_data_failed", http.StatusInternalServerError)
	}

	return tables, nil
}

// twigexDataSettings reaches Twigex's own database the way the server does,
// as given in its database settings. The engine opens every session
// read-only, with its time limit.
func twigexDataSettings(sqlSettings model.SqlSettings) (queryengine.ConnectionSettings, error) {
	config, err := mysql.ParseDSN(*sqlSettings.DataSource)
	if err != nil {
		return queryengine.ConnectionSettings{}, err
	}

	sslMode, known := twigexDataSSLModes[config.TLSConfig]
	if !known {
		return queryengine.ConnectionSettings{}, fmt.Errorf("the database setting's tls=%q is not one the MySQL driver knows", config.TLSConfig)
	}

	settings := queryengine.ConnectionSettings{
		DatabaseType: queryengine.DatabaseMySQL,
		Database:     config.DBName,
		User:         config.User,
		Password:     config.Passwd,
		SSLMode:      sslMode,
	}

	if config.Net == "unix" {
		settings.Socket = config.Addr

		return settings, nil
	}

	host, port, err := net.SplitHostPort(config.Addr)
	if err != nil {
		return queryengine.ConnectionSettings{}, err
	}

	settings.Host = host
	settings.Port = port

	return settings, nil
}

// twigexDataSSLModes are the engine's names for the MySQL driver's own tls
// settings. "preferred" falls back to no encryption in the driver; here it
// must encrypt, so a connection that cannot fails instead.
var twigexDataSSLModes = map[string]queryengine.SSLMode{
	"":            queryengine.SSLModeDisable,
	"false":       queryengine.SSLModeDisable,
	"true":        queryengine.SSLModeVerifyFull,
	"skip-verify": queryengine.SSLModeRequire,
	"preferred":   queryengine.SSLModeRequire,
}

type appTwigexData struct {
	app *App
}

func (data appTwigexData) enabled() bool {
	return data.app.twigexDataEnabled()
}

func (data appTwigexData) settings() (queryengine.ConnectionSettings, error) {
	return twigexDataSettings(data.app.ConfigStore.Config.SqlSettings)
}

func (data appTwigexData) allowedTables(ctx context.Context) (queryengine.AllowedTables, error) {
	tables, err := data.app.readTwigexDataCatalog(ctx)
	if err != nil {
		return nil, err
	}

	return twigexDataAllowedTables(tables), nil
}

// checkTwigexDataset refuses a dataset on Twigex data that reads what Twigex
// data does not allow.
func (a *App) checkTwigexDataset(ctx context.Context, workspaceID string, dataset model.Dataset) *model.AppError {
	if !a.twigexDataEnabled() {
		return model.NewAppError("collimato.twigex_data.disabled", http.StatusBadRequest)
	}

	tables, appErr := a.twigexDataTables(ctx, workspaceID)
	if appErr != nil {
		return appErr
	}

	refused := twigexDatasetRefusals(dataset, tables)
	if len(refused) > 0 {
		appErr := model.NewAppError("collimato.twigex_data.not_allowed", http.StatusBadRequest)
		appErr.Values = map[string]any{"Detail": strings.Join(refused, ", ")}

		return appErr
	}

	return nil
}

// twigexDatasetRefusals names what in a dataset Twigex data does not allow,
// as the engine would refuse it when queried.
func twigexDatasetRefusals(dataset model.Dataset, tables []twigexDataTable) []string {
	builderModel, err := json.Marshal(dataset)
	if err != nil {
		return []string{dataset.Name}
	}

	text := string(builderModel)
	file := model.CollimatoWorkspaceFile{Name: dataset.Name, FileType: model.CollimatoFileTypeDataset, BuilderModel: &text}

	models, unsupported := collimato.EngineModels([]model.CollimatoWorkspaceFile{file})
	if len(unsupported) > 0 {
		return []string{dataset.Name}
	}

	models.Restricted = map[string]queryengine.AllowedTables{
		model.TwigexDataConnectionID: twigexDataAllowedTables(tables),
	}

	restrictedCodes := []queryengine.ErrorCode{
		queryengine.ErrorTableNotAllowed,
		queryengine.ErrorColumnNotAllowed,
		queryengine.ErrorSQLNotAllowed,
	}

	var refused []string

	for _, source := range queryengine.ListFields(models).Sources {
		for _, modelError := range source.Errors {
			if slices.Contains(restrictedCodes, modelError.Code) {
				refused = append(refused, modelError.Field)
			}
		}
	}

	return refused
}

// generateTwigexDatasets makes a dataset for each chosen table of Twigex
// data: every column, titled as the project names it, in a
// folder named after the project. tablesValue holds the chosen tables'
// names as keys; their columns come from the catalog, never from the request.
func (a *App) generateTwigexDatasets(ctx context.Context, user model.User, workspaceID string, tablesValue any, result *model.GenerateModelsResult) *model.AppError {
	if !a.twigexDataEnabled() {
		return model.NewAppError("collimato.twigex_data.disabled", http.StatusBadRequest)
	}

	chosen, ok := tablesValue.(map[string]any)
	if !ok {
		return model.NewAppError("datamodel.invalid_model", http.StatusBadRequest)
	}

	tables, appErr := a.twigexDataTables(ctx, workspaceID)
	if appErr != nil {
		return appErr
	}

	folders := make(map[string]string)

	for _, table := range tables {
		if _, wanted := chosen[table.name]; !wanted {
			continue
		}

		created, appErr := a.generateTwigexDataset(ctx, user, workspaceID, table, folders)
		if appErr != nil {
			return appErr
		}

		if created {
			result.Created = append(result.Created, collimato.DatasetNameForTable(table.name))
		} else {
			result.Skipped = append(result.Skipped, table.name)
		}
	}

	for name := range chosen {
		isKnown := slices.ContainsFunc(tables, func(table twigexDataTable) bool {
			return table.name == name
		})

		if !isKnown {
			result.Skipped = append(result.Skipped, name)
		}
	}

	return nil
}

func (a *App) generateTwigexDataset(ctx context.Context, user model.User, workspaceID string, table twigexDataTable, folders map[string]string) (bool, *model.AppError) {
	datasetName := collimato.DatasetNameForTable(table.name)

	if !isValidIdentifier(datasetName) {
		return false, nil
	}

	taken, err := a.nameIsTaken(workspaceID, datasetName, model.CollimatoFileTypeDataset, false)
	if err != nil {
		tlog.Errorw("Failed to check data model name",
			"workspace_id", workspaceID,
			"name", datasetName,
			"error", err,
		)
		return false, model.NewAppError("datamodel.generate_failed", http.StatusInternalServerError)
	}

	if taken {
		return false, nil
	}

	folderID, appErr := a.folderForGroup(ctx, user, workspaceID, table.group, folders)
	if appErr != nil {
		return false, appErr
	}

	dataset := twigexDataset(datasetName, table, folderID)

	builderModel, err := json.Marshal(dataset)
	if err != nil {
		return false, model.NewAppError("datamodel.generate_failed", http.StatusInternalServerError)
	}

	text := string(builderModel)

	file := model.CollimatoWorkspaceFile{
		WorkspaceID:  workspaceID,
		Name:         datasetName,
		FileType:     model.CollimatoFileTypeDataset,
		BuilderModel: &text,
	}

	if _, err := a.Store.Collimato.UpdateWorkspaceFile(file); err != nil {
		tlog.Errorw("Failed to save a generated dataset",
			"workspace_id", workspaceID,
			"name", datasetName,
			"error", err,
		)
		return false, model.NewAppError("datamodel.generate_failed", http.StatusInternalServerError)
	}

	return true, nil
}

func twigexDataset(datasetName string, table twigexDataTable, folderID string) model.Dataset {
	dataset := model.Dataset{
		Name:         datasetName,
		Title:        shortenTo(table.title, maxDataModelTitleLength),
		FolderID:     folderID,
		SqlTable:     table.name,
		ConnectionID: model.TwigexDataConnectionID,
		Measures:     []model.DatasetMeasure{{Name: "count", Type: "count"}},
	}

	for _, column := range table.columns {
		dimension := model.DatasetDimension{
			Name:       column.name,
			SQL:        column.name,
			Type:       column.builderType,
			Title:      column.title,
			PrimaryKey: column.name == "id",
		}

		dataset.Dimensions = append(dataset.Dimensions, dimension)
	}

	return dataset
}

// folderForGroup finds the folder at the top named after a project, making it
// when there is none, so a project's datasets land together.
func (a *App) folderForGroup(ctx context.Context, user model.User, workspaceID, group string, known map[string]string) (string, *model.AppError) {
	group = shortenTo(strings.TrimSpace(group), maxFolderNameLength)
	if group == "" {
		group = "Project"
	}

	if folderID, found := known[group]; found {
		return folderID, nil
	}

	folders, appErr := a.workspaceFolders(ctx, workspaceID)
	if appErr != nil {
		return "", appErr
	}

	for _, folder := range folders {
		if folder.ParentID == "" && strings.EqualFold(folder.Name, group) {
			known[group] = folder.ID

			return folder.ID, nil
		}
	}

	created, appErr := a.CreateCollimatoFolder(ctx, user, workspaceID, group, "")
	if appErr != nil {
		return "", appErr
	}

	known[group] = created.ID

	return created.ID, nil
}

func (a *App) GetTwigexDataAccess(user model.User, workspaceID string) (*model.TwigexDataAccess, *model.AppError) {
	canMakeCharts := a.canQueryWorkspaceData(user, workspaceID)
	canSeeModels := a.CollimatoWorkspaceHasPermission(user, workspaceID, model.CollimatoPermissions.PermissionViewDataModels)

	if !canMakeCharts && !canSeeModels {
		return nil, model.NewAppError("collimato.forbidden", http.StatusForbidden)
	}

	access := &model.TwigexDataAccess{Enabled: a.twigexDataEnabled()}

	return access, nil
}

// shortenTo cuts a text to at most limit characters, as a project's names
// may be longer than a title or folder may be.
func shortenTo(text string, limit int) string {
	characters := []rune(text)
	if len(characters) <= limit {
		return text
	}

	return strings.TrimSpace(string(characters[:limit]))
}
