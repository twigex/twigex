// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"slices"
	"strings"
	"testing"

	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/queryengine"
)

func TestTwigexDataReachesTheDatabaseAsTheServerDoes(t *testing.T) {
	cases := []struct {
		dataSource string
		want       queryengine.ConnectionSettings
	}{
		{
			dataSource: "twigex:secret@tcp(db.internal:3307)/twigex?parseTime=true",
			want: queryengine.ConnectionSettings{
				DatabaseType: queryengine.DatabaseMySQL, Host: "db.internal", Port: "3307",
				Database: "twigex", User: "twigex", Password: "secret", SSLMode: queryengine.SSLModeDisable,
			},
		},
		{
			dataSource: "twigex:secret@unix(/run/mysqld/mysqld.sock)/twigex",
			want: queryengine.ConnectionSettings{
				DatabaseType: queryengine.DatabaseMySQL, Socket: "/run/mysqld/mysqld.sock",
				Database: "twigex", User: "twigex", Password: "secret", SSLMode: queryengine.SSLModeDisable,
			},
		},
		{
			dataSource: "twigex:secret@tcp(db.internal:3306)/twigex?tls=true",
			want: queryengine.ConnectionSettings{
				DatabaseType: queryengine.DatabaseMySQL, Host: "db.internal", Port: "3306",
				Database: "twigex", User: "twigex", Password: "secret", SSLMode: queryengine.SSLModeVerifyFull,
			},
		},
		{
			dataSource: "twigex:secret@tcp(db.internal:3306)/twigex?tls=preferred",
			want: queryengine.ConnectionSettings{
				DatabaseType: queryengine.DatabaseMySQL, Host: "db.internal", Port: "3306",
				Database: "twigex", User: "twigex", Password: "secret", SSLMode: queryengine.SSLModeRequire,
			},
		},
	}

	for _, testCase := range cases {
		settings, err := twigexDataSettings(model.SqlSettings{DataSource: model.NewString(testCase.dataSource)})
		if err != nil {
			t.Errorf("%s: %v", testCase.dataSource, err)
			continue
		}

		if settings != testCase.want {
			t.Errorf("%s:\nwant %+v\ngot  %+v", testCase.dataSource, testCase.want, settings)
		}
	}
}

func projectCatalog() *model.ProjectCatalog {
	return &model.ProjectCatalog{
		Projects: []model.CatalogProject{{ID: "p1", Title: "Marketing"}},
		Tables: []model.CatalogTable{
			{ID: "t1", ProjectID: "p1", Name: "AbCd_t1", DisplayName: "Campaigns"},
			{ID: "s1", ProjectID: "p1", Name: "AbCd_s1", SingleSelect: true, ParentTableID: "t1"},
			{ID: "o1", ProjectID: "p1", Name: "AbCd_o1", SingleSelect: true},
			{ID: "l1", ProjectID: "p1", Name: "AbCd_l1", Linked: true, ParentTableID: "t2"},
			{ID: "t2", ProjectID: "p1", Name: "AbCd_t2", DisplayName: "Clients"},
			{ID: "gone", ProjectID: "deleted-project", Name: "Old_t1", DisplayName: "Old"},
		},
		Fields: []model.CatalogField{
			{TableID: "t1", Name: "c1", DisplayName: "Budget", Type: "decimal"},
			{TableID: "t1", Name: "c2", DisplayName: "Channel", Type: "single select"},
			{TableID: "t1", Name: "c3", DisplayName: "Total", Type: "calculations"},
			{TableID: "t1", Name: "c4", DisplayName: "Related", Type: "link"},
		},
		Relationships: []model.CatalogRelationship{
			{TableID: "t1", LinkedTableID: "s1", FieldName: "status"},
			{TableID: "t1", LinkedTableID: "o1", FieldName: "c2"},
			{TableID: "t1", LinkedTableID: "l1", FieldName: "c4"},
		},
	}
}

func TestTheCatalogNamesEveryTableAsTheProjectDoes(t *testing.T) {
	tables := twigexDataCatalog(projectCatalog())

	byName := make(map[string]twigexDataTable)
	for _, table := range tables {
		byName[table.name] = table
	}

	wantTitles := map[string]string{
		"AbCd_t1": "Campaigns",
		"AbCd_s1": "Campaigns › Status",
		"AbCd_o1": "Campaigns › Channel",
		"AbCd_l1": "Campaigns › Related links",
		"users":   "Users",
	}

	for name, want := range wantTitles {
		if byName[name].title != want {
			t.Errorf("%s: want %q, got %q", name, want, byName[name].title)
		}
	}

	if _, found := byName["Old_t1"]; found {
		t.Error("a table of a deleted project is offered")
	}

	campaigns := byName["AbCd_t1"]
	if campaigns.group != "Marketing" || byName["AbCd_o1"].group != "Marketing" {
		t.Errorf("want the tables grouped under Marketing, got %+v", campaigns)
	}

	var customColumns []string
	for _, column := range campaigns.columns {
		if column.name == "c1" || column.name == "c2" || column.name == "c3" || column.name == "c4" {
			customColumns = append(customColumns, column.name+" "+column.title+" "+column.builderType)
		}
	}

	want := []string{"c1 Budget number", "c2 Channel string"}
	if !slices.Equal(customColumns, want) {
		t.Errorf("want only the custom columns holding plain values, got %v", customColumns)
	}

	pointers := make(map[string]string)
	for _, column := range campaigns.columns {
		if column.pointsTo != "" {
			pointers[column.name] = column.pointsTo
		}
	}

	wantPointers := map[string]string{
		"status":         "AbCd_s1",
		"c2":             "AbCd_o1",
		"assignee":       "users",
		"created_by":     "users",
		"parent_task_id": "AbCd_t1",
	}

	if len(pointers) != len(wantPointers) {
		t.Errorf("want pointers %v, got %v", wantPointers, pointers)
	}

	for column, want := range wantPointers {
		if pointers[column] != want {
			t.Errorf("%s: want it to point to %s, got %q", column, want, pointers[column])
		}
	}

	users := twigexDataAllowedTables(tables)["users"]
	if slices.Contains(users, "password") || slices.Contains(users, "email") || !slices.Contains(users, "username") {
		t.Errorf("want users without password or email, got %v", users)
	}

	activity := twigexDataAllowedTables(tables)["activity"]
	if slices.Contains(activity, "parameters") || !slices.Contains(activity, "type") || !slices.Contains(activity, "created_at") {
		t.Errorf("want the activity log without its parameters, got %v", activity)
	}

	activityLog := byName["activity"]
	if activityLog.group != "Activity" {
		t.Errorf("want the activity log in its own group, got %q", activityLog.group)
	}

	for _, column := range activityLog.columns {
		if column.name == "user_id" && column.pointsTo != "users" {
			t.Errorf("want the activity log's user to point to users, got %q", column.pointsTo)
		}
	}

	allowed := twigexDataAllowedTables(tables)

	if slices.Contains(allowed["posts"], "message") || !slices.Contains(allowed["posts"], "created_at") {
		t.Errorf("want messages without their text, got %v", allowed["posts"])
	}

	if slices.Contains(allowed["channels"], "header") || slices.Contains(allowed["channels"], "description") {
		t.Errorf("want channels without their header or description, got %v", allowed["channels"])
	}

	if slices.Contains(allowed["channel_members"], "last_viewed_at") || slices.Contains(allowed["channel_members"], "notify_props") {
		t.Errorf("want channel members without what they read or their settings, got %v", allowed["channel_members"])
	}

	wantChatPointers := map[string]string{
		"posts.channel_id":           "channels",
		"posts.user_id":              "users",
		"posts.reply_id":             "posts",
		"channel_members.channel_id": "channels",
		"channel_members.user_id":    "users",
		"channels.created_by":        "users",
	}

	for key, want := range wantChatPointers {
		tableName, columnName, _ := strings.Cut(key, ".")

		got := ""
		for _, column := range byName[tableName].columns {
			if column.name == columnName {
				got = column.pointsTo
			}
		}

		if got != want {
			t.Errorf("%s: want it to point to %s, got %q", key, want, got)
		}

		if byName[tableName].group != "Chat" {
			t.Errorf("want %s in the Chat group, got %q", tableName, byName[tableName].group)
		}
	}

	files := allowed["files"]
	for _, private := range []string{"name", "displayname", "lock_owner"} {
		if slices.Contains(files, private) {
			t.Errorf("want files without %s, got %v", private, files)
		}
	}

	if !slices.Contains(files, "size") || byName["files"].group != "Files" {
		t.Errorf("want files with their size in the Files group, got %v in %q", files, byName["files"].group)
	}

	if _, found := allowed["storages"]; found {
		t.Error("want the drives' settings left out")
	}
}

func TestLongProjectNamesAreShortenedForTitlesAndFolders(t *testing.T) {
	long := strings.Repeat("ā", maxDataModelTitleLength+20)

	if got := shortenTo(long, maxDataModelTitleLength); len([]rune(got)) != maxDataModelTitleLength {
		t.Errorf("want %d characters, got %d", maxDataModelTitleLength, len([]rune(got)))
	}

	if got := shortenTo("Tasks", maxDataModelTitleLength); got != "Tasks" {
		t.Errorf("want a short title kept, got %q", got)
	}

	dataset := twigexDataset("t1", twigexDataTable{name: "t1", title: long}, "")
	if len([]rune(dataset.Title)) > maxDataModelTitleLength {
		t.Errorf("want the dataset's title shortened, got %d characters", len([]rune(dataset.Title)))
	}
}

func TestALinksTableShowsWhichTasksItConnects(t *testing.T) {
	tables := twigexDataCatalog(projectCatalog())

	var links twigexDataTable
	for _, table := range tables {
		if table.name == "AbCd_l1" {
			links = table
		}
	}

	pointers := make(map[string]string)
	for _, column := range links.columns {
		pointers[column.name] = column.pointsTo
	}

	if pointers["table_item_id"] != "AbCd_t1" || pointers["parent_table_item_id"] != "AbCd_t2" {
		t.Errorf("want the task with the link column and the task it links to, got %v", pointers)
	}

	if pointers["table_id"] != "" || pointers["parent_table_id"] != "" {
		t.Errorf("want no pointer on the columns naming tables, got %v", pointers)
	}

	for _, column := range linkColumns {
		if column.pointsTo != "" {
			t.Error("the shared link columns were changed")
		}
	}
}
