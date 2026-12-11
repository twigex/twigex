// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/twigex/twigex/model"
)

func runGraphTool(t *testing.T, tool agentFuncTool, inputJSON string) map[string]string {
	t.Helper()

	output, err := tool.Run(context.Background(), graphTypeAdmin, inputJSON)
	if err != nil {
		t.Fatalf("%s: %v", tool.Definition().Name, err)
	}

	result := map[string]string{}

	err = json.Unmarshal([]byte(output), &result)
	if err != nil {
		t.Fatalf("decode %s: %v", output, err)
	}

	return result
}

func TestAnAgentCreatesAnEntityTypeFromADataset(t *testing.T) {
	g := newGraphTypesTestApp()

	input := `{"key":"company","name":"Company","plural_name":"Companies","dataset_id":"ds-companies","key_field_id":"f-companies.key","title_field_id":"f-companies.name","color":"emerald"}`

	created := runGraphTool(t, g.app.createGraphEntityTypeTool(), input)

	saved, err := g.graph.GetEntityTypeByID(context.Background(), created["id"])
	if err != nil {
		t.Fatalf("the type was not saved: %v", err)
	}

	if saved.SourceID != "ds-companies" || saved.KeyProperty != "f-companies.key" || saved.TitleProperty != "f-companies.name" {
		t.Errorf("want the dataset and fields chosen, got %+v", saved)
	}

	if saved.PluralName != "Companies" || saved.Color != "emerald" || saved.CreatedBy != graphTypeAdmin.ID {
		t.Errorf("want the look and the creator kept, got %+v", saved)
	}
}

func TestAnAgentLinksTwoEntityTypes(t *testing.T) {
	g := newGraphTypesTestApp()
	company, order := createCompanyAndOrderTypes(t, g)

	input := `{"key":"company_places_order","name":"places","reverse_name":"placed by","from_type_id":"` + company.ID + `","to_type_id":"` + order.ID + `","field_id":"f-orders.company_id","cardinality":"one_to_many"}`

	created := runGraphTool(t, g.app.createGraphRelationTypeTool(), input)

	if !strings.Contains(created["check"], "get_graph_entity") {
		t.Errorf("want the agent told to check the relation, got %v", created)
	}

	saved, err := g.graph.GetRelationTypeByID(context.Background(), created["id"])
	if err != nil {
		t.Fatalf("the relation type was not saved: %v", err)
	}

	if saved.KindConfig == nil || saved.KindConfig.Property != "f-orders.company_id" || saved.Cardinality != model.GraphOneToMany {
		t.Errorf("want the linking field and cardinality kept, got %+v", saved)
	}
}

func TestAnAgentChangesOnlyWhatItIsAskedTo(t *testing.T) {
	g := newGraphTypesTestApp()
	company, _ := createCompanyAndOrderTypes(t, g)

	runGraphTool(t, g.app.updateGraphEntityTypeTool(), `{"type_id":"`+company.ID+`","name":"Customer","color":"rose"}`)

	saved, err := g.graph.GetEntityTypeByID(context.Background(), company.ID)
	if err != nil {
		t.Fatalf("GetEntityTypeByID: %v", err)
	}

	if saved.Name != "Customer" || saved.Color != "rose" {
		t.Errorf("want the new name and colour, got %+v", saved)
	}

	if saved.Key != "company" || saved.SourceID != "ds-companies" || saved.KeyProperty != "f-companies.key" || saved.TitleProperty != "f-companies.name" {
		t.Errorf("want the key, dataset and fields kept, got %+v", saved)
	}
}

func TestAnAgentCannotChangeABuiltInType(t *testing.T) {
	g := newGraphTypesTestApp()

	types, appErr := g.app.GetGraphTypes(context.Background(), graphTypeAdmin)
	if appErr != nil {
		t.Fatalf("GetGraphTypes: %v", appErr)
	}

	builtInID := ""

	for _, entityType := range types.EntityTypes {
		if entityType.BuiltIn {
			builtInID = entityType.ID
		}
	}

	if builtInID == "" {
		t.Skip("the test app has no built-in types")
	}

	_, err := g.app.updateGraphEntityTypeTool().Run(context.Background(), graphTypeAdmin, `{"type_id":"`+builtInID+`","name":"Renamed"}`)
	if err == nil || !strings.Contains(err.Error(), "built-in") {
		t.Fatalf("want built-in types refused, got %v", err)
	}
}

func TestAnAgentIsToldWhyATypeWasRefused(t *testing.T) {
	g := newGraphTypesTestApp()

	input := `{"key":"Not A Key","name":"Company","dataset_id":"ds-companies","key_field_id":"f-companies.key","title_field_id":"f-companies.name"}`

	_, err := g.app.createGraphEntityTypeTool().Run(context.Background(), graphTypeAdmin, input)
	if err == nil || !strings.Contains(err.Error(), "graph.type_key_invalid") {
		t.Fatalf("want the reason passed on, got %v", err)
	}
}

func TestListGraphTypesNamesTheirDatasetsAndFields(t *testing.T) {
	g := newGraphTypesTestApp()
	createCompanyAndOrderTypes(t, g)

	output, err := g.app.listGraphTypesTool().Run(context.Background(), graphTypeAdmin, `{}`)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	listed := struct {
		EntityTypes []agentGraphEntityType `json:"entity_types"`
	}{}

	err = json.Unmarshal([]byte(output), &listed)
	if err != nil {
		t.Fatalf("decode %s: %v", output, err)
	}

	found := false

	for _, entityType := range listed.EntityTypes {
		if entityType.Key == "company" {
			found = entityType.DatasetID == "ds-companies" && entityType.KeyField == "companies.key" && entityType.TitleField == "companies.name"
		}
	}

	if !found {
		t.Errorf("want the company type with its fields named, got %s", output)
	}
}

func TestGraphToolsAreOfferedOnlyWhileTheGraphIsOn(t *testing.T) {
	on := newGraphTestApp(true).app
	off := newGraphTestApp(false).app

	hasGraphTool := func(a *App) bool {
		for _, tool := range a.agentToolsFor(map[string]bool{}) {
			if tool.Definition().Name == "list_graph_types" {
				return true
			}
		}

		return false
	}

	if !hasGraphTool(on) {
		t.Error("want the graph tools offered while the graph is on")
	}

	if hasGraphTool(off) {
		t.Error("want no graph tools offered while the graph is off")
	}

	if !off.isKnownAgentTool("create_graph_entity_type") {
		t.Error("want the graph tools still known, so saved agents stay valid")
	}
}

func TestUpdateGraphEntityTypeNeedsSomethingToChange(t *testing.T) {
	a := &App{}

	_, err := a.updateGraphEntityTypeTool().Run(context.Background(), model.User{ID: "user-a"}, `{"type_id":"type-1"}`)
	if err == nil || err.Error() != "give at least one field to change" {
		t.Fatalf("want a request for a change, got %v", err)
	}
}
