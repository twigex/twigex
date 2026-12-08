// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"fmt"
	"slices"
)

// Tool results longer than this, from before the newest user message, are
// sent as a short note instead. Results of the reply being written are
// always sent whole.
const oldToolResultMaxCharacters = 1000

// ShortenOldToolResults replaces long tool results from earlier replies with
// a note. The model has usually answered from them already, and otherwise
// they would be sent again on every step of every later reply. The call
// itself stays, so the model can see what it asked and make it again.
func ShortenOldToolResults(messages []Message) []Message {
	return shortenToolResultsBefore(messages, lastTurnStart(messages))
}

// shortenReplyToolResults shortens every long tool result before the last
// step, the ones the model has already read and taken a step after. The last
// step's results are kept whole, as the model has not read them yet.
func shortenReplyToolResults(messages []Message) []Message {
	return shortenToolResultsBefore(messages, lastAgentMessage(messages))
}

func shortenToolResultsBefore(messages []Message, end int) []Message {
	shortened := slices.Clone(messages)
	toolNames := map[string]string{}

	for index := 0; index < end; index++ {
		message := shortened[index]

		for _, toolCall := range message.ToolCalls {
			toolNames[toolCall.ID] = toolCall.ToolName
		}

		if message.Role != RoleToolResult || len(message.Text) <= oldToolResultMaxCharacters {
			continue
		}

		toolName := toolNames[message.ToolCallID]
		shortened[index].Text = fmt.Sprintf("[The %s result (%d characters) was left out to save space. Call the tool again if you need it.]", toolName, len(message.Text))
	}

	return shortened
}

// TrimHistory leaves out the oldest turns when the history is longer than
// maxCharacters, and reports whether it did. A turn starts at a user
// message, so a tool call is never sent without its result. The last turn is
// always kept, even when it alone is longer than maxCharacters.
//
// It cuts only at fixed points, one for every half of maxCharacters counted
// from the start of the conversation, so the history keeps the same first
// message until it has filled up again. Providers cache a request up to its
// first change, and a start that moved on every new message would make them
// read the whole history again each time.
func TrimHistory(messages []Message, maxCharacters int) ([]Message, bool) {
	if historySize(messages) <= maxCharacters {
		return messages, false
	}

	for _, start := range cutPoints(messages, maxCharacters/2) {
		if historySize(messages[start:]) <= maxCharacters {
			return messages[start:], true
		}
	}

	return newestTurnsThatFit(messages, maxCharacters)
}

// cutPoints are the first turn starts after each multiple of step characters.
// They depend only on the messages before them, so new messages never move
// them.
func cutPoints(messages []Message, step int) []int {
	if step < 1 {
		step = 1
	}

	points := []int{}
	nextMark := step
	sizeBefore := 0

	for index, message := range messages {
		isTurnStart := index > 0 && message.Role == RoleUser

		if isTurnStart && sizeBefore >= nextMark {
			points = append(points, index)

			for nextMark <= sizeBefore {
				nextMark += step
			}
		}

		sizeBefore += messageSize(message)
	}

	return points
}

// newestTurnsThatFit is used when no cut point leaves few enough characters,
// for example when the last turns alone are very long.
func newestTurnsThatFit(messages []Message, maxCharacters int) ([]Message, bool) {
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

func lastAgentMessage(messages []Message) int {
	for index := len(messages) - 1; index >= 0; index-- {
		if messages[index].Role == RoleAgent {
			return index
		}
	}

	return 0
}

func lastTurnStart(messages []Message) int {
	for index := len(messages) - 1; index >= 0; index-- {
		if messages[index].Role == RoleUser {
			return index
		}
	}

	return 0
}

func historySize(messages []Message) int {
	size := 0

	for _, message := range messages {
		size += messageSize(message)
	}

	return size
}

func messageSize(message Message) int {
	size := len(message.Text)

	for _, toolCall := range message.ToolCalls {
		size += len(toolCall.ToolName)
		size += len(toolCall.InputJSON)
	}

	return size
}
