// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package model

// TwigexDataConnectionID is the connection every BI workspace has to
// Twigex's own data. It is not saved; datasets on it name it as their
// connection.
const TwigexDataConnectionID = "twigex"

// ProjectCatalog is what Twigex's database says about the live projects and
// their tables, for the Twigex data source.
type ProjectCatalog struct {
	Projects      []CatalogProject
	Tables        []CatalogTable
	Fields        []CatalogField
	Relationships []CatalogRelationship
}

type CatalogProject struct {
	ID    string
	Title string
}

// CatalogTable is a project's table: a task table, or with Linked a table
// of links between tasks, or with SingleSelect a table of statuses or
// options, whose ParentTableID is the task table it belongs to.
type CatalogTable struct {
	ID            string
	ProjectID     string
	Name          string
	DisplayName   string
	Linked        bool
	SingleSelect  bool
	ParentTableID string
}

type CatalogField struct {
	TableID     string
	Name        string
	DisplayName string
	Type        string
}

// CatalogRelationship ties a task table's link or select column to the
// table that holds the links or options.
type CatalogRelationship struct {
	TableID       string
	LinkedTableID string
	FieldName     string
}

// TwigexDataAccess says whether a BI workspace may model Twigex data, and
// whether all of it.
type TwigexDataAccess struct {
	Enabled bool `json:"enabled"`

	// Granted is whether a system admin let the workspace model any
	// project's data, not only its own projects' admins.
	Granted bool `json:"granted"`

	CanGrant bool `json:"can_grant"`
}
