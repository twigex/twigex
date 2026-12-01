// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

// TrimHistory keeps the newest turns that fit in maxCharacters and reports
// whether older ones were left out. A turn starts at a user message, so a
// tool call is never sent without its result. The last turn is always kept,
// even when it alone is longer than maxCharacters.
func TrimHistory(messages []Message, maxCharacters int) ([]Message, bool) {
	start := len(messages)
	size := 0

	for index := len(messages) - 1; index >= 0; index-- {
		size += messageSize(messages[index])

		if messages[index].Role != RoleUser {
			continue
		}

		keptATurn := start < len(messages)
		if keptATurn && size > maxCharacters {
			break
		}

		start = index
	}

	if start == len(messages) {
		return messages, false
	}

	return messages[start:], start > 0
}

func messageSize(message Message) int {
	size := len(message.Text)

	for _, toolCall := range message.ToolCalls {
		size += len(toolCall.ToolName)
		size += len(toolCall.InputJSON)
	}

	return size
}
