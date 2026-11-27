// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"errors"
	"slices"

	"github.com/anthropics/anthropic-sdk-go"
)

// OpenRouter lists several hundred models; this keeps a runaway list, such as
// from a misbehaving local server, from growing without end.
const maxListedModels = 2000

type modelLister interface {
	ListModels(ctx context.Context) ([]string, error)
}

func ListModels(ctx context.Context, kind string, baseURL string, apiKey string) ([]string, error) {
	provider, err := NewProvider(kind, baseURL, apiKey)
	if err != nil {
		return nil, err
	}

	lister, canList := provider.(modelLister)
	if !canList {
		return nil, errors.New("this provider cannot list its models")
	}

	models, err := lister.ListModels(ctx)
	if err != nil {
		return nil, err
	}

	slices.Sort(models)

	return slices.Compact(models), nil
}

func (p *OpenAIProvider) ListModels(ctx context.Context) ([]string, error) {
	models := []string{}
	pages := p.client.Models.ListAutoPaging(ctx)

	for pages.Next() && len(models) < maxListedModels {
		models = append(models, pages.Current().ID)
	}

	err := pages.Err()
	if err != nil {
		return nil, err
	}

	return models, nil
}

func (p *AnthropicProvider) ListModels(ctx context.Context) ([]string, error) {
	models := []string{}
	params := anthropic.ModelListParams{Limit: anthropic.Int(1000)}
	pages := p.client.Models.ListAutoPaging(ctx, params)

	for pages.Next() && len(models) < maxListedModels {
		models = append(models, pages.Current().ID)
	}

	err := pages.Err()
	if err != nil {
		return nil, err
	}

	return models, nil
}
