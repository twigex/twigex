// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package agents

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// RoleSummary marks a summary of the conversation before the turn it was
// made in. It is never sent as a message of its own.
const RoleSummary Role = "summary"

var ErrNothingToSummarize = errors.New("there is nothing before the last turn to summarize")

const summaryInstructions = `You summarize a conversation between a user and an AI agent so the agent can carry on without the full text.
Keep what the agent needs later: the user's goals and requests, decisions made, facts and numbers found, names and IDs of things the agent looked at or changed, and anything still open.
Leave out greetings, repetition and tool output that did not matter. Write in the language of the conversation, as short notes, at most about 400 words.
Write only the summary.`

const summaryCutNote = "[The start of this part was left out because it was too long.]"

// SummarizedHistory splits off the newest summary. The turns it replaced are
// left out of the messages, and its text is returned separately. Without a
// summary the messages are returned as they are.
func SummarizedHistory(messages []Message) (string, []Message) {
	summaryIndex := -1

	for index, message := range messages {
		if message.Role == RoleSummary {
			summaryIndex = index
		}
	}

	if summaryIndex == -1 {
		return "", messages
	}

	turnStart := turnStartBefore(messages, summaryIndex)

	rest := []Message{}

	for _, message := range messages[turnStart:] {
		if message.Role != RoleSummary {
			rest = append(rest, message)
		}
	}

	return messages[summaryIndex].Text, rest
}

func turnStartBefore(messages []Message, index int) int {
	for position := index; position >= 0; position-- {
		if messages[position].Role == RoleUser {
			return position
		}
	}

	return index + 1
}

// CanSummarize reports whether there is anything before the last turn that
// the newest summary does not already hold.
func CanSummarize(messages []Message) bool {
	_, rest := SummarizedHistory(messages)

	return lastTurnStart(rest) > 0
}

type SummaryRequest struct {
	Provider        Provider
	Model           string
	PreviousSummary string
	Messages        []Message

	// MaxCharacters is how much of the conversation may be sent; when it is
	// longer, its start is left out.
	MaxCharacters int
}

// Summarize writes a summary of everything before the last turn of
// request.Messages, which stays as it is.
func Summarize(ctx context.Context, request SummaryRequest) (string, TokenUsage, error) {
	lastTurn := lastTurnStart(request.Messages)
	if lastTurn == 0 {
		return "", TokenUsage{}, ErrNothingToSummarize
	}

	transcript := summaryTranscript(request.PreviousSummary, request.Messages[:lastTurn], request.MaxCharacters)

	providerRequest := ProviderRequest{
		Model:        request.Model,
		Instructions: summaryInstructions,
		Messages:     []Message{{Role: RoleUser, Text: transcript}},
	}

	reply, err := request.Provider.StreamReply(ctx, providerRequest, func(string) {})
	if err != nil {
		return "", TokenUsage{}, err
	}

	summary := strings.TrimSpace(reply.Text)
	if summary == "" {
		return "", reply.TokenUsage, errors.New("the model wrote an empty summary")
	}

	return summary, reply.TokenUsage, nil
}

// summaryTranscript writes the conversation out as text, since tool calls
// sent as messages would need the tools too.
func summaryTranscript(previousSummary string, messages []Message, maxCharacters int) string {
	toolNames := map[string]string{}
	lines := []string{}

	for _, message := range messages {
		switch message.Role {
		case RoleUser:
			lines = append(lines, "User: "+message.Text)

		case RoleAgent:
			if message.Text != "" {
				lines = append(lines, "Agent: "+message.Text)
			}

			for _, toolCall := range message.ToolCalls {
				toolNames[toolCall.ID] = toolCall.ToolName
				lines = append(lines, fmt.Sprintf("Agent used %s with %s", toolCall.ToolName, toolCall.InputJSON))
			}

		case RoleToolResult:
			lines = append(lines, fmt.Sprintf("Result of %s: %s", toolNames[message.ToolCallID], message.Text))
		}
	}

	conversation := strings.Join(lines, "\n\n")

	if maxCharacters > 0 && len(conversation) > maxCharacters {
		conversation = summaryCutNote + "\n\n" + lastCharacters(conversation, maxCharacters)
	}

	if previousSummary == "" {
		return "Summarize this conversation:\n\n" + conversation
	}

	return "Summary of the conversation before this part:\n\n" + previousSummary +
		"\n\nSummarize the conversation so far, the part above and this part together:\n\n" + conversation
}

// lastCharacters keeps the end of text, starting at a whole line.
func lastCharacters(text string, count int) string {
	end := text[len(text)-count:]

	lineStart := strings.Index(end, "\n")
	if lineStart == -1 {
		return end
	}

	return end[lineStart+1:]
}
