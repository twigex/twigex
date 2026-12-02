// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import "encoding/json"

// Some OpenAI-compatible servers, often local ones, report no token usage.
// The token limit then counts an estimate of about four characters a token,
// so it still stops a reply that runs too long.
const estimatedCharactersPerToken = 4

type requestSize struct {
	tools        int64
	instructions int64
	messages     int64
	toolResults  map[string]int64
}

func (s requestSize) total() int64 {
	total := s.tools + s.instructions + s.messages

	for _, tokens := range s.toolResults {
		total += tokens
	}

	return total
}

func estimateRequestTokens(request ProviderRequest) int64 {
	return estimateRequestSize(request).total()
}

// estimateRequestSize splits the request into its parts, with tool results
// counted by the tool that returned them.
func estimateRequestSize(request ProviderRequest) requestSize {
	size := requestSize{
		instructions: estimatedTokens(len(request.Instructions)),
		toolResults:  map[string]int64{},
	}

	toolNames := map[string]string{}
	messageCharacters := 0

	for _, message := range request.Messages {
		for _, toolCall := range message.ToolCalls {
			toolNames[toolCall.ID] = toolCall.ToolName
		}

		if message.Role == RoleToolResult {
			toolName := toolNames[message.ToolCallID]
			size.toolResults[toolName] += estimatedTokens(len(message.Text))

			continue
		}

		messageCharacters += len(message.Text)
		messageCharacters += toolCallCharacters(message.ToolCalls)
	}

	size.messages = estimatedTokens(messageCharacters)

	size.tools = estimatedTokens(toolDefinitionCharacters(request.Tools))

	return size
}

// EstimateToolTokens is about how many tokens the tools' descriptions take
// in every request.
func EstimateToolTokens(tools []Tool) int {
	definitions := []ToolDefinition{}

	for _, tool := range tools {
		definitions = append(definitions, tool.Definition())
	}

	return int(estimatedTokens(toolDefinitionCharacters(definitions)))
}

func toolDefinitionCharacters(definitions []ToolDefinition) int {
	characters := 0

	for _, definition := range definitions {
		schema, _ := json.Marshal(definition.InputSchema)

		characters += len(definition.Name) + len(definition.Description) + len(schema)
	}

	return characters
}

func estimatedTokens(characters int) int64 {
	return int64(characters / estimatedCharactersPerToken)
}

func estimateReplyTokens(text string, toolCalls []ToolCall) int64 {
	characters := len(text) + toolCallCharacters(toolCalls)

	return estimatedTokens(characters)
}

func toolCallCharacters(toolCalls []ToolCall) int {
	characters := 0

	for _, toolCall := range toolCalls {
		characters += len(toolCall.ToolName) + len(toolCall.InputJSON)
	}

	return characters
}
