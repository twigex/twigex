// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package sqlstore

import (
	"context"
	"database/sql"
	"time"

	"github.com/twigex/twigex/model"
)

// GetProjectCatalog reads the live projects, their tables, the custom columns
// of those tables, and which column points at which table of links or
// options.
func (c *collimatoRepository) GetProjectCatalog(ctx context.Context) (*model.ProjectCatalog, error) {
	catalog := &model.ProjectCatalog{}

	projects, err := c.catalogProjects(ctx)
	if err != nil {
		return nil, err
	}

	catalog.Projects = projects

	tables, err := c.catalogTables(ctx)
	if err != nil {
		return nil, err
	}

	catalog.Tables = tables

	fields, err := c.catalogFields(ctx)
	if err != nil {
		return nil, err
	}

	catalog.Fields = fields

	relationships, err := c.catalogRelationships(ctx)
	if err != nil {
		return nil, err
	}

	catalog.Relationships = relationships

	return catalog, nil
}

func (c *collimatoRepository) catalogProjects(ctx context.Context) ([]model.CatalogProject, error) {
	rows, err := c.Db.QueryContext(ctx, `SELECT id, title FROM workspaces WHERE deleted_at IS NULL OR deleted_at = 0`)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	projects := []model.CatalogProject{}
	for rows.Next() {
		var project model.CatalogProject
		if err := rows.Scan(&project.ID, &project.Title); err != nil {
			return nil, err
		}

		projects = append(projects, project)
	}

	return projects, rows.Err()
}

func (c *collimatoRepository) catalogTables(ctx context.Context) ([]model.CatalogTable, error) {
	rows, err := c.Db.QueryContext(ctx, `
		SELECT id, workspace_id, name, COALESCE(display_name, ''), linked, single_select, COALESCE(parent_table_id, '')
		FROM workspace_tables
		WHERE deleted_at IS NULL OR deleted_at = 0`)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	tables := []model.CatalogTable{}
	for rows.Next() {
		var table model.CatalogTable

		err := rows.Scan(&table.ID, &table.ProjectID, &table.Name, &table.DisplayName, &table.Linked, &table.SingleSelect, &table.ParentTableID)
		if err != nil {
			return nil, err
		}

		tables = append(tables, table)
	}

	return tables, rows.Err()
}

func (c *collimatoRepository) catalogFields(ctx context.Context) ([]model.CatalogField, error) {
	rows, err := c.Db.QueryContext(ctx, `
		SELECT table_id, field_name, COALESCE(field_display_name, ''), field_type
		FROM workspace_fields
		WHERE deleted_at IS NULL OR deleted_at = 0`)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	fields := []model.CatalogField{}
	for rows.Next() {
		var field model.CatalogField
		if err := rows.Scan(&field.TableID, &field.Name, &field.DisplayName, &field.Type); err != nil {
			return nil, err
		}

		fields = append(fields, field)
	}

	return fields, rows.Err()
}

func (c *collimatoRepository) catalogRelationships(ctx context.Context) ([]model.CatalogRelationship, error) {
	rows, err := c.Db.QueryContext(ctx, `
		SELECT table_id, linked_table_id, table_name
		FROM workspace_relationships
		WHERE deleted_at IS NULL OR deleted_at = 0`)
	if err != nil {
		return nil, err
	}

	defer rows.Close()

	relationships := []model.CatalogRelationship{}
	for rows.Next() {
		var relationship model.CatalogRelationship
		if err := rows.Scan(&relationship.TableID, &relationship.LinkedTableID, &relationship.FieldName); err != nil {
			return nil, err
		}

		relationships = append(relationships, relationship)
	}

	return relationships, rows.Err()
}

func (c *collimatoRepository) HasTwigexDataGrant(ctx context.Context, workspaceID string) (bool, error) {
	var found string

	err := c.Db.QueryRowContext(ctx, "SELECT workspace_id FROM collimato_twigex_data_grants WHERE workspace_id = ?", workspaceID).Scan(&found)
	if err == sql.ErrNoRows {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return true, nil
}

func (c *collimatoRepository) SetTwigexDataGrant(ctx context.Context, workspaceID, userID string, granted bool) error {
	if !granted {
		_, err := c.Db.ExecContext(ctx, "DELETE FROM collimato_twigex_data_grants WHERE workspace_id = ?", workspaceID)

		return err
	}

	now := time.Now().Unix()

	_, err := c.Db.ExecContext(ctx, `
		INSERT INTO collimato_twigex_data_grants (workspace_id, granted_by, granted_at) VALUES (?, ?, ?)
		ON DUPLICATE KEY UPDATE granted_by = ?, granted_at = ?`,
		workspaceID, userID, now, userID, now)

	return err
}
