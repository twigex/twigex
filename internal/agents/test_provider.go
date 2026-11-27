// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"errors"
)

type TestProvider struct {
	Replies  []ProviderReply
	Requests []ProviderRequest
}

func (p *TestProvider) StreamReply(ctx context.Context, request ProviderRequest, onText func(text string)) (ProviderReply, error) {
	p.Requests = append(p.Requests, request)

	replyIndex := len(p.Requests) - 1
	if replyIndex >= len(p.Replies) {
		return ProviderReply{}, errors.New("the test provider has no more replies")
	}

	reply := p.Replies[replyIndex]

	if reply.Text != "" {
		onText(reply.Text)
	}

	return reply, nil
}
