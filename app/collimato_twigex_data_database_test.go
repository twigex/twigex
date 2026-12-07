// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/twigex/twigex/collimato"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/store/sqlstore"
)

// A real project, made with the agent's own tools on a fresh database, read
// through Twigex data the way a BI workspace reads it. It needs a MySQL or
// MariaDB server in TEST_MYSQL_DSN.

type twigexDataProject struct {
	app       *App
	engine    *engineAdapter
	database  *sql.DB
	admin     model.User
	member    model.User
	projectID string
	workspace string
	taskTable string
	tableID   string
}

func newTwigexDataProject(t *testing.T) twigexDataProject {
	t.Helper()

	database, link := openMigratedDatabaseWithLink(t)
	a := realTaskApp(t, database)

	collimatoStore, err := sqlstore.NewCollimatoRepository(database)
	if err != nil {
		t.Fatalf("collimato store: %v", err)
	}

	a.Store.Collimato = collimatoStore
	a.ConfigStore.Config.SqlSettings.DataSource = &link
	a.ConfigStore.Config.FeatureFlags.SetDefaults()

	engine := newEngineAdapter(collimatoStore, noDecryption, engineConnector)
	engine.twigexData = appTwigexData{app: a}
	a.QueryEngine = engine

	admin := createRealUser(t, a, "boss", model.SystemAdminRoleId)
	member := createRealUser(t, a, "anna", model.SystemUserRoleId)

	project := runAgentTool(t, a.createProjectTool(), admin, `{"name":"Spring launch"}`)
	projectID := project["project_id"].(string)

	if _, appErr := a.AddMemberToWorkspace(projectID, []string{member.ID}, admin); appErr != nil {
		t.Fatalf("add member: %v", appErr)
	}

	table := runAgentTool(t, a.createTableTool(), admin, fmt.Sprintf(`{"project_id":%q,"name":"Launch plan"}`, projectID))
	tableID := fmt.Sprint(table["table_id"])

	var taskTable string
	if err := database.QueryRow("SELECT name FROM workspace_tables WHERE id = ?", tableID).Scan(&taskTable); err != nil {
		t.Fatalf("task table: %v", err)
	}

	for _, name := range []string{"Write the plan", "Book the hall", "Send invitations"} {
		_, err := database.Exec("INSERT INTO `"+taskTable+"` (id, name, created_at) VALUES (?, ?, 1)", model.NewID(), name)
		if err != nil {
			t.Fatalf("add a task: %v", err)
		}
	}

	workspace, err := collimatoStore.CreateWorkspace(admin.ID, "Reports", "", model.CollimatoWorkspaceStatusDraft, "secret")
	if err != nil {
		t.Fatalf("create BI workspace: %v", err)
	}

	err = collimatoStore.AddWorkspaceUsers(workspace.ID, []string{admin.ID, member.ID}, []string{model.CollimatoWorkspaceAdminRoleId})
	if err != nil {
		t.Fatalf("add BI members: %v", err)
	}

	return twigexDataProject{
		app:       a,
		engine:    engine,
		database:  database,
		admin:     admin,
		member:    member,
		projectID: projectID,
		workspace: workspace.ID,
		taskTable: taskTable,
		tableID:   tableID,
	}
}

func createRealUser(t *testing.T, a *App, username, role string) model.User {
	t.Helper()

	created, err := a.Store.User.Create(model.NewUser{
		Email:    username + "@example.com",
		Username: username,
		Name:     username,
		LastName: "Test",
		Role:     role,
		Password: "not-used-here-1",
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	return *created
}

func offeredTitles(t *testing.T, project twigexDataProject) []string {
	t.Helper()

	tables, appErr := project.app.twigexDataTables(context.Background(), project.workspace)
	if appErr != nil {
		t.Fatalf("twigexDataTables: %v", appErr)
	}

	titles := []string{}
	for _, table := range tables {
		titles = append(titles, table.group+": "+table.title)
	}

	slices.Sort(titles)

	return titles
}

// Twigex data has no sharing rules of its own: anyone whose workspace role
// may build data models uses all of it, also from a project they are not an
// admin of.
func TestAnyoneWhoBuildsDataModelsMayUseAllTwigexData(t *testing.T) {
	project := newTwigexDataProject(t)
	ctx := context.Background()

	want := []string{
		"People: Group members",
		"People: Groups",
		"People: Users",
		"Spring launch: Launch plan",
		"Spring launch: Launch plan › Status",
	}

	offered := offeredTitles(t, project)
	for _, title := range want {
		if !slices.Contains(offered, title) {
			t.Errorf("want %q offered, got %v", title, offered)
		}
	}

	fromProject := model.Dataset{
		Name:         "tasks",
		SqlTable:     project.taskTable,
		ConnectionID: model.TwigexDataConnectionID,
		Dimensions:   []model.DatasetDimension{{Name: "name", SQL: "name", Type: "string"}},
	}

	_, appErr := project.app.SaveDataset(ctx, project.member, project.workspace, fromProject, false)
	if appErr != nil {
		t.Errorf("want a member who is not the project's admin able to save a dataset from it, got %v", appErr)
	}
}

func TestADatasetMadeFromAProjectTableAnswersFromItsRows(t *testing.T) {
	project := newTwigexDataProject(t)
	ctx := context.Background()

	chosen := map[string]any{model.TwigexDataConnectionID: map[string]any{project.taskTable: []any{}}}

	result, appErr := project.app.GenerateDatasets(ctx, project.admin, chosen, project.workspace)
	if appErr != nil {
		t.Fatalf("GenerateDatasets: %v", appErr)
	}

	if len(result.Created) != 1 {
		t.Fatalf("want one dataset made, got %+v", result)
	}

	datasetName := result.Created[0]

	file, err := project.app.Store.Collimato.GetWorkspaceFile(project.workspace, datasetName, model.CollimatoFileTypeDataset)
	if err != nil || file == nil {
		t.Fatalf("saved dataset: %v", err)
	}

	var saved model.Dataset
	if err := json.Unmarshal([]byte(*file.BuilderModel), &saved); err != nil {
		t.Fatal(err)
	}

	folders, appErr := project.app.workspaceFolders(ctx, project.workspace)
	if appErr != nil {
		t.Fatal(appErr)
	}

	if saved.Title != "Launch plan" || len(folders) != 1 || folders[0].Name != "Spring launch" || saved.FolderID != folders[0].ID {
		t.Errorf("want it titled Launch plan in the folder Spring launch, got %q in %q (folders %+v)", saved.Title, saved.FolderID, folders)
	}

	answer, err := project.engine.Query(ctx, project.workspace, model.DataQuery{Measures: []string{datasetName + ".count"}, Limit: 10})
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	if len(answer.Rows) != 1 || fmt.Sprint(answer.Rows[0][datasetName+".count"]) != "3" {
		t.Errorf("want 3 tasks counted, got %v", answer.Rows)
	}
}

func TestTheActivityLogCountsWhatPeopleDid(t *testing.T) {
	project := newTwigexDataProject(t)
	ctx := context.Background()

	actions := []string{model.ActivityFileUpload, model.ActivityFileUpload, model.ActivityTaskCreated}
	for _, action := range actions {
		_, err := project.database.Exec(
			"INSERT INTO activity (id, app, type, user_id, affected_user, item_id, parent_id, parameters, created_at) VALUES (?, 'test', ?, ?, ?, 'item', 'parent', '{\"name\":\"secret.pdf\"}', 1)",
			model.NewID(), action, project.member.ID, project.member.ID,
		)
		if err != nil {
			t.Fatalf("add activity: %v", err)
		}
	}

	chosen := map[string]any{model.TwigexDataConnectionID: map[string]any{"activity": []any{}}}

	result, appErr := project.app.GenerateDatasets(ctx, project.member, chosen, project.workspace)
	if appErr != nil || len(result.Created) != 1 {
		t.Fatalf("GenerateDatasets: %v, %+v", appErr, result)
	}

	datasetName := result.Created[0]
	query := model.DataQuery{
		Dimensions: []string{datasetName + ".type"},
		Measures:   []string{datasetName + ".count"},
		Filters:    []model.QueryFilter{{Member: datasetName + ".app", Operator: "equals", Values: []string{"test"}}},
		Limit:      10,
	}

	answer, err := project.engine.Query(ctx, project.workspace, query)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	counts := make(map[string]string)
	for _, row := range answer.Rows {
		counts[fmt.Sprint(row[datasetName+".type"])] = fmt.Sprint(row[datasetName+".count"])
	}

	if counts[model.ActivityFileUpload] != "2" || counts[model.ActivityTaskCreated] != "1" {
		t.Errorf("want 2 uploads and 1 task made, got %v", counts)
	}

	withParameters := model.Dataset{
		Name:         "activity_details",
		SqlTable:     "activity",
		ConnectionID: model.TwigexDataConnectionID,
		Dimensions:   []model.DatasetDimension{{Name: "parameters", SQL: "parameters", Type: "string"}},
	}

	_, appErr = project.app.SaveDataset(ctx, project.member, project.workspace, withParameters, false)
	if appErrorID(appErr) != "collimato.twigex_data.not_allowed" {
		t.Errorf("want the activity's parameters refused, got %v", appErr)
	}
}

func TestChatCountsMessagesPerChannelWithoutTheirText(t *testing.T) {
	project := newTwigexDataProject(t)
	ctx := context.Background()

	channels := map[string]int{"general": 2, "sales": 1}

	for name, messages := range channels {
		channelID := model.NewID()

		_, err := project.database.Exec(
			"INSERT INTO channels (id, type, display_name, name, msg_count, created_by, created_at, updated_at, deleted_at) VALUES (?, 'O', ?, ?, ?, ?, 1, 1, 0)",
			channelID, name, name, messages, project.member.ID,
		)
		if err != nil {
			t.Fatalf("add channel: %v", err)
		}

		for range messages {
			_, err := project.database.Exec(
				"INSERT INTO posts (id, user_id, channel_id, message, created_at, updated_at, deleted_at) VALUES (?, ?, ?, 'private words', 1, 1, 0)",
				model.NewID(), project.member.ID, channelID,
			)
			if err != nil {
				t.Fatalf("add message: %v", err)
			}
		}
	}

	chosen := map[string]any{model.TwigexDataConnectionID: map[string]any{"channels": []any{}, "posts": []any{}}}

	result, appErr := project.app.GenerateDatasets(ctx, project.member, chosen, project.workspace)
	if appErr != nil || len(result.Created) != 2 {
		t.Fatalf("GenerateDatasets: %v, %+v", appErr, result)
	}

	channelsDataset := collimato.DatasetNameForTable("channels")
	postsDataset := collimato.DatasetNameForTable("posts")

	join := DatasetEdit{
		AddJoins: []model.DatasetJoin{{Name: channelsDataset, Relationship: "many_to_one", ThisColumn: "channel_id", OtherColumn: "id"}},
	}

	if _, appErr := project.app.EditDataset(ctx, project.member, project.workspace, postsDataset, join); appErr != nil {
		t.Fatalf("join messages to channels: %v", appErr)
	}

	query := model.DataQuery{
		Dimensions: []string{channelsDataset + ".display_name"},
		Measures:   []string{postsDataset + ".count"},
		Limit:      10,
	}

	answer, err := project.engine.Query(ctx, project.workspace, query)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	counts := make(map[string]string)
	for _, row := range answer.Rows {
		counts[fmt.Sprint(row[channelsDataset+".display_name"])] = fmt.Sprint(row[postsDataset+".count"])
	}

	if counts["general"] != "2" || counts["sales"] != "1" {
		t.Errorf("want 2 messages in general and 1 in sales, got %v", counts)
	}

	withText := model.Dataset{
		Name:         "message_texts",
		SqlTable:     "posts",
		ConnectionID: model.TwigexDataConnectionID,
		Dimensions:   []model.DatasetDimension{{Name: "message", SQL: "message", Type: "string"}},
	}

	_, appErr = project.app.SaveDataset(ctx, project.member, project.workspace, withText, false)
	if appErrorID(appErr) != "collimato.twigex_data.not_allowed" {
		t.Errorf("want a message's text refused, got %v", appErr)
	}
}

func TestFilesAddUpSizesPerOwnerWithoutTheirNames(t *testing.T) {
	project := newTwigexDataProject(t)
	ctx := context.Background()

	sizes := map[string][]int64{project.member.ID: {100, 50}, project.admin.ID: {7}}

	for owner, ownerSizes := range sizes {
		for _, size := range ownerSizes {
			_, err := project.database.Exec(
				"INSERT INTO files (id, owner, parent, storage, name, displayname, size, type, is_folder, created_at, modified_at, deleted_at) VALUES (?, ?, 'root', 'test-drive', 'secret.pdf', 'secret.pdf', ?, 'application/pdf', 0, 1, 1, 0)",
				model.NewID(), owner, size,
			)
			if err != nil {
				t.Fatalf("add file: %v", err)
			}
		}
	}

	chosen := map[string]any{model.TwigexDataConnectionID: map[string]any{"files": []any{}}}

	result, appErr := project.app.GenerateDatasets(ctx, project.member, chosen, project.workspace)
	if appErr != nil || len(result.Created) != 1 {
		t.Fatalf("GenerateDatasets: %v, %+v", appErr, result)
	}

	datasetName := result.Created[0]
	measure := DatasetEdit{
		AddMeasures: []model.DatasetMeasure{{Name: "total_size", Type: "sum", SQL: "size"}},
	}

	if _, appErr := project.app.EditDataset(ctx, project.member, project.workspace, datasetName, measure); appErr != nil {
		t.Fatalf("add a total size: %v", appErr)
	}

	query := model.DataQuery{
		Dimensions: []string{datasetName + ".owner"},
		Measures:   []string{datasetName + ".total_size"},
		Filters:    []model.QueryFilter{{Member: datasetName + ".storage", Operator: "equals", Values: []string{"test-drive"}}},
		Limit:      10,
	}

	answer, err := project.engine.Query(ctx, project.workspace, query)
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	totals := make(map[string]string)
	for _, row := range answer.Rows {
		totals[fmt.Sprint(row[datasetName+".owner"])] = fmt.Sprint(row[datasetName+".total_size"])
	}

	if totals[project.member.ID] != "150" || totals[project.admin.ID] != "7" {
		t.Errorf("want 150 bytes for anna and 7 for boss, got %v", totals)
	}

	byKind := model.DataQuery{
		Dimensions: []string{datasetName + ".is_folder"},
		Measures:   []string{datasetName + ".count"},
		Filters:    []model.QueryFilter{{Member: datasetName + ".storage", Operator: "equals", Values: []string{"test-drive"}}},
		Limit:      10,
	}

	kinds, err := project.engine.Query(ctx, project.workspace, byKind)
	if err != nil {
		t.Fatalf("Query by kind: %v", err)
	}

	if len(kinds.Rows) != 1 || fmt.Sprint(kinds.Rows[0][datasetName+".count"]) != "3" {
		t.Errorf("want the 3 files counted as not folders, got %v", kinds.Rows)
	}

	withNames := model.Dataset{
		Name:         "file_names",
		SqlTable:     "files",
		ConnectionID: model.TwigexDataConnectionID,
		Dimensions:   []model.DatasetDimension{{Name: "displayname", SQL: "displayname", Type: "string"}},
	}

	_, appErr = project.app.SaveDataset(ctx, project.member, project.workspace, withNames, false)
	if appErrorID(appErr) != "collimato.twigex_data.not_allowed" {
		t.Errorf("want file names refused, got %v", appErr)
	}
}

func TestTwigexDataRefusesWhatItDoesNotAllow(t *testing.T) {
	project := newTwigexDataProject(t)
	ctx := context.Background()

	emails := model.Dataset{
		Name:         "people",
		SqlTable:     "users",
		ConnectionID: model.TwigexDataConnectionID,
		Dimensions: []model.DatasetDimension{
			{Name: "name", SQL: "name", Type: "string"},
			{Name: "email", SQL: "email", Type: "string"},
			{Name: "secret", SQL: "(SELECT password FROM users LIMIT 1)", Type: "string", Custom: true},
		},
	}

	_, appErr := project.app.SaveDataset(ctx, project.admin, project.workspace, emails, false)
	if appErrorID(appErr) != "collimato.twigex_data.not_allowed" {
		t.Errorf("want the email column and the SQL refused, got %v", appErr)
	}

	connection, err := project.engine.openConnection(twigexDataConnection)
	if err != nil {
		t.Fatalf("open Twigex data: %v", err)
	}

	_, err = connection.ExecContext(ctx, "UPDATE users SET name = 'changed'")
	if err == nil || !strings.Contains(strings.ToUpper(err.Error()), "READ ONLY") {
		t.Errorf("want the Twigex data connection refused a write as read-only, got %v", err)
	}

	var unchanged int
	if err := project.database.QueryRow("SELECT COUNT(*) FROM users WHERE name = 'changed'").Scan(&unchanged); err != nil || unchanged != 0 {
		t.Errorf("users were changed: %d, %v", unchanged, err)
	}
}

func TestTablesWhereSomeoneSeesOnlyTheirOwnTasksAreOfferedToo(t *testing.T) {
	project := newTwigexDataProject(t)

	roles, err := project.app.Store.Workspace.GetRoles(project.projectID)
	if err != nil || len(roles) == 0 {
		t.Fatalf("project roles: %v", err)
	}

	limited := roles[len(roles)-1]
	limited.Permissions = append(limited.Permissions, model.PermissionShowAssignedTasksOnly)

	if err := project.app.Store.Workspace.UpdateRole(project.projectID, &limited); err != nil {
		t.Fatalf("UpdateRole: %v", err)
	}

	if !slices.Contains(offeredTitles(t, project), "Spring launch: Launch plan") {
		t.Error("want the table offered although a project role sees only its own tasks")
	}
}

func TestAnAgentJoinsProjectTablesAndMakesAView(t *testing.T) {
	project := newTwigexDataProject(t)
	ctx := context.Background()
	a := project.app
	admin := project.admin

	statusTable := linkedStatusTable(t, project.database, project.tableID)

	var statusIDs []string
	rows, err := project.database.Query("SELECT id FROM `" + statusTable + "` ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		statusIDs = append(statusIDs, id)
	}
	rows.Close()

	if len(statusIDs) < 2 {
		t.Fatalf("want the table's statuses, got %v", statusIDs)
	}

	_, err = project.database.Exec("UPDATE `"+project.taskTable+"` SET status = ? WHERE name <> 'Send invitations'", statusIDs[0])
	if err != nil {
		t.Fatal(err)
	}

	_, err = project.database.Exec("UPDATE `"+project.taskTable+"` SET status = ? WHERE name = 'Send invitations'", statusIDs[1])
	if err != nil {
		t.Fatal(err)
	}

	listing, err := a.listDatabaseTablesTool().Run(ctx, admin, fmt.Sprintf(`{"workspace_id":%q,"table":"Launch plan"}`, project.workspace))
	if err != nil {
		t.Fatalf("list_database_tables: %v", err)
	}

	if !strings.Contains(listing, "→ "+statusTable+".id") {
		t.Errorf("want the status column shown pointing to its table, got %s", listing)
	}

	runAgentTool(t, a.createDatasetsFromTablesTool(), admin, fmt.Sprintf(`{"workspace_id":%q,"connection_id":"twigex","tables":[%q,%q]}`, project.workspace, project.taskTable, statusTable))

	join := fmt.Sprintf(`{"workspace_id":%q,"dataset":%q,"add_joins":[{"dataset":%q,"column":"status","other_column":"id","relationship":"many_to_one"}],"add_measures":[{"name":"named","type":"distinct_count","column":"name"}]}`, project.workspace, project.taskTable, statusTable)
	runAgentTool(t, a.editDatasetTool(), admin, join)

	answer, err := project.engine.Query(ctx, project.workspace, model.DataQuery{
		Dimensions: []string{statusTable + ".name"},
		Measures:   []string{project.taskTable + ".count"},
		Limit:      10,
	})
	if err != nil {
		t.Fatalf("query across the join: %v", err)
	}

	counts := []string{}
	for _, row := range answer.Rows {
		counts = append(counts, fmt.Sprint(row[project.taskTable+".count"]))
	}

	slices.Sort(counts)
	if !slices.Equal(counts, []string{"1", "2"}) {
		t.Errorf("want 2 and 1 tasks per status, got %v", answer.Rows)
	}

	view := fmt.Sprintf(`{"workspace_id":%q,"name":"launch_overview","title":"Launch overview","parts":[{"path":%q,"fields":["name","count"]},{"path":%q,"fields":["name"],"prefix":true}]}`,
		project.workspace, project.taskTable, project.taskTable+"."+statusTable)
	runAgentTool(t, a.createViewTool(), admin, view)

	answer, err = project.engine.Query(ctx, project.workspace, model.DataQuery{Measures: []string{"launch_overview.count"}, Limit: 10})
	if err != nil {
		t.Fatalf("query the view: %v", err)
	}

	if len(answer.Rows) != 1 || fmt.Sprint(answer.Rows[0]["launch_overview.count"]) != "3" {
		t.Errorf("want 3 tasks through the view, got %v", answer.Rows)
	}

	runAgentTool(t, a.editViewTool(), admin, fmt.Sprintf(`{"workspace_id":%q,"view":"launch_overview","add_parts":[{"path":%q,"fields":["due_date"]}]}`, project.workspace, project.taskTable))

	fieldList, appErr := a.QueryEngine.FieldList(ctx, project.workspace)
	if appErr != nil {
		t.Fatal(appErr)
	}

	viewKeys := []string{}
	for _, source := range fieldList.Datasets {
		if source.Name != "launch_overview" {
			continue
		}

		for _, field := range source.Fields {
			viewKeys = append(viewKeys, field.Key)
		}
	}

	if !slices.Contains(viewKeys, "launch_overview.due_date") || !slices.Contains(viewKeys, "launch_overview.name") {
		t.Errorf("want the view's fields kept and due_date added, got %v", viewKeys)
	}

	_, err = a.editDatasetTool().Run(ctx, admin, fmt.Sprintf(`{"workspace_id":%q,"dataset":%q,"remove_joins":[%q]}`, project.workspace, project.taskTable, statusTable))
	if err == nil || !strings.Contains(err.Error(), "datamodel.join_used_by_view") {
		t.Errorf("want a join the view follows kept, got %v", err)
	}

	_, err = a.editDatasetTool().Run(ctx, admin, fmt.Sprintf(`{"workspace_id":%q,"dataset":"users","add_fields":["password"]}`, project.workspace))
	if err == nil {
		t.Error("want a column outside what is allowed refused")
	}

	_, err = a.editDatasetTool().Run(ctx, admin, fmt.Sprintf(`{"workspace_id":%q,"dataset":%q,"add_fields":["password"]}`, project.workspace, project.taskTable))
	if err == nil || !strings.Contains(err.Error(), "datamodel.column_not_found") {
		t.Errorf("want an unknown column refused, got %v", err)
	}
}

func TestADeletedProjectColumnRemovesOnlyItsField(t *testing.T) {
	project := newTwigexDataProject(t)
	ctx := context.Background()

	_, err := project.database.Exec("ALTER TABLE `" + project.taskTable + "` ADD COLUMN c_budget DECIMAL(20,2)")
	if err != nil {
		t.Fatal(err)
	}

	fieldID := model.NewID()

	_, err = project.database.Exec(
		"INSERT INTO workspace_fields (id, workspace_id, table_id, field_name, field_display_name, field_type, created_at) VALUES (?, ?, ?, 'c_budget', 'Budget', 'decimal', 1)",
		fieldID, project.projectID, project.tableID)
	if err != nil {
		t.Fatal(err)
	}

	chosen := map[string]any{model.TwigexDataConnectionID: map[string]any{project.taskTable: []any{}}}
	if _, appErr := project.app.GenerateDatasets(ctx, project.admin, chosen, project.workspace); appErr != nil {
		t.Fatalf("GenerateDatasets: %v", appErr)
	}

	if _, err := project.database.Exec("UPDATE workspace_fields SET deleted_at = 1 WHERE id = ?", fieldID); err != nil {
		t.Fatal(err)
	}

	fieldList, err := project.engine.FieldList(ctx, project.workspace)
	if err != nil {
		t.Fatal(err)
	}

	if len(fieldList.ModelErrors) > 0 {
		t.Fatalf("want the dataset still usable, got %+v", fieldList.ModelErrors)
	}

	for _, source := range fieldList.Datasets {
		for _, field := range source.Fields {
			if strings.HasSuffix(field.Key, ".c_budget") {
				t.Errorf("want the deleted column's field gone, found %s", field.Key)
			}
		}
	}

	answer, err := project.engine.Query(ctx, project.workspace, model.DataQuery{Measures: []string{project.taskTable + ".count"}, Limit: 10})
	if err != nil {
		t.Fatalf("Query: %v", err)
	}

	if fmt.Sprint(answer.Rows[0][project.taskTable+".count"]) != "3" {
		t.Errorf("want 3 tasks counted, got %v", answer.Rows)
	}
}
