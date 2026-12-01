// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"fmt"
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

func TestTrimHistoryKeepsTheSameStartWhileNewTurnsArrive(t *testing.T) {
	messages := []Message{}
	starts := []string{}

	for number := range 30 {
		messages = append(messages, turn(fmt.Sprintf("question %d", number), strings.Repeat("x", 100))...)

		trimmed, wasTrimmed := TrimHistory(messages, 1000)
		if wasTrimmed {
			starts = append(starts, trimmed[0].Text)
		}
	}

	changes := 0

	for index := 1; index < len(starts); index++ {
		if starts[index] != starts[index-1] {
			changes++
		}
	}

	if len(starts) < 10 {
		t.Fatalf("want the history trimmed on most turns, got %d", len(starts))
	}

	if changes > len(starts)/3 {
		t.Errorf("want the first message to change rarely, it changed %d times in %d trims: %v", changes, len(starts), starts)
	}
}

func TestTrimHistoryStaysWithinTheLimitAfterACut(t *testing.T) {
	messages := []Message{}

	for number := range 30 {
		messages = append(messages, turn(fmt.Sprintf("question %d", number), strings.Repeat("x", 100))...)

		trimmed, _ := TrimHistory(messages, 1000)

		if historySize(trimmed) > 1000 {
			t.Fatalf("after turn %d, want at most 1000 characters, got %d", number, historySize(trimmed))
		}
	}
}

func TestShortenOldToolResultsShortensOnlyLongResultsFromEarlierReplies(t *testing.T) {
	longResult := strings.Repeat("r", 3000)

	messages := []Message{
		{Role: RoleUser, Text: "first"},
		{Role: RoleAgent, ToolCalls: []ToolCall{
			{ID: "old-long", ToolName: "query_dataset", InputJSON: "{}"},
			{ID: "old-short", ToolName: "echo", InputJSON: "{}"},
		}},
		{Role: RoleToolResult, ToolCallID: "old-long", Text: longResult},
		{Role: RoleToolResult, ToolCallID: "old-short", Text: "short"},
		{Role: RoleAgent, Text: "Revenue grew."},
		{Role: RoleUser, Text: "second"},
		{Role: RoleAgent, ToolCalls: []ToolCall{{ID: "current", ToolName: "query_dataset", InputJSON: "{}"}}},
		{Role: RoleToolResult, ToolCallID: "current", Text: longResult},
	}

	shortened := ShortenOldToolResults(messages)

	if !strings.HasPrefix(shortened[2].Text, "[The query_dataset result (3000 characters) was left out") {
		t.Errorf("want the old long result replaced with a note, got %q", shortened[2].Text)
	}

	if shortened[3].Text != "short" {
		t.Errorf("want a short old result kept, got %q", shortened[3].Text)
	}

	if shortened[7].Text != longResult {
		t.Error("want the result of the reply being written kept whole")
	}

	if messages[2].Text != longResult {
		t.Error("want the original messages left unchanged")
	}
}
