// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package sqlstore

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"testing"

	"github.com/twigex/twigex/model"
)

func resetAgentTables(t *testing.T) {
	cleanTables(t,
		"agents",
		"agent_threads",
		"agent_messages",
	)
}

func testAgent(name string, createdBy string, isSystem bool) model.Agent {
	return model.Agent{
		ID:            model.NewID(),
		Name:          name,
		Instructions:  "Be brief.",
		ProviderID:    "openrouter-main",
		Model:         "test-model",
		ToolOverrides: map[string]bool{"search_messages": false},
		IsSystem:      isSystem,
		CreatedBy:     createdBy,
		CreatedAt:     100,
		UpdatedAt:     100,
	}
}

func testThread(userID string, updatedAt int64) model.AgentThread {
	return model.AgentThread{
		ID:          model.NewID(),
		AgentID:     model.NewID(),
		UserID:      userID,
		Title:       "Weekly report",
		ReplyStatus: model.AgentReplyReady,
		CreatedAt:   updatedAt,
		UpdatedAt:   updatedAt,
	}
}

func TestCreateAndGetAgent(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)
	ctx := context.Background()
	agent := testAgent("Report writer", "user-a", false)

	err := repo.CreateAgent(ctx, agent)
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}

	got, err := repo.GetAgent(ctx, agent.ID)
	if err != nil {
		t.Fatalf("GetAgent: %v", err)
	}

	if got.Name != agent.Name || got.Instructions != agent.Instructions || got.Model != agent.Model {
		t.Errorf("want %+v, got %+v", agent, got)
	}

	if len(got.ToolOverrides) != 1 || got.ToolOverrides["search_messages"] {
		t.Errorf("want search_messages switched off, got %v", got.ToolOverrides)
	}
}

func TestGetAgentMissing(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)

	_, err := repo.GetAgent(context.Background(), "missing")
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("want sql.ErrNoRows, got %v", err)
	}
}

func TestGetAgentsForUserShowsOwnAndSystemAgents(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)
	ctx := context.Background()

	own := testAgent("Mine", "user-a", false)
	system := testAgent("Company helper", "admin", true)
	someoneElses := testAgent("Not mine", "user-b", false)
	deleted := testAgent("Deleted", "user-a", false)

	for _, agent := range []model.Agent{own, system, someoneElses, deleted} {
		err := repo.CreateAgent(ctx, agent)
		if err != nil {
			t.Fatalf("CreateAgent: %v", err)
		}
	}

	err := repo.DeleteAgent(ctx, deleted.ID, 200)
	if err != nil {
		t.Fatalf("DeleteAgent: %v", err)
	}

	agents, err := repo.GetAgentsForUser(ctx, "user-a")
	if err != nil {
		t.Fatalf("GetAgentsForUser: %v", err)
	}

	if len(agents) != 2 {
		t.Fatalf("want 2 agents, got %d: %+v", len(agents), agents)
	}

	if agents[0].ID != system.ID || agents[1].ID != own.ID {
		t.Errorf("want the system agent first, then the user's own, got %s, %s", agents[0].Name, agents[1].Name)
	}
}

func TestUpdateAgent(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)
	ctx := context.Background()
	agent := testAgent("Old name", "user-a", false)

	err := repo.CreateAgent(ctx, agent)
	if err != nil {
		t.Fatalf("CreateAgent: %v", err)
	}

	agent.Name = "New name"
	agent.ToolOverrides = map[string]bool{}
	agent.Limits = model.AgentLimits{MaxSteps: 5, MaxTokens: 20000, TimeoutSeconds: 60}
	agent.UpdatedAt = 300

	err = repo.UpdateAgent(ctx, agent)
	if err != nil {
		t.Fatalf("UpdateAgent: %v", err)
	}

	got, err := repo.GetAgent(ctx, agent.ID)
	if err != nil {
		t.Fatalf("GetAgent: %v", err)
	}

	if got.Name != "New name" || len(got.ToolOverrides) != 0 || got.UpdatedAt != 300 {
		t.Errorf("unexpected agent after update: %+v", got)
	}

	if got.Limits != agent.Limits {
		t.Errorf("want limits %+v, got %+v", agent.Limits, got.Limits)
	}
}

func TestGetThreadsForUserNewestFirst(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)
	ctx := context.Background()

	older := testThread("user-a", 100)
	newer := testThread("user-a", 200)
	otherUser := testThread("user-b", 300)

	for _, thread := range []model.AgentThread{older, newer, otherUser} {
		err := repo.CreateThread(ctx, thread)
		if err != nil {
			t.Fatalf("CreateThread: %v", err)
		}
	}

	threads, err := repo.GetThreadsForUser(ctx, "user-a", false, 50)
	if err != nil {
		t.Fatalf("GetThreadsForUser: %v", err)
	}

	if len(threads) != 2 {
		t.Fatalf("want 2 threads, got %d", len(threads))
	}

	if threads[0].ID != newer.ID || threads[1].ID != older.ID {
		t.Errorf("want the newest thread first")
	}
}

func TestMarkWritingRepliesInterrupted(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)
	ctx := context.Background()

	writing := testThread("user-a", 100)
	writing.ReplyStatus = model.AgentReplyWriting
	ready := testThread("user-a", 100)

	for _, thread := range []model.AgentThread{writing, ready} {
		err := repo.CreateThread(ctx, thread)
		if err != nil {
			t.Fatalf("CreateThread: %v", err)
		}
	}

	err := repo.MarkWritingRepliesInterrupted(ctx, 500)
	if err != nil {
		t.Fatalf("MarkWritingRepliesInterrupted: %v", err)
	}

	gotWriting, err := repo.GetThread(ctx, writing.ID)
	if err != nil {
		t.Fatalf("GetThread: %v", err)
	}

	if gotWriting.ReplyStatus != model.AgentReplyInterrupted {
		t.Errorf("want %s, got %s", model.AgentReplyInterrupted, gotWriting.ReplyStatus)
	}

	gotReady, err := repo.GetThread(ctx, ready.ID)
	if err != nil {
		t.Fatalf("GetThread: %v", err)
	}

	if gotReady.ReplyStatus != model.AgentReplyReady {
		t.Errorf("want the ready thread untouched, got %s", gotReady.ReplyStatus)
	}
}

func TestEndThreadReplyKeepsTheReasonUntilTheNextReply(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)
	ctx := context.Background()

	thread := testThread("user-a", 100)

	err := repo.CreateThread(ctx, thread)
	if err != nil {
		t.Fatalf("CreateThread: %v", err)
	}

	err = repo.EndThreadReply(ctx, thread.ID, model.AgentReplyFailed, "timeout", 200)
	if err != nil {
		t.Fatalf("EndThreadReply: %v", err)
	}

	failed, err := repo.GetThread(ctx, thread.ID)
	if err != nil {
		t.Fatalf("GetThread: %v", err)
	}

	if failed.ReplyStatus != model.AgentReplyFailed || failed.FailureReason != "timeout" {
		t.Errorf("want failed with timeout, got %s with %q", failed.ReplyStatus, failed.FailureReason)
	}

	err = repo.SetThreadReplyStatus(ctx, thread.ID, model.AgentReplyWriting, 300)
	if err != nil {
		t.Fatalf("SetThreadReplyStatus: %v", err)
	}

	writing, err := repo.GetThread(ctx, thread.ID)
	if err != nil {
		t.Fatalf("GetThread: %v", err)
	}

	if writing.FailureReason != "" {
		t.Errorf("want the reason cleared, got %q", writing.FailureReason)
	}
}

func TestChangeThreadReplyStatusOnlyFromTheExpectedStatus(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)
	ctx := context.Background()

	thread := testThread("user-a", 100)
	thread.ReplyStatus = model.AgentReplyNeedsApproval

	err := repo.CreateThread(ctx, thread)
	if err != nil {
		t.Fatalf("CreateThread: %v", err)
	}

	changed, err := repo.ChangeThreadReplyStatus(ctx, thread.ID, model.AgentReplyNeedsApproval, model.AgentReplyWriting, 200)
	if err != nil {
		t.Fatalf("ChangeThreadReplyStatus: %v", err)
	}

	if !changed {
		t.Fatalf("want the first change to succeed")
	}

	changed, err = repo.ChangeThreadReplyStatus(ctx, thread.ID, model.AgentReplyNeedsApproval, model.AgentReplyWriting, 300)
	if err != nil {
		t.Fatalf("ChangeThreadReplyStatus: %v", err)
	}

	if changed {
		t.Errorf("want the second change refused")
	}

	got, err := repo.GetThread(ctx, thread.ID)
	if err != nil {
		t.Fatalf("GetThread: %v", err)
	}

	if got.ReplyStatus != model.AgentReplyWriting || got.UpdatedAt != 200 {
		t.Errorf("want writing at 200, got %s at %d", got.ReplyStatus, got.UpdatedAt)
	}
}

func TestMarkWritingRepliesInterruptedLeavesWaitingApprovals(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)
	ctx := context.Background()

	thread := testThread("user-a", 100)
	thread.ReplyStatus = model.AgentReplyNeedsApproval

	err := repo.CreateThread(ctx, thread)
	if err != nil {
		t.Fatalf("CreateThread: %v", err)
	}

	err = repo.MarkWritingRepliesInterrupted(ctx, 500)
	if err != nil {
		t.Fatalf("MarkWritingRepliesInterrupted: %v", err)
	}

	got, err := repo.GetThread(ctx, thread.ID)
	if err != nil {
		t.Fatalf("GetThread: %v", err)
	}

	if got.ReplyStatus != model.AgentReplyNeedsApproval {
		t.Errorf("want the approval still waiting, got %s", got.ReplyStatus)
	}
}

func TestAddMessagesNumbersThemInOrder(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)
	ctx := context.Background()
	thread := testThread("user-a", 100)

	err := repo.CreateThread(ctx, thread)
	if err != nil {
		t.Fatalf("CreateThread: %v", err)
	}

	firstBatch := []model.AgentMessage{
		{ID: model.NewID(), ThreadID: thread.ID, Role: model.AgentRoleUser, Text: "Hello", CreatedAt: 100},
	}

	secondBatch := []model.AgentMessage{
		{
			ID:       model.NewID(),
			ThreadID: thread.ID,
			Role:     model.AgentRoleAgent,
			ToolCalls: []model.AgentToolCall{
				{ID: "call-1", ToolName: "search_messages", InputJSON: `{"query":"budget"}`},
			},
			InputTokens:  10,
			OutputTokens: 5,
			CreatedAt:    101,
		},
		{ID: model.NewID(), ThreadID: thread.ID, Role: model.AgentRoleToolResult, Text: "no results", ToolCallID: "call-1", IsError: true, CreatedAt: 101},
		{ID: model.NewID(), ThreadID: thread.ID, Role: model.AgentRoleAgent, Text: "Nothing found.", CreatedAt: 101},
	}

	err = repo.AddMessages(ctx, firstBatch)
	if err != nil {
		t.Fatalf("AddMessages first batch: %v", err)
	}

	err = repo.AddMessages(ctx, secondBatch)
	if err != nil {
		t.Fatalf("AddMessages second batch: %v", err)
	}

	messages, err := repo.GetMessages(ctx, thread.ID)
	if err != nil {
		t.Fatalf("GetMessages: %v", err)
	}

	if len(messages) != 4 {
		t.Fatalf("want 4 messages, got %d", len(messages))
	}

	for index, message := range messages {
		if message.Position != index {
			t.Errorf("message %d: want position %d, got %d", index, index, message.Position)
		}
	}

	toolCallMessage := messages[1]
	if len(toolCallMessage.ToolCalls) != 1 || toolCallMessage.ToolCalls[0].InputJSON != `{"query":"budget"}` {
		t.Errorf("want the tool call kept, got %+v", toolCallMessage.ToolCalls)
	}

	if toolCallMessage.InputTokens != 10 || toolCallMessage.OutputTokens != 5 {
		t.Errorf("want tokens 10/5, got %d/%d", toolCallMessage.InputTokens, toolCallMessage.OutputTokens)
	}

	toolResult := messages[2]
	if toolResult.ToolCallID != "call-1" || !toolResult.IsError {
		t.Errorf("unexpected tool result: %+v", toolResult)
	}

	if messages[3].Text != "Nothing found." {
		t.Errorf("want the answer last, got %q", messages[3].Text)
	}
}

func TestGetMessagePageGivesWholeTurns(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)
	ctx := context.Background()
	thread := testThread("user-a", 100)

	err := repo.CreateThread(ctx, thread)
	if err != nil {
		t.Fatalf("CreateThread: %v", err)
	}

	roles := []string{
		model.AgentRoleUser, model.AgentRoleAgent,
		model.AgentRoleUser, model.AgentRoleAgent, model.AgentRoleToolResult, model.AgentRoleAgent,
		model.AgentRoleUser, model.AgentRoleAgent,
	}

	messages := []model.AgentMessage{}

	for index, role := range roles {
		message := model.AgentMessage{
			ID:        model.NewID(),
			ThreadID:  thread.ID,
			Role:      role,
			Text:      "message",
			CreatedAt: int64(100 + index),
		}

		messages = append(messages, message)
	}

	err = repo.AddMessages(ctx, messages)
	if err != nil {
		t.Fatalf("AddMessages: %v", err)
	}

	newest, err := repo.GetMessagePage(ctx, thread.ID, 0, 2)
	if err != nil {
		t.Fatalf("GetMessagePage newest: %v", err)
	}

	if !slices.Equal(messagePositions(newest), []int{2, 3, 4, 5, 6, 7}) {
		t.Errorf("want the last two turns, got positions %v", messagePositions(newest))
	}

	older, err := repo.GetMessagePage(ctx, thread.ID, 2, 2)
	if err != nil {
		t.Fatalf("GetMessagePage older: %v", err)
	}

	if !slices.Equal(messagePositions(older), []int{0, 1}) {
		t.Errorf("want the one turn before, got positions %v", messagePositions(older))
	}

	after, err := repo.GetMessagesAfter(ctx, thread.ID, 3)
	if err != nil {
		t.Fatalf("GetMessagesAfter: %v", err)
	}

	if !slices.Equal(messagePositions(after), []int{4, 5, 6, 7}) {
		t.Errorf("want every message after position 3, got positions %v", messagePositions(after))
	}
}

func messagePositions(messages []model.AgentMessage) []int {
	positions := []int{}

	for _, message := range messages {
		positions = append(positions, message.Position)
	}

	return positions
}

func TestDeleteThreadRemovesOnlyThatThread(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)
	ctx := context.Background()

	deleted := testThread("user-a", 100)
	kept := testThread("user-a", 100)

	for _, thread := range []model.AgentThread{deleted, kept} {
		err := repo.CreateThread(ctx, thread)
		if err != nil {
			t.Fatalf("CreateThread: %v", err)
		}

		message := model.AgentMessage{ID: model.NewID(), ThreadID: thread.ID, Role: model.AgentRoleUser, Text: "Hello", CreatedAt: 100}

		err = repo.AddMessages(ctx, []model.AgentMessage{message})
		if err != nil {
			t.Fatalf("AddMessages: %v", err)
		}
	}

	err := repo.DeleteThread(ctx, deleted.ID)
	if err != nil {
		t.Fatalf("DeleteThread: %v", err)
	}

	_, err = repo.GetThread(ctx, deleted.ID)
	if !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("want the thread gone, got %v", err)
	}

	messages, err := repo.GetMessages(ctx, deleted.ID)
	if err != nil || len(messages) != 0 {
		t.Errorf("want no messages left, got %d (%v)", len(messages), err)
	}

	messages, err = repo.GetMessages(ctx, kept.ID)
	if err != nil || len(messages) != 1 {
		t.Errorf("want the other thread's message kept, got %d (%v)", len(messages), err)
	}
}

func TestAddMessagesToADeletedThreadFails(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)
	ctx := context.Background()
	thread := testThread("user-a", 100)

	err := repo.CreateThread(ctx, thread)
	if err != nil {
		t.Fatalf("CreateThread: %v", err)
	}

	err = repo.DeleteThread(ctx, thread.ID)
	if err != nil {
		t.Fatalf("DeleteThread: %v", err)
	}

	message := model.AgentMessage{ID: model.NewID(), ThreadID: thread.ID, Role: model.AgentRoleUser, Text: "Hello", CreatedAt: 100}

	err = repo.AddMessages(ctx, []model.AgentMessage{message})
	if !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("want sql.ErrNoRows, got %v", err)
	}

	messages, err := repo.GetMessages(ctx, thread.ID)
	if err != nil || len(messages) != 0 {
		t.Errorf("want no messages saved, got %d (%v)", len(messages), err)
	}
}

func TestRenameThreadKeepsItsPlaceInTheList(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)
	ctx := context.Background()

	thread := testThread("user-a", 100)

	err := repo.CreateThread(ctx, thread)
	if err != nil {
		t.Fatalf("CreateThread: %v", err)
	}

	err = repo.RenameThread(ctx, thread.ID, "Weekly report")
	if err != nil {
		t.Fatalf("RenameThread: %v", err)
	}

	renamed, err := repo.GetThread(ctx, thread.ID)
	if err != nil {
		t.Fatalf("GetThread: %v", err)
	}

	if renamed.Title != "Weekly report" || renamed.UpdatedAt != thread.UpdatedAt {
		t.Errorf("want the new title and the same updated_at, got %q at %d", renamed.Title, renamed.UpdatedAt)
	}
}

func TestArchivedThreadsAreListedApart(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)
	ctx := context.Background()

	inUse := testThread("user-a", 100)
	archived := testThread("user-a", 200)

	for _, thread := range []model.AgentThread{inUse, archived} {
		err := repo.CreateThread(ctx, thread)
		if err != nil {
			t.Fatalf("CreateThread: %v", err)
		}
	}

	err := repo.SetThreadArchivedAt(ctx, archived.ID, 300)
	if err != nil {
		t.Fatalf("SetThreadArchivedAt: %v", err)
	}

	listed, err := repo.GetThreadsForUser(ctx, "user-a", false, 50)
	if err != nil {
		t.Fatalf("GetThreadsForUser: %v", err)
	}

	if len(listed) != 1 || listed[0].ID != inUse.ID {
		t.Errorf("want only the thread in use, got %+v", listed)
	}

	listed, err = repo.GetThreadsForUser(ctx, "user-a", true, 50)
	if err != nil {
		t.Fatalf("GetThreadsForUser archived: %v", err)
	}

	if len(listed) != 1 || listed[0].ID != archived.ID || listed[0].ArchivedAt != 300 || listed[0].UpdatedAt != 200 {
		t.Errorf("want only the archived thread, archived at 300 and updated at 200, got %+v", listed)
	}
}

func TestReplaceMessagesFromDropsTheLaterOnes(t *testing.T) {
	db := requireDB(t)
	resetAgentTables(t)

	repo := NewAgentRepository(db)
	ctx := context.Background()
	thread := testThread("user-a", 100)

	err := repo.CreateThread(ctx, thread)
	if err != nil {
		t.Fatalf("CreateThread: %v", err)
	}

	history := []model.AgentMessage{
		{ID: model.NewID(), ThreadID: thread.ID, Role: model.AgentRoleUser, Text: "First", CreatedAt: 100},
		{ID: model.NewID(), ThreadID: thread.ID, Role: model.AgentRoleAgent, Text: "First answer", CreatedAt: 101},
		{ID: model.NewID(), ThreadID: thread.ID, Role: model.AgentRoleUser, Text: "Second", CreatedAt: 102},
		{ID: model.NewID(), ThreadID: thread.ID, Role: model.AgentRoleAgent, Text: "Second answer", CreatedAt: 103},
	}

	err = repo.AddMessages(ctx, history)
	if err != nil {
		t.Fatalf("AddMessages: %v", err)
	}

	edited := model.AgentMessage{ID: model.NewID(), ThreadID: thread.ID, Role: model.AgentRoleUser, Text: "Second, edited", CreatedAt: 104}

	err = repo.ReplaceMessagesFrom(ctx, thread.ID, history[2].ID, []model.AgentMessage{edited})
	if err != nil {
		t.Fatalf("ReplaceMessagesFrom: %v", err)
	}

	messages, err := repo.GetMessages(ctx, thread.ID)
	if err != nil {
		t.Fatalf("GetMessages: %v", err)
	}

	if len(messages) != 3 {
		t.Fatalf("want the first turn and the edit, got %d messages", len(messages))
	}

	last := messages[2]
	if last.ID != edited.ID || last.Position != 2 || last.Text != "Second, edited" {
		t.Errorf("want the edit in the old message's place, got %+v", last)
	}

	again := model.AgentMessage{ID: model.NewID(), ThreadID: thread.ID, Role: model.AgentRoleUser, Text: "From an old screen", CreatedAt: 105}

	err = repo.ReplaceMessagesFrom(ctx, thread.ID, history[2].ID, []model.AgentMessage{again})
	if !errors.Is(err, model.ErrAgentMessageGone) {
		t.Fatalf("want a replaced message refused, got %v", err)
	}

	messages, err = repo.GetMessages(ctx, thread.ID)
	if err != nil {
		t.Fatalf("GetMessages: %v", err)
	}

	if len(messages) != 3 || messages[2].ID != edited.ID {
		t.Errorf("want the earlier edit kept, got %+v", messages)
	}
}
