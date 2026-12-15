// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"cmp"
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/tlog"
)

const (
	agentDriveFileType       = "cloud#drive"
	agentFileReadMaxBytes    = 200 * 1024
	agentFileTextMaxLength   = 20000
	agentFolderListMaxLength = 200
)

type agentSharedFile struct {
	agentFile
	Owner  string `json:"owner"`
	Access string `json:"access"`
}

var agentReadableFileExtensions = []string{".txt", ".md", ".csv", ".json", ".log", ".xml", ".yaml", ".yml", ".html"}

type agentFile struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	IsFolder bool   `json:"is_folder"`
	Size     int64  `json:"size,omitempty"`
	Modified string `json:"modified,omitempty"`
}

func (a *App) agentFileTools() []agentTool {
	return []agentTool{
		{tool: a.listMyDrivesTool(), onByDefault: true},
		{tool: a.listSharedWithMeTool(), onByDefault: true},
		{tool: a.listFolderTool(), onByDefault: true},
		{tool: a.getFileInfoTool(), onByDefault: true},
		{tool: a.readFileTextTool(), onByDefault: false},
		{tool: a.createFolderTool(), onByDefault: false, changesData: true},
	}
}

func agentFileFrom(file model.File, location *time.Location) agentFile {
	return agentFile{
		ID:       file.ID,
		Name:     file.DisplayName,
		IsFolder: file.IsFolder || file.Type == agentDriveFileType,
		Size:     file.Size,
		Modified: agentTimeFromSeconds(file.Modified, location),
	}
}

func (a *App) openFileForAgent(user model.User, fileID string) (*model.File, error) {
	file, appErr := a.HasPermission(fileID, user)
	if appErr != nil {
		return nil, errAgentToolNotFound
	}

	return file, nil
}

func (a *App) listMyDrivesTool() agentFuncTool {
	return newAgentTool(
		"list_my_drives",
		"Lists the user's own file drives (their top folders), with ids. Start here to browse files.",
		objectSchema(map[string]any{}),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.FilePermissions.PermissionViewFiles)
			if err != nil {
				return "", err
			}

			drives, appErr := a.GetUserDrives(user)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			result := []agentFile{}

			for _, drive := range drives {
				result = append(result, agentFileFrom(drive, agentClockOf(ctx, user).location))
			}

			return toolOutput(result)
		},
	)
}

func (a *App) listSharedWithMeTool() agentFuncTool {
	return newAgentTool(
		"list_shared_with_me",
		"Lists the files and folders other people shared with the user, newest first, with each one's owner and whether the user can view, edit or manage it.",
		objectSchema(map[string]any{}),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.FilePermissions.PermissionViewFiles)
			if err != nil {
				return "", err
			}

			shared, appErr := a.GetSharedFiles(user.ID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			slices.SortFunc(shared, func(first, second model.File) int {
				return cmp.Compare(second.Modified, first.Modified)
			})

			if len(shared) > agentFolderListMaxLength {
				shared = shared[:agentFolderListMaxLength]
			}

			ownerIDs := []string{}

			for _, file := range shared {
				ownerIDs = append(ownerIDs, file.Owner)
			}

			owners := a.agentUserNames(ownerIDs)
			location := agentClockOf(ctx, user).location
			result := []agentSharedFile{}

			for _, file := range shared {
				result = append(result, agentSharedFile{
					agentFile: agentFileFrom(file, location),
					Owner:     owners[file.Owner],
					Access:    file.AccessLevel.String(),
				})
			}

			return toolOutput(result)
		},
	)
}

func (a *App) listFolderTool() agentFuncTool {
	type input struct {
		FolderID string `json:"folder_id"`
	}

	return newAgentTool(
		"list_folder",
		"Lists the files and folders inside a folder or drive the user can open.",
		objectSchema(map[string]any{
			"folder_id": textField("The folder or drive id from list_my_drives, list_shared_with_me or an earlier list_folder."),
		}, "folder_id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.FilePermissions.PermissionViewFiles)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			folderID, err := requireToolText(values.FolderID, "folder_id")
			if err != nil {
				return "", err
			}

			_, err = a.openFileForAgent(user, folderID)
			if err != nil {
				return "", err
			}

			children, appErr := a.GetUserFiles(user, folderID)
			if appErr != nil {
				return "", errAgentToolNotFound
			}

			result := []agentFile{}

			for _, child := range children {
				if len(result) >= agentFolderListMaxLength {
					break
				}

				result = append(result, agentFileFrom(child, agentClockOf(ctx, user).location))
			}

			return toolOutput(result)
		},
	)
}

func (a *App) getFileInfoTool() agentFuncTool {
	type input struct {
		FileID string `json:"file_id"`
	}

	return newAgentTool(
		"get_file_info",
		"Shows details of one file or folder: name, size, owner, when it was changed, and who it is shared with.",
		objectSchema(map[string]any{
			"file_id": textField("The file or folder id."),
		}, "file_id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.FilePermissions.PermissionViewFiles)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			fileID, err := requireToolText(values.FileID, "file_id")
			if err != nil {
				return "", err
			}

			file, err := a.openFileForAgent(user, fileID)
			if err != nil {
				return "", err
			}

			details, appErr := a.GetDetails(ctx, user, fileID)
			if appErr != nil {
				return "", errAgentToolNotFound
			}

			sharedWith := []string{}

			for _, shared := range details.SharedUsers {
				fullName := strings.TrimSpace(shared.Name + " " + shared.LastName)
				sharedWith = append(sharedWith, fullName)
			}

			info := map[string]any{
				"id":          file.ID,
				"name":        file.DisplayName,
				"is_folder":   file.IsFolder,
				"size":        file.Size,
				"owner":       details.OwnerEmail,
				"modified":    agentTimeFromSeconds(details.Modified, agentClockOf(ctx, user).location),
				"created":     agentTimeFromSeconds(details.Created, agentClockOf(ctx, user).location),
				"shared_with": sharedWith,
				"parent_id":   file.Parent,
			}

			return toolOutput(info)
		},
	)
}

func (a *App) readFileTextTool() agentFuncTool {
	type input struct {
		FileID string `json:"file_id"`
	}

	return newAgentTool(
		"read_file_text",
		"Reads the text of a plain text file the user can open (txt, md, csv, json, log, xml, yaml, html). Long files are cut short.",
		objectSchema(map[string]any{
			"file_id": textField("The file id."),
		}, "file_id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.FilePermissions.PermissionDownloadFiles)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			fileID, err := requireToolText(values.FileID, "file_id")
			if err != nil {
				return "", err
			}

			_, err = a.openFileForAgent(user, fileID)
			if err != nil {
				return "", err
			}

			file, appErr := a.GetFileToDownload(user, fileID)
			if appErr != nil || file.IsFolder {
				return "", errAgentToolNotFound
			}

			extension := strings.ToLower(filepath.Ext(file.DisplayName))
			if !slices.Contains(agentReadableFileExtensions, extension) {
				return "", errors.New("only plain text files can be read")
			}

			text, err := a.readFileStart(ctx, *file)
			if err != nil {
				return "", err
			}

			result := map[string]any{
				"name": file.DisplayName,
				"text": text,
			}

			return toolOutput(result)
		},
	)
}

func (a *App) readFileStart(ctx context.Context, file model.File) (string, error) {
	storage, found := a.FileStorageObjects[file.Storage]
	if !found {
		return "", errAgentToolFailed
	}

	path, err := a.BuildFilePath(file.Storage, file.ID, model.AppFiles)
	if err != nil {
		return "", errAgentToolFailed
	}

	reader, err := storage.ReadFile(ctx, path)
	if err != nil {
		tlog.Errorw("Failed to read a file for an agent", "file_id", file.ID, "error", err)
		return "", errAgentToolFailed
	}
	defer reader.Close()

	content, err := io.ReadAll(io.LimitReader(reader, agentFileReadMaxBytes))
	if err != nil {
		return "", errAgentToolFailed
	}

	text := strings.ToValidUTF8(string(content), "")

	if utf8.RuneCountInString(text) > agentFileTextMaxLength {
		runes := []rune(text)
		text = string(runes[:agentFileTextMaxLength]) + "…"
	}

	return text, nil
}

func (a *App) createFolderTool() agentFuncTool {
	type input struct {
		ParentFolderID string `json:"parent_folder_id"`
		Name           string `json:"name"`
	}

	return newAgentTool(
		"create_folder",
		"Creates a new folder inside a folder or drive the user can edit.",
		objectSchema(map[string]any{
			"parent_folder_id": textField("The id of the folder or drive to create it in."),
			"name":             textField("The new folder's name."),
		}, "parent_folder_id", "name"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			err := a.requireAgentPermission(user, model.FilePermissions.PermissionCreateFiles)
			if err != nil {
				return "", err
			}

			values := input{}

			err = readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			parentID, err := requireToolText(values.ParentFolderID, "parent_folder_id")
			if err != nil {
				return "", err
			}

			name, err := requireToolText(values.Name, "name")
			if err != nil {
				return "", err
			}

			parent, err := a.openFileForAgent(user, parentID)
			if err != nil {
				return "", err
			}

			if !parent.AccessLevel.CanEdit() {
				return "", errAgentToolNoPermission
			}

			folder, appErr := a.CreateFolder(user, name, parentID)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(agentFileFrom(*folder, agentClockOf(ctx, user).location))
		},
	)
}
