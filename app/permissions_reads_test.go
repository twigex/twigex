// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"

	"github.com/twigex/twigex/interfaces"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/queryengine"
	"github.com/twigex/twigex/store"
)

// readsEngine answers Reads with reads or err.
type readsEngine struct {
	QueryEngine
	reads model.QueryReads
	err   error
}

func (engine readsEngine) Reads(context.Context, string, model.DataQuery) (model.QueryReads, error) {
	return engine.reads, engine.err
}

// readsSeenByRoles remembers what the role check was given.
type readsSeenByRoles struct {
	interfaces.CollimatoRoles
	seen **model.QueryReads
}

func (roles readsSeenByRoles) HasPermissionToFields(_ []model.CollimatoRole, query *model.DataQuery) (bool, error) {
	*roles.seen = query.Reads

	return true, nil
}

func readsTestApp(engine readsEngine, seen **model.QueryReads) *App {
	a := &App{
		Store: store.Store{
			Collimato: &fakeFieldListCollimatoStore{permissions: []string{model.CollimatoPermissions.PermissionViewCharts.Id}},
		},
		QueryEngine:    engine,
		CollimatoRoles: readsSeenByRoles{seen: seen},
	}

	return a
}

func TestTheRoleCheckSeesWhatAQueryReads(t *testing.T) {
	reads := model.QueryReads{
		Datasets:     []string{"orders", "stores"},
		FieldSources: map[string][]string{"sales_view.revenue": {"orders.revenue"}},
	}

	var seen *model.QueryReads
	a := readsTestApp(readsEngine{reads: reads}, &seen)

	query := model.DataQuery{Measures: []string{"sales_view.revenue"}}

	ok, appErr := a.CollimatoHasPermissionToFields(model.User{ID: "u1"}, "ws", &query)
	if appErr != nil || !ok {
		t.Fatalf("want the query allowed, got %v, %v", ok, appErr)
	}

	if seen == nil || !reflect.DeepEqual(*seen, reads) {
		t.Errorf("want the role check given %+v, got %+v", reads, seen)
	}
}

// A query the engine cannot answer fails the same way when it runs, so the
// check goes on without the reads and the reader gets the engine's reason.
func TestAQueryTheEngineRefusesIsCheckedWithoutReads(t *testing.T) {
	refusal := newQueryError(queryErrorUnknownField, "orders.missing")

	seen := &model.QueryReads{}
	a := readsTestApp(readsEngine{err: refusal}, &seen)

	query := model.DataQuery{Measures: []string{"orders.missing"}}

	ok, appErr := a.CollimatoHasPermissionToFields(model.User{ID: "u1"}, "ws", &query)
	if appErr != nil || !ok {
		t.Fatalf("want the check to go on, got %v, %v", ok, appErr)
	}

	if seen != nil {
		t.Errorf("want no reads, got %+v", seen)
	}
}

// Without the reads a dataset's rules would not reach a view, so any other
// failure stops the query.
func TestAFailureToFindWhatAQueryReadsStopsIt(t *testing.T) {
	var seen *model.QueryReads
	a := readsTestApp(readsEngine{err: errors.New("the database is down")}, &seen)

	query := model.DataQuery{Measures: []string{"orders.count"}}

	ok, appErr := a.CollimatoHasPermissionToFields(model.User{ID: "u1"}, "ws", &query)
	if ok || appErr == nil || appErr.Status != http.StatusInternalServerError {
		t.Fatalf("want a server error, got %v, %v", ok, appErr)
	}
}

func TestSQLJoiningADatasetTheCheckDidNotSeeIsRefused(t *testing.T) {
	checked := model.DataQuery{
		Reads:        &model.QueryReads{Datasets: []string{"a", "c"}},
		RolesChecked: true,
	}

	seenOnly := queryengine.BuiltQuery{Datasets: []string{"a", "c"}}
	if !joinsOnlyCheckedDatasets(seenOnly, checked) {
		t.Error("want SQL joining only checked datasets allowed")
	}

	withUnseen := queryengine.BuiltQuery{Datasets: []string{"a", "e", "c"}}
	if joinsOnlyCheckedDatasets(withUnseen, checked) {
		t.Error("want SQL joining e, which the check did not see, refused")
	}

	if !joinsOnlyCheckedDatasets(withUnseen, model.DataQuery{}) {
		t.Error("want a query with no enterprise roles allowed")
	}
}

// The engine could not answer the query when it was checked, so it was
// checked without reads. If it builds when it runs, its model changed in
// between, and it must not run unchecked.
func TestAQueryCheckedWithoutReadsIsRefusedIfItBuildsLater(t *testing.T) {
	checkedWithoutReads := model.DataQuery{RolesChecked: true}

	built := queryengine.BuiltQuery{Datasets: []string{"a"}}
	if joinsOnlyCheckedDatasets(built, checkedWithoutReads) {
		t.Error("want the query refused")
	}
}
