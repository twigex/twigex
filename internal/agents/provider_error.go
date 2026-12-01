// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/openai/openai-go/v3"
)

type ProviderProblem string

const (
	ProblemKey         ProviderProblem = "provider_key"
	ProblemLimit       ProviderProblem = "provider_limit"
	ProblemModel       ProviderProblem = "provider_model"
	ProblemTooLong     ProviderProblem = "provider_too_long"
	ProblemUnavailable ProviderProblem = "provider_unavailable"
	ProblemRejected    ProviderProblem = "provider_rejected"
)

type ProviderError struct {
	Problem ProviderProblem
	Err     error
}

func (e *ProviderError) Error() string {
	return e.Err.Error()
}

func (e *ProviderError) Unwrap() error {
	return e.Err
}

func anthropicError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return err
	}

	var apiErr *anthropic.Error
	if !errors.As(err, &apiErr) {
		return &ProviderError{Problem: ProblemUnavailable, Err: err}
	}

	tooLong := strings.Contains(apiErr.Error(), "prompt is too long")
	problem := statusProblem(apiErr.StatusCode, tooLong)

	return &ProviderError{Problem: problem, Err: err}
}

func openAIError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return err
	}

	var apiErr *openai.Error
	if !errors.As(err, &apiErr) {
		return &ProviderError{Problem: ProblemUnavailable, Err: err}
	}

	tooLong := apiErr.Code == "context_length_exceeded"
	problem := statusProblem(apiErr.StatusCode, tooLong)

	return &ProviderError{Problem: problem, Err: err}
}

func statusProblem(statusCode int, tooLong bool) ProviderProblem {
	if tooLong {
		return ProblemTooLong
	}

	switch {
	case statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden:
		return ProblemKey
	case statusCode == http.StatusPaymentRequired || statusCode == http.StatusTooManyRequests:
		return ProblemLimit
	case statusCode == http.StatusNotFound:
		return ProblemModel
	case statusCode == http.StatusRequestEntityTooLarge:
		return ProblemTooLong
	case statusCode >= http.StatusInternalServerError:
		return ProblemUnavailable
	default:
		return ProblemRejected
	}
}
