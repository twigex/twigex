// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import "encoding/json"

// Some OpenAI-compatible servers, often local ones, report no token usage.
// The token limit then counts an estimate of about four characters a token,
// so it still stops a reply that runs too long.
const estimatedCharactersPerToken = 4

func estimateRequestTokens(request ProviderRequest) int64 {
	characters := len(request.Instructions)

	for _, message := range request.Messages {
		characters += len(message.Text)
		characters += toolCallCharacters(message.ToolCalls)
	}

	for _, tool := range request.Tools {
		schema, _ := json.Marshal(tool.InputSchema)

		characters += len(tool.Name) + len(tool.Description) + len(schema)
	}

	return int64(characters / estimatedCharactersPerToken)
}

func estimateReplyTokens(text string, toolCalls []ToolCall) int64 {
	characters := len(text) + toolCallCharacters(toolCalls)

	return int64(characters / estimatedCharactersPerToken)
}

func toolCallCharacters(toolCalls []ToolCall) int {
	characters := 0

	for _, toolCall := range toolCalls {
		characters += len(toolCall.ToolName) + len(toolCall.InputJSON)
	}

	return characters
}
