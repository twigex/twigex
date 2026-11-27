// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"strings"
	"testing"
)

func turn(userText string, agentText string) []Message {
	toolCall := ToolCall{ID: "call-" + userText, ToolName: "echo", InputJSON: `{"text":"hi"}`}

	return []Message{
		{Role: RoleUser, Text: userText},
		{Role: RoleAgent, ToolCalls: []ToolCall{toolCall}},
		{Role: RoleToolResult, Text: "hi", ToolCallID: toolCall.ID},
		{Role: RoleAgent, Text: agentText},
	}
}

func joinTurns(turns ...[]Message) []Message {
	messages := []Message{}

	for _, turnMessages := range turns {
		messages = append(messages, turnMessages...)
	}

	return messages
}

func TestTrimHistoryKeepsEverythingThatFits(t *testing.T) {
	messages := joinTurns(turn("first", "one"), turn("second", "two"))

	trimmed, wasTrimmed := TrimHistory(messages, 1000)

	if wasTrimmed || len(trimmed) != len(messages) {
		t.Errorf("want all %d messages kept, got %d (trimmed %v)", len(messages), len(trimmed), wasTrimmed)
	}
}

func TestTrimHistoryDropsTheOldestTurns(t *testing.T) {
	longText := strings.Repeat("x", 500)
	messages := joinTurns(turn("first", longText), turn("second", "two"), turn("third", "three"))

	trimmed, wasTrimmed := TrimHistory(messages, 200)

	if !wasTrimmed {
		t.Fatalf("want the history trimmed")
	}

	if len(trimmed) != 8 || trimmed[0].Text != "second" {
		t.Errorf("want the last two turns starting at the user message, got %+v", trimmed)
	}
}

func TestTrimHistoryAlwaysKeepsTheLastTurn(t *testing.T) {
	longText := strings.Repeat("x", 500)
	messages := joinTurns(turn("first", "one"), turn("second", longText))

	trimmed, wasTrimmed := TrimHistory(messages, 10)

	if !wasTrimmed {
		t.Fatalf("want the history trimmed")
	}

	if len(trimmed) != 4 || trimmed[0].Text != "second" {
		t.Errorf("want only the last turn, got %+v", trimmed)
	}
}

func TestTrimHistoryWithoutAUserMessageKeepsEverything(t *testing.T) {
	messages := []Message{{Role: RoleAgent, Text: strings.Repeat("x", 500)}}

	trimmed, wasTrimmed := TrimHistory(messages, 10)

	if wasTrimmed || len(trimmed) != 1 {
		t.Errorf("want the message kept, got %d (trimmed %v)", len(trimmed), wasTrimmed)
	}
}
