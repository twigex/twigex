// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"testing"

	"github.com/twigex/twigex/config"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/store"
)

type fakeToolFileStore struct {
	store.FileStore
	files map[string]model.File
}

func (f *fakeToolFileStore) Get(id string) (*model.File, error) {
	file, found := f.files[id]
	if !found {
		return nil, nil
	}

	return &file, nil
}

func (f *fakeToolFileStore) ResolveEffectiveShare(ctx context.Context, userID string, fileID string) ([]model.File, error) {
	return nil, nil
}

func newFileToolTestApp() *App {
	files := &fakeToolFileStore{
		files: map[string]model.File{
			"drive-a": {ID: "drive-a", Owner: "user-a", Type: agentDriveFileType},
			"drive-b": {ID: "drive-b", Owner: "user-b", Type: agentDriveFileType},
		},
	}

	return &App{
		Store: store.Store{File: files},
		ConfigStore: config.ConfigStore{
			Config: &model.ServerConfig{
				SqlSettings: model.SqlSettings{QueryTimeout: model.NewInt(25)},
			},
		},
	}
}

func TestAgentCannotOpenSomeoneElsesDrive(t *testing.T) {
	a := newFileToolTestApp()

	_, err := a.openFileForAgent(chatReader(), "drive-b")
	if !errors.Is(err, errAgentToolNotFound) {
		t.Fatalf("want not found for another user's drive, got %v", err)
	}
}

func TestAgentCanEditInOwnDrive(t *testing.T) {
	a := newFileToolTestApp()

	drive, err := a.openFileForAgent(chatReader(), "drive-a")
	if err != nil {
		t.Fatalf("openFileForAgent: %v", err)
	}

	if !drive.AccessLevel.CanEdit() {
		t.Errorf("want the user able to create folders in their own drive")
	}
}

func TestAgentMissingFileIsNotFound(t *testing.T) {
	a := newFileToolTestApp()

	_, err := a.openFileForAgent(chatReader(), "missing")
	if !errors.Is(err, errAgentToolNotFound) {
		t.Fatalf("want not found, got %v", err)
	}
}
