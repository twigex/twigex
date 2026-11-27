// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package sqlstore

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"

	"github.com/twigex/twigex/model"
)

type agentRepository struct {
	Db *sql.DB
}

const (
	agentColumns        = "id, name, instructions, provider_id, model, tool_overrides, is_system, max_steps, max_tokens, timeout_seconds, created_by, created_at, updated_at, deleted_at"
	agentThreadColumns  = "id, agent_id, user_id, title, reply_status, created_at, updated_at"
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
		"INSERT INTO agent_threads ("+agentThreadColumns+") VALUES (?, ?, ?, ?, ?, ?, ?)",
		thread.ID,
		thread.AgentID,
		thread.UserID,
		thread.Title,
		thread.ReplyStatus,
		thread.CreatedAt,
		thread.UpdatedAt,
	)

	return err
}

func (r *agentRepository) GetThread(ctx context.Context, id string) (*model.AgentThread, error) {
	row := r.Db.QueryRowContext(ctx, "SELECT "+agentThreadColumns+" FROM agent_threads WHERE id = ?", id)

	return scanAgentThread(row)
}

func (r *agentRepository) GetThreadsForUser(ctx context.Context, userID string, limit int) ([]model.AgentThread, error) {
	rows, err := r.Db.QueryContext(ctx,
		`SELECT `+agentThreadColumns+` FROM agent_threads
		 WHERE user_id = ?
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
		"UPDATE agent_threads SET reply_status = ?, updated_at = ? WHERE id = ?",
		status,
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
		"UPDATE agent_threads SET reply_status = ?, updated_at = ? WHERE id = ? AND reply_status = ?",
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

// AddMessages numbers the messages after the ones already in the thread.
// The row lock on the thread keeps two writers from taking the same numbers.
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

	_, err = tx.ExecContext(ctx, "SELECT id FROM agent_threads WHERE id = ? FOR UPDATE", threadID)
	if err != nil {
		return err
	}

	var nextPosition int

	err = tx.QueryRowContext(ctx,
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

	return tx.Commit()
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

func (r *agentRepository) GetMessagePage(ctx context.Context, threadID string, beforePosition int, limit int) ([]model.AgentMessage, error) {
	query := "SELECT " + agentMessageColumns + " FROM agent_messages WHERE thread_id = ?"
	args := []any{threadID}

	if beforePosition > 0 {
		query += " AND position < ?"
		args = append(args, beforePosition)
	}

	query += " ORDER BY position DESC LIMIT ?"
	args = append(args, limit)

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

	err = rows.Err()
	if err != nil {
		return nil, err
	}

	slices.Reverse(messages)

	return messages, nil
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
		&thread.CreatedAt,
		&thread.UpdatedAt,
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
