// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/twigex/twigex/model"
)

type agentRepository struct {
	Db *sql.DB
}

const (
	agentColumns        = "id, name, instructions, provider_id, model, tool_overrides, is_system, max_steps, max_tokens, timeout_seconds, created_by, created_at, updated_at, deleted_at"
	agentThreadColumns  = "id, agent_id, user_id, title, reply_status, failure_reason, created_at, updated_at, archived_at"
	agentMessageColumns = "id, thread_id, position, role, text, tool_calls, tool_call_id, is_error, input_tokens, output_tokens, created_at"
)

type agentRowScanner interface {
	Scan(dest ...any) error
}

func NewAgentRepository(db *sql.DB) *agentRepository {
	return &agentRepository{Db: db}
}

func (r *agentRepository) CreateAgent(ctx context.Context, agent model.Agent) error {
	toolOverrides, err := agentToolOverridesValue(agent.ToolOverrides)
	if err != nil {
		return err
	}

	_, err = r.Db.ExecContext(ctx,
		"INSERT INTO agents ("+agentColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)",
		agent.ID,
		agent.Name,
		nullableString(agent.Instructions),
		agent.ProviderID,
		agent.Model,
		toolOverrides,
		agent.IsSystem,
		agent.Limits.MaxSteps,
		agent.Limits.MaxTokens,
		agent.Limits.TimeoutSeconds,
		agent.CreatedBy,
		agent.CreatedAt,
		agent.UpdatedAt,
	)

	return err
}

func (r *agentRepository) UpdateAgent(ctx context.Context, agent model.Agent) error {
	toolOverrides, err := agentToolOverridesValue(agent.ToolOverrides)
	if err != nil {
		return err
	}

	_, err = r.Db.ExecContext(ctx,
		`UPDATE agents
		 SET name = ?, instructions = ?, provider_id = ?, model = ?, tool_overrides = ?, is_system = ?,
		     max_steps = ?, max_tokens = ?, timeout_seconds = ?, updated_at = ?
		 WHERE id = ? AND deleted_at = 0`,
		agent.Name,
		nullableString(agent.Instructions),
		agent.ProviderID,
		agent.Model,
		toolOverrides,
		agent.IsSystem,
		agent.Limits.MaxSteps,
		agent.Limits.MaxTokens,
		agent.Limits.TimeoutSeconds,
		agent.UpdatedAt,
		agent.ID,
	)

	return err
}

func (r *agentRepository) DeleteAgent(ctx context.Context, id string, deletedAt int64) error {
	_, err := r.Db.ExecContext(ctx, "UPDATE agents SET deleted_at = ? WHERE id = ? AND deleted_at = 0", deletedAt, id)

	return err
}

func (r *agentRepository) GetAgent(ctx context.Context, id string) (*model.Agent, error) {
	row := r.Db.QueryRowContext(ctx, "SELECT "+agentColumns+" FROM agents WHERE id = ?", id)

	return scanAgent(row)
}

func (r *agentRepository) GetAgentsForUser(ctx context.Context, userID string) ([]model.Agent, error) {
	rows, err := r.Db.QueryContext(ctx,
		`SELECT `+agentColumns+` FROM agents
		 WHERE deleted_at = 0 AND (is_system = 1 OR created_by = ?)
		 ORDER BY is_system DESC, name`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	agents := []model.Agent{}

	for rows.Next() {
		agent, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}

		agents = append(agents, *agent)
	}

	return agents, rows.Err()
}

func (r *agentRepository) CreateThread(ctx context.Context, thread model.AgentThread) error {
	_, err := r.Db.ExecContext(ctx,
		"INSERT INTO agent_threads ("+agentThreadColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		thread.ID,
		thread.AgentID,
		thread.UserID,
		thread.Title,
		thread.ReplyStatus,
		thread.FailureReason,
		thread.CreatedAt,
		thread.UpdatedAt,
		thread.ArchivedAt,
	)

	return err
}

func (r *agentRepository) GetThread(ctx context.Context, id string) (*model.AgentThread, error) {
	row := r.Db.QueryRowContext(ctx, "SELECT "+agentThreadColumns+" FROM agent_threads WHERE id = ?", id)

	return scanAgentThread(row)
}

// GetThreadsForUser lists either the user's threads in use or the archived
// ones, so a long archive cannot push threads in use past the limit.
func (r *agentRepository) GetThreadsForUser(ctx context.Context, userID string, archived bool, limit int) ([]model.AgentThread, error) {
	archivedCondition := "archived_at = 0"
	if archived {
		archivedCondition = "archived_at > 0"
	}

	rows, err := r.Db.QueryContext(ctx,
		`SELECT `+agentThreadColumns+` FROM agent_threads
		 WHERE user_id = ? AND `+archivedCondition+`
		 ORDER BY updated_at DESC, id
		 LIMIT ?`,
		userID,
		limit,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	threads := []model.AgentThread{}

	for rows.Next() {
		thread, err := scanAgentThread(rows)
		if err != nil {
			return nil, err
		}

		threads = append(threads, *thread)
	}

	return threads, rows.Err()
}

func (r *agentRepository) SetThreadReplyStatus(ctx context.Context, threadID string, status string, updatedAt int64) error {
	_, err := r.Db.ExecContext(ctx,
		"UPDATE agent_threads SET reply_status = ?, failure_reason = '', updated_at = ? WHERE id = ?",
		status,
		updatedAt,
		threadID,
	)

	return err
}

// EndThreadReply saves how a reply ended, with the reason when it failed, so
// the reason can still be shown after the thread is opened again.
func (r *agentRepository) EndThreadReply(ctx context.Context, threadID string, status string, reason string, updatedAt int64) error {
	_, err := r.Db.ExecContext(ctx,
		"UPDATE agent_threads SET reply_status = ?, failure_reason = ?, updated_at = ? WHERE id = ?",
		status,
		reason,
		updatedAt,
		threadID,
	)

	return err
}

// ChangeThreadReplyStatus changes the status only while it is still
// fromStatus, and reports whether it did, so two requests cannot both act on
// the same waiting approval.
func (r *agentRepository) ChangeThreadReplyStatus(ctx context.Context, threadID string, fromStatus string, toStatus string, updatedAt int64) (bool, error) {
	result, err := r.Db.ExecContext(ctx,
		"UPDATE agent_threads SET reply_status = ?, failure_reason = '', updated_at = ? WHERE id = ? AND reply_status = ?",
		toStatus,
		updatedAt,
		threadID,
		fromStatus,
	)
	if err != nil {
		return false, err
	}

	changedRows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	changed := changedRows == 1

	return changed, nil
}

func (r *agentRepository) MarkWritingRepliesInterrupted(ctx context.Context, updatedAt int64) error {
	_, err := r.Db.ExecContext(ctx,
		"UPDATE agent_threads SET reply_status = ?, updated_at = ? WHERE reply_status = ?",
		model.AgentReplyInterrupted,
		updatedAt,
		model.AgentReplyWriting,
	)

	return err
}

// SetThreadArchivedAt archives a thread, or with zero brings it back. Like a
// rename, it leaves updated_at alone.
func (r *agentRepository) SetThreadArchivedAt(ctx context.Context, threadID string, archivedAt int64) error {
	_, err := r.Db.ExecContext(ctx, "UPDATE agent_threads SET archived_at = ? WHERE id = ?", archivedAt, threadID)

	return err
}

// RenameThread leaves updated_at alone, so a renamed thread keeps its place
// in the list.
func (r *agentRepository) RenameThread(ctx context.Context, threadID string, title string) error {
	_, err := r.Db.ExecContext(ctx, "UPDATE agent_threads SET title = ? WHERE id = ?", title, threadID)

	return err
}

// DeleteThread locks the thread first, the same as AddMessages, so messages
// being saved at the same time cannot be left behind without their thread.
func (r *agentRepository) DeleteThread(ctx context.Context, threadID string) error {
	tx, err := r.Db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, "SELECT id FROM agent_threads WHERE id = ? FOR UPDATE", threadID)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, "DELETE FROM agent_messages WHERE thread_id = ?", threadID)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, "DELETE FROM agent_threads WHERE id = ?", threadID)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// AddMessages numbers the messages after the ones already in the thread.
// The row lock on the thread keeps two writers from taking the same numbers,
// and it fails with sql.ErrNoRows once the thread has been deleted.
func (r *agentRepository) AddMessages(ctx context.Context, messages []model.AgentMessage) error {
	if len(messages) == 0 {
		return nil
	}

	tx, err := r.Db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	threadID := messages[0].ThreadID

	err = lockAgentThread(ctx, tx, threadID)
	if err != nil {
		return err
	}

	err = insertAgentMessages(ctx, tx, threadID, messages)
	if err != nil {
		return err
	}

	return tx.Commit()
}

// One transaction, so an edit that fails leaves the thread as it was. The
// message is looked up under the lock, since an edit from another tab may
// have replaced it.
func (r *agentRepository) ReplaceMessagesFrom(ctx context.Context, threadID string, fromMessageID string, messages []model.AgentMessage) error {
	tx, err := r.Db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	err = lockAgentThread(ctx, tx, threadID)
	if err != nil {
		return err
	}

	var fromPosition int

	err = tx.QueryRowContext(ctx,
		"SELECT position FROM agent_messages WHERE thread_id = ? AND id = ? AND role = ?",
		threadID,
		fromMessageID,
		model.AgentRoleUser,
	).Scan(&fromPosition)
	if errors.Is(err, sql.ErrNoRows) {
		return model.ErrAgentMessageGone
	}

	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, "DELETE FROM agent_messages WHERE thread_id = ? AND position >= ?", threadID, fromPosition)
	if err != nil {
		return err
	}

	err = insertAgentMessages(ctx, tx, threadID, messages)
	if err != nil {
		return err
	}

	return tx.Commit()
}

func lockAgentThread(ctx context.Context, tx *sql.Tx, threadID string) error {
	var lockedThreadID string

	err := tx.QueryRowContext(ctx, "SELECT id FROM agent_threads WHERE id = ? FOR UPDATE", threadID).Scan(&lockedThreadID)

	return err
}

func insertAgentMessages(ctx context.Context, tx *sql.Tx, threadID string, messages []model.AgentMessage) error {
	var nextPosition int

	err := tx.QueryRowContext(ctx,
		"SELECT COALESCE(MAX(position) + 1, 0) FROM agent_messages WHERE thread_id = ?",
		threadID,
	).Scan(&nextPosition)
	if err != nil {
		return err
	}

	for _, message := range messages {
		toolCalls, err := agentToolCallsValue(message.ToolCalls)
		if err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx,
			"INSERT INTO agent_messages ("+agentMessageColumns+") VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
			message.ID,
			threadID,
			nextPosition,
			message.Role,
			nullableString(message.Text),
			toolCalls,
			nullableString(message.ToolCallID),
			message.IsError,
			message.InputTokens,
			message.OutputTokens,
			message.CreatedAt,
		)
		if err != nil {
			return err
		}

		nextPosition++
	}

	return nil
}

func (r *agentRepository) GetMessages(ctx context.Context, threadID string) ([]model.AgentMessage, error) {
	rows, err := r.Db.QueryContext(ctx,
		"SELECT "+agentMessageColumns+" FROM agent_messages WHERE thread_id = ? ORDER BY position",
		threadID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	messages := []model.AgentMessage{}

	for rows.Next() {
		message, err := scanAgentMessage(rows)
		if err != nil {
			return nil, err
		}

		messages = append(messages, *message)
	}

	return messages, rows.Err()
}

// GetMessagePage gives the last turns before beforePosition, or the newest
// when it is 0. A turn is a user message and everything after it up to the
// next one, so a page shows the same number of questions however many tool
// calls their answers took.
func (r *agentRepository) GetMessagePage(ctx context.Context, threadID string, beforePosition int, turns int) ([]model.AgentMessage, error) {
	firstTurnQuery := "SELECT position FROM agent_messages WHERE thread_id = ? AND role = ?"
	firstTurnArgs := []any{threadID, model.AgentRoleUser}

	if beforePosition > 0 {
		firstTurnQuery += " AND position < ?"
		firstTurnArgs = append(firstTurnArgs, beforePosition)
	}

	firstTurnQuery += " ORDER BY position DESC LIMIT 1 OFFSET ?"
	firstTurnArgs = append(firstTurnArgs, turns-1)

	firstPosition := 0

	err := r.Db.QueryRowContext(ctx, firstTurnQuery, firstTurnArgs...).Scan(&firstPosition)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	query := "SELECT " + agentMessageColumns + " FROM agent_messages WHERE thread_id = ? AND position >= ?"
	args := []any{threadID, firstPosition}

	if beforePosition > 0 {
		query += " AND position < ?"
		args = append(args, beforePosition)
	}

	query += " ORDER BY position"

	return r.queryMessages(ctx, query, args...)
}

// GetMessagesAfter gives every message after afterPosition, so a reply that
// ended is shown whole however many messages it added.
func (r *agentRepository) GetMessagesAfter(ctx context.Context, threadID string, afterPosition int) ([]model.AgentMessage, error) {
	query := "SELECT " + agentMessageColumns + " FROM agent_messages WHERE thread_id = ? AND position > ? ORDER BY position"

	return r.queryMessages(ctx, query, threadID, afterPosition)
}

func (r *agentRepository) queryMessages(ctx context.Context, query string, args ...any) ([]model.AgentMessage, error) {
	rows, err := r.Db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	messages := []model.AgentMessage{}

	for rows.Next() {
		message, err := scanAgentMessage(rows)
		if err != nil {
			return nil, err
		}

		messages = append(messages, *message)
	}

	return messages, rows.Err()
}

func agentToolOverridesValue(toolOverrides map[string]bool) (any, error) {
	if len(toolOverrides) == 0 {
		return nil, nil
	}

	encoded, err := json.Marshal(toolOverrides)
	if err != nil {
		return nil, err
	}

	return string(encoded), nil
}

func agentToolCallsValue(toolCalls []model.AgentToolCall) (any, error) {
	if len(toolCalls) == 0 {
		return nil, nil
	}

	encoded, err := json.Marshal(toolCalls)
	if err != nil {
		return nil, err
	}

	return string(encoded), nil
}

func scanAgent(row agentRowScanner) (*model.Agent, error) {
	var agent model.Agent
	var instructions, toolOverrides sql.NullString

	err := row.Scan(
		&agent.ID,
		&agent.Name,
		&instructions,
		&agent.ProviderID,
		&agent.Model,
		&toolOverrides,
		&agent.IsSystem,
		&agent.Limits.MaxSteps,
		&agent.Limits.MaxTokens,
		&agent.Limits.TimeoutSeconds,
		&agent.CreatedBy,
		&agent.CreatedAt,
		&agent.UpdatedAt,
		&agent.DeletedAt,
	)
	if err != nil {
		return nil, err
	}

	agent.Instructions = instructions.String
	agent.ToolOverrides = map[string]bool{}

	if toolOverrides.Valid {
		err = json.Unmarshal([]byte(toolOverrides.String), &agent.ToolOverrides)
		if err != nil {
			return nil, err
		}
	}

	return &agent, nil
}

func scanAgentThread(row agentRowScanner) (*model.AgentThread, error) {
	var thread model.AgentThread

	err := row.Scan(
		&thread.ID,
		&thread.AgentID,
		&thread.UserID,
		&thread.Title,
		&thread.ReplyStatus,
		&thread.FailureReason,
		&thread.CreatedAt,
		&thread.UpdatedAt,
		&thread.ArchivedAt,
	)
	if err != nil {
		return nil, err
	}

	return &thread, nil
}

func scanAgentMessage(row agentRowScanner) (*model.AgentMessage, error) {
	var message model.AgentMessage
	var text, toolCalls, toolCallID sql.NullString

	err := row.Scan(
		&message.ID,
		&message.ThreadID,
		&message.Position,
		&message.Role,
		&text,
		&toolCalls,
		&toolCallID,
		&message.IsError,
		&message.InputTokens,
		&message.OutputTokens,
		&message.CreatedAt,
	)
	if err != nil {
		return nil, err
	}

	message.Text = text.String
	message.ToolCallID = toolCallID.String
	message.ToolCalls = []model.AgentToolCall{}

	if toolCalls.Valid {
		err = json.Unmarshal([]byte(toolCalls.String), &message.ToolCalls)
		if err != nil {
			return nil, err
		}
	}

	return &message, nil
}
