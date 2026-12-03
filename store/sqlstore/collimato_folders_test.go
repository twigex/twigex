// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"

	"github.com/twigex/twigex/model"
)

func TestCollimatoFoldersRoundTrip(t *testing.T) {
	db := requireDB(t)
	cleanTables(t, "collimato_workspaces", "collimato_folders")
	repo := &collimatoRepository{Db: db}

	workspaceID := seedCollimatoWorkspace(t, db)
	otherWorkspaceID := seedCollimatoWorkspace(t, db)

	shop, err := repo.CreateFolder(context.Background(), model.CollimatoFolder{WorkspaceID: workspaceID, Name: "Shop", CreatedBy: "u1"})
	if err != nil {
		t.Fatalf("CreateFolder: %v", err)
	}

	sales, err := repo.CreateFolder(context.Background(), model.CollimatoFolder{WorkspaceID: workspaceID, ParentID: shop.ID, Name: "Sales", CreatedBy: "u1"})
	if err != nil {
		t.Fatalf("CreateFolder inside: %v", err)
	}

	_, err = repo.CreateFolder(context.Background(), model.CollimatoFolder{WorkspaceID: workspaceID, Name: "shop", CreatedBy: "u1"})
	if !errors.Is(err, model.ErrCollimatoFolderNameTaken) {
		t.Errorf("want a second folder named shop at the top refused as a taken name, got %v", err)
	}

	if _, err := repo.CreateFolder(context.Background(), model.CollimatoFolder{WorkspaceID: otherWorkspaceID, Name: "Shop", CreatedBy: "u1"}); err != nil {
		t.Errorf("want the same name allowed in another workspace, got %v", err)
	}

	sales.Name = "Sales 2026"
	sales.ParentID = ""

	if err := repo.UpdateFolder(context.Background(), *sales); err != nil {
		t.Fatalf("UpdateFolder: %v", err)
	}

	folders, err := repo.GetFolders(context.Background(), workspaceID)
	if err != nil {
		t.Fatalf("GetFolders: %v", err)
	}

	if len(folders) != 2 || folders[0].Name != "Sales 2026" || folders[0].ParentID != "" || folders[1].Name != "Shop" {
		t.Errorf("want Sales 2026 moved to the top and Shop, sorted by name, got %+v", folders)
	}

	if err := repo.DeleteFolder(context.Background(), workspaceID, shop.ID); err != nil {
		t.Fatalf("DeleteFolder: %v", err)
	}

	if err := repo.DeleteWorkspace(workspaceID); err != nil {
		t.Fatalf("DeleteWorkspace: %v", err)
	}

	if n := countCollimatoRows(t, "collimato_folders", workspaceID); n != 0 {
		t.Errorf("the deleted workspace still has %d folders", n)
	}

	if n := countCollimatoRows(t, "collimato_folders", otherWorkspaceID); n != 1 {
		t.Errorf("the other workspace has %d folders, want 1", n)
	}
}

func TestMovingTwoCollimatoFoldersIntoEachOtherAtOnceLetsOnlyOneThrough(t *testing.T) {
	db := requireDB(t)
	cleanTables(t, "collimato_workspaces", "collimato_folders")
	repo := &collimatoRepository{Db: db}

	workspaceID := seedCollimatoWorkspace(t, db)

	first, err := repo.CreateFolder(context.Background(), model.CollimatoFolder{WorkspaceID: workspaceID, Name: "A", CreatedBy: "u1"})
	if err != nil {
		t.Fatal(err)
	}

	second, err := repo.CreateFolder(context.Background(), model.CollimatoFolder{WorkspaceID: workspaceID, Name: "B", CreatedBy: "u1"})
	if err != nil {
		t.Fatal(err)
	}

	for range 10 {
		mustExec(t, "UPDATE collimato_folders SET parent_id = '' WHERE workspace_id = ?", workspaceID)

		moves := []model.CollimatoFolder{
			{ID: first.ID, WorkspaceID: workspaceID, ParentID: second.ID, Name: "A"},
			{ID: second.ID, WorkspaceID: workspaceID, ParentID: first.ID, Name: "B"},
		}

		var wg sync.WaitGroup
		errs := make([]error, len(moves))

		for position, move := range moves {
			wg.Add(1)

			go func() {
				defer wg.Done()
				errs[position] = repo.UpdateFolder(context.Background(), move)
			}()
		}

		wg.Wait()

		loops := 0
		for _, err := range errs {
			switch {
			case errors.Is(err, model.ErrCollimatoFolderLoop):
				loops++
			case err != nil:
				t.Fatal(err)
			}
		}

		if loops != 1 {
			t.Fatalf("%d of the two moves were refused, want one", loops)
		}
	}
}

func TestOnlyAnEmptyCollimatoFolderIsDeleted(t *testing.T) {
	db := requireDB(t)
	cleanTables(t, "collimato_workspaces", "collimato_folders", "collimato_workspace_files")
	repo := &collimatoRepository{Db: db}

	workspaceID := seedCollimatoWorkspace(t, db)

	shop, err := repo.CreateFolder(context.Background(), model.CollimatoFolder{WorkspaceID: workspaceID, Name: "Shop", CreatedBy: "u1"})
	if err != nil {
		t.Fatal(err)
	}

	sales, err := repo.CreateFolder(context.Background(), model.CollimatoFolder{WorkspaceID: workspaceID, ParentID: shop.ID, Name: "Sales", CreatedBy: "u1"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := repo.CreateFolder(context.Background(), model.CollimatoFolder{WorkspaceID: workspaceID, ParentID: "missing", Name: "Lost", CreatedBy: "u1"}); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("want a folder inside a missing folder refused, got %v", err)
	}

	stores := `{"name":"stores","folder_id":"` + sales.ID + `","sql_table":"stores"}`
	mustExec(t,
		`INSERT INTO collimato_workspace_files (id, workspace_id, name, file_type, content, encrypted, created_at, updated_at, builder_model)
		 VALUES ('f1', ?, 'stores', 'dataset', '', 0, 1, 1, ?)`,
		workspaceID, stores)

	if err := repo.DeleteFolder(context.Background(), workspaceID, shop.ID); !errors.Is(err, model.ErrCollimatoFolderNotEmpty) {
		t.Errorf("want a folder with a folder in it kept, got %v", err)
	}

	if err := repo.DeleteFolder(context.Background(), workspaceID, sales.ID); !errors.Is(err, model.ErrCollimatoFolderNotEmpty) {
		t.Errorf("want a folder with a dataset in it kept, got %v", err)
	}

	moved := `{"name":"stores","sql_table":"stores"}`
	if err := repo.ChangeBuilderModels(context.Background(), workspaceID, []model.BuilderModelChange{{FileID: "f1", Old: stores, New: moved}}); err != nil {
		t.Fatalf("ChangeBuilderModels: %v", err)
	}

	if err := repo.DeleteFolder(context.Background(), workspaceID, sales.ID); err != nil {
		t.Errorf("want the emptied folder deleted, got %v", err)
	}
}

func TestChangingABuilderModelNeverUndoesAnotherChange(t *testing.T) {
	db := requireDB(t)
	cleanTables(t, "collimato_workspaces", "collimato_workspace_files")
	repo := &collimatoRepository{Db: db}

	workspaceID := seedCollimatoWorkspace(t, db)

	read := `{"name":"stores","title":"stores"}`
	mustExec(t,
		`INSERT INTO collimato_workspace_files (id, workspace_id, name, file_type, content, encrypted, created_at, updated_at, builder_model)
		 VALUES ('f1', ?, 'stores', 'dataset', '', 0, 1, 1, ?)`,
		workspaceID, read)

	// Someone saves a change only in case, which the column's collation
	// alone would not tell apart.
	savedMeanwhile := `{"name":"stores","title":"Stores"}`
	mustExec(t, "UPDATE collimato_workspace_files SET builder_model = ? WHERE id = 'f1'", savedMeanwhile)

	change := model.BuilderModelChange{FileID: "f1", Old: read, New: `{"name":"stores","title":"stores","folder_id":"x"}`}

	if err := repo.ChangeBuilderModels(context.Background(), workspaceID, []model.BuilderModelChange{change}); !errors.Is(err, model.ErrDataModelChanged) {
		t.Fatalf("want the change refused, got %v", err)
	}

	var saved string
	if err := testDB.QueryRow("SELECT builder_model FROM collimato_workspace_files WHERE id = 'f1'").Scan(&saved); err != nil {
		t.Fatal(err)
	}

	if saved != savedMeanwhile {
		t.Errorf("the change saved meanwhile was undone: %s", saved)
	}

	if err := repo.ChangeBuilderModels(context.Background(), "other-workspace", []model.BuilderModelChange{{FileID: "f1", Old: savedMeanwhile, New: "{}"}}); !errors.Is(err, model.ErrDataModelChanged) {
		t.Errorf("want another workspace's model left alone, got %v", err)
	}
}
