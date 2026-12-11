// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/twigex/twigex/model"
)

type agentGraphEntityType struct {
	ID          string `json:"id"`
	Key         string `json:"key"`
	Name        string `json:"name"`
	PluralName  string `json:"plural_name,omitempty"`
	BuiltIn     bool   `json:"built_in"`
	Status      string `json:"status,omitempty"`
	DatasetID   string `json:"dataset_id,omitempty"`
	Dataset     string `json:"dataset,omitempty"`
	KeyField    string `json:"key_field,omitempty"`
	TitleField  string `json:"title_field,omitempty"`
	Description string `json:"description,omitempty"`
}

type agentGraphRelationType struct {
	ID           string `json:"id"`
	Key          string `json:"key"`
	Name         string `json:"name"`
	ReverseName  string `json:"reverse_name"`
	FromType     string `json:"from_type"`
	ToType       string `json:"to_type"`
	Cardinality  string `json:"cardinality,omitempty"`
	LinkingField string `json:"linking_field,omitempty"`
	FromField    string `json:"from_field,omitempty"`
	BuiltIn      bool   `json:"built_in"`
}

func (a *App) agentGraphTools() []agentTool {
	return []agentTool{
		{tool: a.listGraphTypesTool(), onByDefault: true, needsKnowledgeGraph: true},
		{tool: a.listGraphDatasetsTool(), onByDefault: true, needsKnowledgeGraph: true},
		{tool: a.searchGraphEntitiesTool(), onByDefault: true, needsKnowledgeGraph: true},
		{tool: a.getGraphEntityTool(), onByDefault: true, needsKnowledgeGraph: true},
		{tool: a.createGraphEntityTypeTool(), onByDefault: false, changesData: true, needsKnowledgeGraph: true},
		{tool: a.createGraphRelationTypeTool(), onByDefault: false, changesData: true, needsKnowledgeGraph: true},
		{tool: a.updateGraphEntityTypeTool(), onByDefault: false, changesData: true, needsKnowledgeGraph: true},
	}
}

func (a *App) knowledgeGraphOn() bool {
	flag := a.ConfigStore.Config.FeatureFlags.KnowledgeGraph

	return flag != nil && *flag
}

func (a *App) listGraphTypesTool() agentFuncTool {
	return newAgentTool(
		"list_graph_types",
		"Lists the knowledge graph's entity types and relation types, with their ids and keys. Built-in types come from Collimato: datasets, their fields, charts and dashboards. Other types are made from a dataset's rows: each row's key field identifies an entity and its title field names it.",
		objectSchema(map[string]any{}),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			types, appErr := a.GetGraphTypes(ctx, user)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			typeKeys := map[string]string{}
			entityTypes := []agentGraphEntityType{}

			for _, entityType := range types.EntityTypes {
				typeKeys[entityType.ID] = entityType.Key

				listed := agentGraphEntityType{
					ID:          entityType.ID,
					Key:         entityType.Key,
					Name:        entityType.Name,
					PluralName:  entityType.PluralName,
					BuiltIn:     entityType.BuiltIn,
					Status:      entityType.Status,
					DatasetID:   entityType.SourceID,
					Dataset:     entityType.SourceName,
					KeyField:    entityType.KeyPropertyName,
					TitleField:  entityType.TitlePropertyName,
					Description: shortenForAgent(entityType.Description),
				}

				entityTypes = append(entityTypes, listed)
			}

			relationTypes := []agentGraphRelationType{}

			for _, relationType := range types.RelationTypes {
				listed := agentGraphRelationType{
					ID:          relationType.ID,
					Key:         relationType.Key,
					Name:        relationType.Name,
					ReverseName: relationType.ReverseName,
					FromType:    typeKeys[relationType.FromTypeID],
					ToType:      typeKeys[relationType.ToTypeID],
					Cardinality: relationType.Cardinality,
					BuiltIn:     relationType.BuiltIn,
				}

				if relationType.KindConfig != nil {
					listed.LinkingField = relationType.KindConfig.PropertyName
					listed.FromField = relationType.KindConfig.FromPropertyName
				}

				relationTypes = append(relationTypes, listed)
			}

			return toolOutput(map[string]any{
				"entity_types":   entityTypes,
				"relation_types": relationTypes,
			})
		},
	)
}

func (a *App) listGraphDatasetsTool() agentFuncTool {
	return newAgentTool(
		"list_graph_datasets",
		"Lists the datasets an entity type can be made from, with their workspace, the connection each reads and the ids of their fields. Use query_dataset first to check that a key field is unique enough, for example by comparing a count with a count of distinct values.",
		objectSchema(map[string]any{}),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			choices, appErr := a.GetGraphDatasetChoices(ctx, user)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			connectionsByWorkspace := map[string]map[string]string{}
			datasets := []agentGraphDataset{}

			for _, choice := range choices {
				connections, read := connectionsByWorkspace[choice.WorkspaceID]
				if !read {
					connections = a.agentDatasetConnections(user, choice.WorkspaceID)
					connectionsByWorkspace[choice.WorkspaceID] = connections
				}

				dataset := agentGraphDataset{
					GraphDatasetChoice: choice,
					Connection:         connections[choice.Name],
				}

				datasets = append(datasets, dataset)
			}

			return toolOutput(datasets)
		},
	)
}

type agentGraphDataset struct {
	model.GraphDatasetChoice

	Connection string `json:"connection,omitempty"`
}

func (a *App) searchGraphEntitiesTool() agentFuncTool {
	type input struct {
		TypeKey string `json:"type_key"`
		Search  string `json:"search"`
		After   string `json:"after"`
	}

	return newAgentTool(
		"search_graph_entities",
		"Finds entities of one type by name, a page at a time. Leave search empty to list them.",
		objectSchema(map[string]any{
			"type_key": textField("The entity type's key from list_graph_types."),
			"search":   textField("Optional. Part of the name to look for."),
			"after":    textField("Optional. The next value from the previous page, to read on."),
		}, "type_key"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			values := input{}

			err := readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			typeKey, err := requireToolText(values.TypeKey, "type_key")
			if err != nil {
				return "", err
			}

			page, appErr := a.SearchGraphEntities(ctx, user, typeKey, strings.TrimSpace(values.Search), strings.TrimSpace(values.After))
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(page)
		},
	)
}

func (a *App) getGraphEntityTool() agentFuncTool {
	type input struct {
		TypeKey string `json:"type_key"`
		ID      string `json:"id"`
	}

	return newAgentTool(
		"get_graph_entity",
		"Shows one entity and what it is connected to, grouped by relation, for example which charts use a dataset field or which trips belong to a vendor.",
		objectSchema(map[string]any{
			"type_key": textField("The entity type's key from list_graph_types."),
			"id":       textField("The entity's id from search_graph_entities."),
		}, "type_key", "id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			values := input{}

			err := readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			typeKey, err := requireToolText(values.TypeKey, "type_key")
			if err != nil {
				return "", err
			}

			id, err := requireToolText(values.ID, "id")
			if err != nil {
				return "", err
			}

			relations, appErr := a.GetGraphEntityRelations(ctx, user, typeKey, id)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(relations)
		},
	)
}

var agentGraphLookFields = map[string]any{
	"color":       textField("Optional. One of indigo, emerald, amber, pink, cyan, violet, orange, green, rose, blue, yellow, teal or slate."),
	"icon":        textField("Optional. A short icon name in lowercase letters, digits and dashes, such as truck or map-pin."),
	"description": textField("Optional. What the type stands for."),
}

func (a *App) createGraphEntityTypeTool() agentFuncTool {
	type input struct {
		Key          string `json:"key"`
		Name         string `json:"name"`
		PluralName   string `json:"plural_name"`
		DatasetID    string `json:"dataset_id"`
		KeyFieldID   string `json:"key_field_id"`
		TitleFieldID string `json:"title_field_id"`
		Color        string `json:"color"`
		Icon         string `json:"icon"`
		Description  string `json:"description"`
	}

	properties := map[string]any{
		"key":            textField("A short key in lowercase letters, digits and underscores, starting with a letter, such as vendor."),
		"name":           textField("The type's name, such as Vendor."),
		"plural_name":    textField("Optional. The plural, such as Vendors."),
		"dataset_id":     textField("The dataset's id from list_graph_datasets."),
		"key_field_id":   textField("The id of the field that identifies each entity, from list_graph_datasets."),
		"title_field_id": textField("The id of the field that names each entity, from list_graph_datasets. May be the key field."),
	}

	for name, field := range agentGraphLookFields {
		properties[name] = field
	}

	return newAgentTool(
		"create_graph_entity_type",
		"Creates a knowledge graph entity type from a dataset: rows with the same key field value are one entity, named by the title field. Only when the user asks about the knowledge graph; it does not change projects or their tables. The key must be unique per row, such as the table's id: a name or email merges different rows and cannot be linked from other tables' id columns. A dataset's id is often hidden as its primary key and then missing from list_graph_datasets; show it first with edit_dataset show_fields, which the user approves, and say that it then also shows in charts.",
		objectSchema(properties, "key", "name", "dataset_id", "key_field_id", "title_field_id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			values := input{}

			err := readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			typeInput := model.GraphEntityTypeInput{
				Key:           strings.TrimSpace(values.Key),
				Name:          strings.TrimSpace(values.Name),
				PluralName:    strings.TrimSpace(values.PluralName),
				Icon:          strings.TrimSpace(values.Icon),
				Color:         strings.TrimSpace(values.Color),
				Description:   strings.TrimSpace(values.Description),
				SourceID:      strings.TrimSpace(values.DatasetID),
				KeyProperty:   strings.TrimSpace(values.KeyFieldID),
				TitleProperty: strings.TrimSpace(values.TitleFieldID),
			}

			created, appErr := a.CreateGraphEntityType(ctx, user, typeInput)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(map[string]string{"result": "created", "id": created.ID, "key": created.Key})
		},
	)
}

func (a *App) createGraphRelationTypeTool() agentFuncTool {
	type input struct {
		Key         string `json:"key"`
		Name        string `json:"name"`
		ReverseName string `json:"reverse_name"`
		FromTypeID  string `json:"from_type_id"`
		ToTypeID    string `json:"to_type_id"`
		FieldID     string `json:"field_id"`
		FromFieldID string `json:"from_field_id"`
		Cardinality string `json:"cardinality"`
		Description string `json:"description"`
	}

	return newAgentTool(
		"create_graph_relation_type",
		"Links two knowledge graph entity types; only when the user asks about the knowledge graph. To link project tables, add a link column with add_column instead. \"from\" is the one side and \"to\" is the many side: the linking field is a field of the \"to\" type's rows that holds the \"from\" entity's key. For example, to link pickup locations and trips, from is Location, to is Trip, and the field is the trip's pickup_location_id; to link vendors and trips, from is Vendor and the field is the trip's vendor_id. Swapping from and to is accepted but shows no links, or wrong ones; if the field can only be on the \"from\" side, give it as from_field_id and the \"to\" type's key field as field_id.",
		objectSchema(map[string]any{
			"key":           textField("A short key in lowercase letters, digits and underscores, starting with a letter, such as vendor_operates_trip."),
			"name":          textField("How the relation reads from the \"from\" type, such as operates."),
			"reverse_name":  textField("How it reads the other way, such as operated by."),
			"from_type_id":  textField("The id of the one side's type, such as Location, from list_graph_types."),
			"to_type_id":    textField("The id of the many side's type, such as Trip, from list_graph_types."),
			"field_id":      textField("The id of the \"to\" type's field that holds the \"from\" entity's key, such as the trip's pickup_location_id, from list_graph_datasets."),
			"from_field_id": textField("Optional. A field of the \"from\" type whose value the \"to\" type's field holds, instead of the \"from\" entity's key."),
			"cardinality":   textField("Optional. One of one_to_one, one_to_many, many_to_one or many_to_many."),
			"description":   textField("Optional. What the relation means."),
		}, "key", "name", "reverse_name", "from_type_id", "to_type_id", "field_id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			values := input{}

			err := readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			relationInput := model.GraphRelationTypeInput{
				Key:          strings.TrimSpace(values.Key),
				Name:         strings.TrimSpace(values.Name),
				ReverseName:  strings.TrimSpace(values.ReverseName),
				Description:  strings.TrimSpace(values.Description),
				FromTypeID:   strings.TrimSpace(values.FromTypeID),
				ToTypeID:     strings.TrimSpace(values.ToTypeID),
				Property:     strings.TrimSpace(values.FieldID),
				FromProperty: strings.TrimSpace(values.FromFieldID),
				Cardinality:  strings.TrimSpace(values.Cardinality),
			}

			created, appErr := a.CreateGraphRelationType(ctx, user, relationInput)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			result := map[string]string{
				"result": "created",
				"id":     created.ID,
				"key":    created.Key,
				"check":  "Open an entity of the \"from\" type that should have links with get_graph_entity. If this relation shows none, or the wrong ones, its direction is probably reversed: tell the user.",
			}

			return toolOutput(result)
		},
	)
}

func (a *App) updateGraphEntityTypeTool() agentFuncTool {
	type input struct {
		TypeID       string `json:"type_id"`
		Name         string `json:"name"`
		PluralName   string `json:"plural_name"`
		TitleFieldID string `json:"title_field_id"`
		Color        string `json:"color"`
		Icon         string `json:"icon"`
		Description  string `json:"description"`
		Status       string `json:"status"`
	}

	properties := map[string]any{
		"type_id":        textField("The entity type's id from list_graph_types."),
		"name":           textField("Optional. The new name."),
		"plural_name":    textField("Optional. The new plural."),
		"title_field_id": textField("Optional. The id of a field of the same dataset to name entities by."),
		"status":         textField("Optional. One of experimental, active or deprecated."),
	}

	for name, field := range agentGraphLookFields {
		properties[name] = field
	}

	return newAgentTool(
		"update_graph_entity_type",
		"Changes an entity type made from a dataset. Give only what changes; its key, dataset and key field stay as they are.",
		objectSchema(properties, "type_id"),
		func(ctx context.Context, user model.User, inputJSON string) (string, error) {
			values := input{}

			err := readToolInput(inputJSON, &values)
			if err != nil {
				return "", err
			}

			typeID, err := requireToolText(values.TypeID, "type_id")
			if err != nil {
				return "", err
			}

			changes := []string{
				values.Name,
				values.PluralName,
				values.TitleFieldID,
				values.Color,
				values.Icon,
				values.Description,
				values.Status,
			}

			hasChange := slices.ContainsFunc(changes, func(value string) bool {
				return strings.TrimSpace(value) != ""
			})

			if !hasChange {
				return "", errors.New("give at least one field to change")
			}

			current, err := a.agentGraphEntityType(ctx, user, typeID)
			if err != nil {
				return "", err
			}

			typeInput := model.GraphEntityTypeInput{
				Key:           current.Key,
				Name:          agentTextOr(values.Name, current.Name),
				PluralName:    agentTextOr(values.PluralName, current.PluralName),
				Icon:          agentTextOr(values.Icon, current.Icon),
				Color:         agentTextOr(values.Color, current.Color),
				Status:        agentTextOr(values.Status, current.Status),
				Description:   agentTextOr(values.Description, current.Description),
				SourceID:      current.SourceID,
				KeyProperty:   current.KeyProperty,
				TitleProperty: agentTextOr(values.TitleFieldID, current.TitleProperty),
			}

			updated, appErr := a.UpdateGraphEntityType(ctx, user, current.ID, typeInput)
			if appErr != nil {
				return "", agentToolError(appErr)
			}

			return toolOutput(map[string]string{"result": "updated", "id": updated.ID, "key": updated.Key})
		},
	)
}

func (a *App) agentGraphEntityType(ctx context.Context, user model.User, typeID string) (*model.GraphEntityType, error) {
	types, appErr := a.GetGraphTypes(ctx, user)
	if appErr != nil {
		return nil, agentToolError(appErr)
	}

	for _, entityType := range types.EntityTypes {
		if entityType.ID != typeID {
			continue
		}

		if entityType.BuiltIn {
			return nil, errors.New("built-in types come from Collimato and cannot be changed")
		}

		return &entityType, nil
	}

	return nil, errAgentToolNotFound
}

func agentTextOr(value string, current string) string {
	trimmed := strings.TrimSpace(value)

	if trimmed == "" {
		return current
	}

	return trimmed
}
