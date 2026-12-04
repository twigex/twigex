// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"sync"
	"time"
	"unicode"

	"github.com/twigex/twigex/collimato"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/queryengine"
	"github.com/twigex/twigex/tlog"
)

// QueryEngine is everything Twigex needs to answer charts. Tests replace it.
type QueryEngine interface {
	FieldList(ctx context.Context, workspaceID string) (*collimato.FieldList, error)
	SQL(ctx context.Context, workspaceID string, query model.DataQuery) (string, error)
	Query(ctx context.Context, workspaceID string, query model.DataQuery) (*collimato.Answer, error)

	// Reads finds what a query reads, for the role check. A query the engine
	// cannot answer gives a QueryError, as Query would.
	Reads(ctx context.Context, workspaceID string, query model.DataQuery) (model.QueryReads, error)
}

// engineAdapter answers with the query engine. It reads the workspace's
// builder models and connections for every request, so a saved change is used
// by the next one: nothing is compiled, so there is nothing to rebuild.
type engineAdapter struct {
	store           engineAdapterStore
	decryptPassword func(ciphertext string) (string, error)
	pools           *connectionPools
	runner          *queryengine.QueryRunner

	// twigexData is Twigex's own data, which every workspace may model.
	// Without it, datasets on Twigex data cannot be used.
	twigexData twigexDataSource
}

type twigexDataSource interface {
	enabled() bool
	settings() (queryengine.ConnectionSettings, error)
	allowedTables(ctx context.Context) (queryengine.AllowedTables, error)
}

// twigexDataConnection is the connection every workspace has to Twigex's own
// data. It is not saved.
var twigexDataConnection = model.Connection{
	ID:          model.TwigexDataConnectionID,
	Type:        "mysql",
	DisplayName: "Twigex data",
}

// engineAdapterStore is what the engine reads from Twigex's database.
type engineAdapterStore interface {
	GetWorkspaceFiles(workspaceID, fileType string) ([]model.CollimatoWorkspaceFile, error)
	GetConnections(workspace string) ([]model.Connection, error)
}

// engineWorkspace is a workspace's models as the engine reads them.
type engineWorkspace struct {
	models      queryengine.Models
	unsupported []collimato.UnsupportedFile
	connections []model.Connection
	labels      collimato.Labels
}

func newEngineAdapter(store engineAdapterStore, decryptPassword func(string) (string, error), connector *queryengine.Connector) *engineAdapter {
	return &engineAdapter{
		store:           store,
		decryptPassword: decryptPassword,
		pools:           newConnectionPools(connector),
		runner:          queryengine.NewQueryRunner(),
	}
}

func (engine *engineAdapter) readWorkspace(ctx context.Context, workspaceID string) (engineWorkspace, error) {
	var files []model.CollimatoWorkspaceFile

	for _, fileType := range []string{model.CollimatoFileTypeDataset, model.CollimatoFileTypeView} {
		filesOfType, err := engine.store.GetWorkspaceFiles(workspaceID, fileType)
		if err != nil {
			return engineWorkspace{}, err
		}

		files = append(files, filesOfType...)
	}

	listedAt := time.Now()

	connections, err := engine.store.GetConnections(workspaceID)
	if err != nil {
		return engineWorkspace{}, err
	}

	engine.pools.closeDeleted(workspaceID, connections, listedAt)

	models, unsupported := collimato.EngineModels(files)

	connections, err = engine.addTwigexData(ctx, &models, connections)
	if err != nil {
		return engineWorkspace{}, err
	}

	models.DatabaseTypes = collimato.EngineDatabaseTypes(connections)

	workspace := engineWorkspace{
		models:      models,
		unsupported: unsupported,
		connections: connections,
		labels:      collimato.LabelsOf(files),
	}

	return workspace, nil
}

// addTwigexData lets the workspace's datasets on Twigex data read the tables
// and columns of Twigex data only. Without any such dataset nothing is read.
// When the server does not let BI model Twigex data, nothing is allowed, so
// those datasets show as broken rather than quietly reading nothing.
func (engine *engineAdapter) addTwigexData(ctx context.Context, models *queryengine.Models, connections []model.Connection) ([]model.Connection, error) {
	if !usesTwigexData(models.Datasets) {
		return connections, nil
	}

	allowed := queryengine.AllowedTables{}

	enabled := engine.twigexData != nil && engine.twigexData.enabled()
	if enabled {
		var err error

		allowed, err = engine.twigexData.allowedTables(ctx)
		if err != nil {
			return nil, err
		}

		connections = append(connections, twigexDataConnection)
		leaveOutRemovedColumns(models.Datasets, allowed)
	}

	models.Restricted = map[string]queryengine.AllowedTables{model.TwigexDataConnectionID: allowed}

	return connections, nil
}

// leaveOutRemovedColumns drops the fields of datasets on Twigex data whose
// column a project has since deleted, so only those fields stop working, as
// when a column goes from any database. Anything else the allow-list does
// not have, such as SQL of its own, is left for the engine to refuse.
func leaveOutRemovedColumns(datasets []queryengine.Dataset, allowed queryengine.AllowedTables) {
	for position, dataset := range datasets {
		if dataset.ConnectionID != model.TwigexDataConnectionID {
			continue
		}

		columns, tableAllowed := allowed[dataset.Table]
		if !tableAllowed {
			continue
		}

		removed := func(fieldSQL string) bool {
			return isColumnName(fieldSQL) && !slices.Contains(columns, fieldSQL)
		}

		datasets[position].Dimensions = slices.DeleteFunc(slices.Clone(dataset.Dimensions), func(dimension queryengine.Dimension) bool {
			return removed(dimension.SQL)
		})

		datasets[position].Measures = slices.DeleteFunc(slices.Clone(dataset.Measures), func(measure queryengine.Measure) bool {
			return measure.Type != queryengine.MeasureFormula && removed(measure.SQL)
		})
	}
}

func isColumnName(fieldSQL string) bool {
	if fieldSQL == "" {
		return false
	}

	for _, character := range fieldSQL {
		isNamePart := character == '_' || unicode.IsLetter(character) || unicode.IsDigit(character)
		if !isNamePart {
			return false
		}
	}

	return true
}

func usesTwigexData(datasets []queryengine.Dataset) bool {
	for _, dataset := range datasets {
		if dataset.ConnectionID == model.TwigexDataConnectionID {
			return true
		}
	}

	return false
}

func (engine *engineAdapter) FieldList(ctx context.Context, workspaceID string) (*collimato.FieldList, error) {
	workspace, err := engine.readWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, err
	}

	engineFieldList := queryengine.ListFields(workspace.models)

	fieldList := collimato.FieldListFor(workspace.models, engineFieldList, workspace.labels)
	fieldList.ModelErrors = collimato.ModelErrors(workspace.unsupported, engineFieldList)

	return &fieldList, nil
}

func (engine *engineAdapter) SQL(ctx context.Context, workspaceID string, query model.DataQuery) (string, error) {
	workspace, err := engine.readWorkspace(ctx, workspaceID)
	if err != nil {
		return "", err
	}

	builtQuery, err := workspace.buildQuery(query)
	if err != nil {
		return "", err
	}

	return builtQuery.SQL, nil
}

func (engine *engineAdapter) Query(ctx context.Context, workspaceID string, query model.DataQuery) (*collimato.Answer, error) {
	workspace, err := engine.readWorkspace(ctx, workspaceID)
	if err != nil {
		return nil, err
	}

	builtQuery, err := workspace.buildQuery(query)
	if err != nil {
		return nil, err
	}

	connection, found := workspace.connection(builtQuery.ConnectionID)
	if !found {
		return nil, newQueryError(queryErrorConnectionMissing, "")
	}

	database, err := engine.openConnection(connection)
	if err != nil {
		return nil, databaseError(workspaceID, err)
	}

	result, err := engine.runner.Run(ctx, database, builtQuery)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		return nil, databaseError(workspaceID, err)
	}

	engineFieldList := queryengine.ListFields(workspace.models)
	answer := collimato.AnswerFor(result, engineFieldList, workspace.labels)

	return &answer, nil
}

func (engine *engineAdapter) Reads(ctx context.Context, workspaceID string, query model.DataQuery) (model.QueryReads, error) {
	workspace, err := engine.readWorkspace(ctx, workspaceID)
	if err != nil {
		return model.QueryReads{}, err
	}

	request, err := collimato.EngineRequest(query)
	if err != nil {
		return model.QueryReads{}, newQueryError(queryErrorInvalidRequest, err.Error())
	}

	engineReads, err := queryengine.ReadsOf(workspace.models, request)
	if err != nil {
		return model.QueryReads{}, workspace.requestError(err)
	}

	reads := model.QueryReads{
		View:         engineReads.View,
		Datasets:     engineReads.Datasets,
		FieldSources: engineReads.FieldSources,
	}

	return reads, nil
}

// buildQuery turns a chart's request into SQL. A request the engine cannot
// answer gives a QueryError saying why.
func (workspace engineWorkspace) buildQuery(query model.DataQuery) (queryengine.BuiltQuery, error) {
	request, err := collimato.EngineRequest(query)
	if err != nil {
		return queryengine.BuiltQuery{}, newQueryError(queryErrorInvalidRequest, err.Error())
	}

	builtQuery, err := queryengine.BuildQuery(workspace.models, request)
	if err != nil {
		return queryengine.BuiltQuery{}, workspace.requestError(err)
	}

	if !joinsOnlyCheckedDatasets(builtQuery, query) {
		return queryengine.BuiltQuery{}, errJoinsUncheckedDataset
	}

	return builtQuery, nil
}

// errJoinsUncheckedDataset stops SQL that joins a dataset the role check did
// not see, as when a model changed between the check and the query.
var errJoinsUncheckedDataset = errors.New("the query joins a dataset the role check did not see")

// joinsOnlyCheckedDatasets reports whether the SQL joins only datasets the
// role check saw. A query with no enterprise roles to check has nothing to
// compare. One checked against roles without reads was one the engine could
// not answer at the time; if it builds now, its model changed since, and it
// was not checked as it now runs.
func joinsOnlyCheckedDatasets(builtQuery queryengine.BuiltQuery, query model.DataQuery) bool {
	if query.Reads == nil {
		return !query.RolesChecked
	}

	for _, name := range builtQuery.Datasets {
		if !slices.Contains(query.Reads.Datasets, name) {
			return false
		}
	}

	return true
}

func (workspace engineWorkspace) connection(connectionID string) (model.Connection, bool) {
	for _, connection := range workspace.connections {
		if connection.ID == connectionID {
			return connection, true
		}
	}

	return model.Connection{}, false
}

func (engine *engineAdapter) openConnection(connection model.Connection) (*sql.DB, error) {
	if connection.ID == model.TwigexDataConnectionID {
		settings, err := engine.twigexData.settings()
		if err != nil {
			return nil, err
		}

		return engine.pools.open(connection, settings)
	}

	password, err := engine.decryptPassword(connection.Password)
	if err != nil {
		return nil, errors.New("the connection's password cannot be decrypted")
	}

	settings := collimato.EngineConnectionSettings(connection, password)

	return engine.pools.open(connection, settings)
}

// connectionPools keeps one pool of database connections per saved
// connection, so queries reuse open connections. A connection whose settings
// changed since its pool was opened gets a new pool with the new settings,
// and a deleted connection's pool is closed when its workspace is next read.
// A pool nobody uses holds no open connections after a while
// (Connector.Open), so pools are not closed otherwise.
type connectionPools struct {
	connector *queryengine.Connector

	mutex sync.Mutex
	pools map[string]connectionPool
}

type connectionPool struct {
	database    *sql.DB
	workspaceID string
	openedAt    time.Time

	// settings are the ones the pool was opened with. They are compared, not
	// the save time, which is in whole seconds and misses quick edits.
	settings queryengine.ConnectionSettings
}

func newConnectionPools(connector *queryengine.Connector) *connectionPools {
	return &connectionPools{
		connector: connector,
		pools:     make(map[string]connectionPool),
	}
}

func (pools *connectionPools) open(connection model.Connection, settings queryengine.ConnectionSettings) (*sql.DB, error) {
	pools.mutex.Lock()
	defer pools.mutex.Unlock()

	pool, found := pools.pools[connection.ID]
	if found && pool.settings == settings {
		return pool.database, nil
	}

	database, err := pools.connector.Open(settings)
	if err != nil {
		return nil, err
	}

	if found {
		// Closing waits for queries still running on the old pool, so it
		// happens without holding up other queries.
		go closeOldPool(connection.ID, pool.database)
	}

	pools.pools[connection.ID] = connectionPool{database: database, workspaceID: connection.WorkspaceID, openedAt: time.Now(), settings: settings}

	return database, nil
}

// closeDeleted closes the pools of a workspace's connections that are no
// longer saved. Comparing with what is saved also catches deletes made on
// another Twigex server. A pool opened after the list was read may be newer
// than the list, so it is kept.
func (pools *connectionPools) closeDeleted(workspaceID string, saved []model.Connection, listedAt time.Time) {
	pools.mutex.Lock()
	defer pools.mutex.Unlock()

	isSaved := make(map[string]bool)
	for _, connection := range saved {
		isSaved[connection.ID] = true
	}

	for connectionID, pool := range pools.pools {
		if pool.workspaceID != workspaceID || isSaved[connectionID] || pool.openedAt.After(listedAt) {
			continue
		}

		go closeOldPool(connectionID, pool.database)
		delete(pools.pools, connectionID)
	}
}

func closeOldPool(connectionID string, database *sql.DB) {
	err := database.Close()
	if err != nil {
		tlog.Warnw("Failed to close the connections of an edited connection",
			"connection_id", connectionID,
			"error", err,
		)
	}
}
