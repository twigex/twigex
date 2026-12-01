// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/twigex/twigex/internal/agents"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/tlog"
)

const (
	agentMessageMaxLength   = 20000
	agentThreadTitleLength  = 80
	agentMessagePageSize    = 50
	agentSaveTimeoutSeconds = 30
)

type agentReplyRegistry struct {
	mu      sync.Mutex
	running map[string]context.CancelFunc
}

func (r *agentReplyRegistry) start(threadID string, cancel context.CancelFunc) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.running == nil {
		r.running = map[string]context.CancelFunc{}
	}

	_, alreadyRunning := r.running[threadID]
	if alreadyRunning {
		return false
	}

	r.running[threadID] = cancel

	return true
}

func (r *agentReplyRegistry) stop(threadID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	cancel, running := r.running[threadID]
	if !running {
		return false
	}

	cancel()

	return true
}

func (r *agentReplyRegistry) finish(threadID string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	delete(r.running, threadID)
}

func (a *App) GetAgentThreads(ctx context.Context, user model.User) ([]model.AgentThread, *model.AppError) {
	if !a.agentsEnabled() {
		return nil, model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	ctx, cancel := a.dbCtx(ctx)
	defer cancel()

	threads, err := a.Store.Agents.GetThreadsForUser(ctx, user.ID, agentThreadListLimit)
	if err != nil {
		tlog.Errorw("Failed to get agent threads", "user_id", user.ID, "error", err)
		return nil, model.NewAppError("agents.get_failed", http.StatusInternalServerError)
	}

	return threads, nil
}

func (a *App) GetAgentThreadMessages(ctx context.Context, user model.User, threadID string, beforePosition int) (*model.AgentThreadMessages, *model.AppError) {
	if !a.agentsEnabled() {
		return nil, model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	ctx, cancel := a.dbCtx(ctx)
	defer cancel()

	thread, appErr := a.getOwnAgentThread(ctx, user, threadID)
	if appErr != nil {
		return nil, appErr
	}

	messages, err := a.Store.Agents.GetMessagePage(ctx, threadID, beforePosition, agentMessagePageSize)
	if err != nil {
		tlog.Errorw("Failed to get agent messages", "thread_id", threadID, "error", err)
		return nil, model.NewAppError("agents.get_failed", http.StatusInternalServerError)
	}

	hasOlder := len(messages) > 0 && messages[0].Position > 0

	result := model.AgentThreadMessages{
		Thread:    *thread,
		Messages:  messages,
		HasOlder:  hasOlder,
		Approvals: []model.AgentApproval{},
	}

	if thread.ReplyStatus != model.AgentReplyNeedsApproval {
		return &result, nil
	}

	history, err := a.Store.Agents.GetMessages(ctx, threadID)
	if err != nil {
		tlog.Errorw("Failed to get agent messages", "thread_id", threadID, "error", err)
		return nil, model.NewAppError("agents.get_failed", http.StatusInternalServerError)
	}

	result.Approvals = a.agentApprovals(ctx, user, waitingToolCalls(history))

	return &result, nil
}

func (a *App) CreateAgentThread(ctx context.Context, user model.User, input model.AgentThreadInput) (*model.AgentThread, *model.AppError) {
	if !a.agentsEnabled() {
		return nil, model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	text := strings.TrimSpace(input.Text)

	appErr := validateAgentMessage(text)
	if appErr != nil {
		return nil, appErr
	}

	dbCtx, cancel := a.dbCtx(ctx)
	defer cancel()

	agent, appErr := a.getVisibleAgent(dbCtx, user, input.AgentID)
	if appErr != nil {
		return nil, appErr
	}

	now := time.Now().Unix()

	thread := model.AgentThread{
		ID:          model.NewID(),
		AgentID:     agent.ID,
		UserID:      user.ID,
		Title:       agentThreadTitle(text),
		ReplyStatus: model.AgentReplyReady,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	err := a.Store.Agents.CreateThread(dbCtx, thread)
	if err != nil {
		tlog.Errorw("Failed to create agent thread", "user_id", user.ID, "error", err)
		return nil, model.NewAppError("agents.save_failed", http.StatusInternalServerError)
	}

	_, appErr = a.startAgentReply(ctx, user, thread, text)
	if appErr != nil {
		return nil, appErr
	}

	thread.ReplyStatus = model.AgentReplyWriting

	return &thread, nil
}

func (a *App) SendAgentMessage(ctx context.Context, user model.User, threadID string, input model.AgentMessageInput) (*model.AgentMessage, *model.AppError) {
	if !a.agentsEnabled() {
		return nil, model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	text := strings.TrimSpace(input.Text)

	appErr := validateAgentMessage(text)
	if appErr != nil {
		return nil, appErr
	}

	dbCtx, cancel := a.dbCtx(ctx)
	defer cancel()

	thread, appErr := a.getOwnAgentThread(dbCtx, user, threadID)
	if appErr != nil {
		return nil, appErr
	}

	return a.startAgentReply(ctx, user, *thread, text)
}

func (a *App) StopAgentReply(ctx context.Context, user model.User, threadID string) *model.AppError {
	if !a.agentsEnabled() {
		return model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	ctx, cancel := a.dbCtx(ctx)
	defer cancel()

	_, appErr := a.getOwnAgentThread(ctx, user, threadID)
	if appErr != nil {
		return appErr
	}

	a.agentReplies.stop(threadID)

	return nil
}

// MarkInterruptedAgentReplies runs at startup. A reply that was being written
// when the server stopped has no process left to finish it.
func (a *App) MarkInterruptedAgentReplies() {
	ctx, cancel := context.WithTimeout(context.Background(), agentSaveTimeoutSeconds*time.Second)
	defer cancel()

	err := a.Store.Agents.MarkWritingRepliesInterrupted(ctx, time.Now().Unix())
	if err != nil {
		tlog.Errorw("Failed to mark interrupted agent replies", "error", err)
	}
}

func (a *App) getOwnAgentThread(ctx context.Context, user model.User, threadID string) (*model.AgentThread, *model.AppError) {
	thread, err := a.Store.Agents.GetThread(ctx, threadID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, model.NewAppError("agents.thread_not_found", http.StatusNotFound)
	}

	if err != nil {
		tlog.Errorw("Failed to get agent thread", "thread_id", threadID, "error", err)
		return nil, model.NewAppError("agents.get_failed", http.StatusInternalServerError)
	}

	if thread.UserID != user.ID {
		return nil, model.NewAppError("agents.thread_not_found", http.StatusNotFound)
	}

	return thread, nil
}

func (a *App) startAgentReply(ctx context.Context, user model.User, thread model.AgentThread, text string) (*model.AgentMessage, *model.AppError) {
	dbCtx, cancelDB := a.dbCtx(ctx)
	defer cancelDB()

	agent, appErr := a.getVisibleAgent(dbCtx, user, thread.AgentID)
	if appErr != nil {
		return nil, model.NewAppError("agents.agent_unavailable", http.StatusConflict)
	}

	provider, allowed := a.findAgentProvider(agent.ProviderID, agent.Model)
	if !allowed {
		return nil, model.NewAppError("agents.agent_unavailable", http.StatusConflict)
	}

	replyCtx, cancelReply := context.WithCancel(a.lifetimeContext())

	started := a.agentReplies.start(thread.ID, cancelReply)
	if !started {
		cancelReply()
		return nil, model.NewAppError("agents.reply_in_progress", http.StatusConflict)
	}

	userMessage, history, err := a.saveUserMessage(dbCtx, thread.ID, text)
	if err != nil {
		a.agentReplies.finish(thread.ID)
		cancelReply()
		tlog.Errorw("Failed to save agent message", "thread_id", thread.ID, "error", err)
		return nil, model.NewAppError("agents.save_failed", http.StatusInternalServerError)
	}

	reply := agentReplyJob{
		user:     user,
		thread:   thread,
		agent:    *agent,
		provider: provider,
		history:  history,
	}

	go a.writeAgentReply(replyCtx, cancelReply, reply)

	return userMessage, nil
}

func (a *App) saveUserMessage(ctx context.Context, threadID string, text string) (*model.AgentMessage, []model.AgentMessage, error) {
	history, err := a.Store.Agents.GetMessages(ctx, threadID)
	if err != nil {
		return nil, nil, err
	}

	newMessages := skippedToolCallAnswers(threadID, waitingToolCalls(history))
	now := time.Now().Unix()

	message := model.AgentMessage{
		ID:        model.NewID(),
		ThreadID:  threadID,
		Role:      model.AgentRoleUser,
		Text:      text,
		CreatedAt: now,
	}

	newMessages = append(newMessages, message)

	err = a.Store.Agents.AddMessages(ctx, newMessages)
	if err != nil {
		return nil, nil, err
	}

	err = a.Store.Agents.SetThreadReplyStatus(ctx, threadID, model.AgentReplyWriting, now)
	if err != nil {
		return nil, nil, err
	}

	history, err = a.Store.Agents.GetMessages(ctx, threadID)
	if err != nil {
		return nil, nil, err
	}

	return &message, history, nil
}

type agentReplyJob struct {
	user     model.User
	thread   model.AgentThread
	agent    model.Agent
	provider model.AIProvider
	history  []model.AgentMessage
}

func (a *App) writeAgentReply(ctx context.Context, cancel context.CancelFunc, job agentReplyJob) {
	release := func() {
		a.agentReplies.finish(job.thread.ID)
		cancel()
	}

	result, err := a.runAgentReply(ctx, job)

	saveCtx, cancelSave := context.WithTimeout(context.Background(), agentSaveTimeoutSeconds*time.Second)
	defer cancelSave()

	newMessages := storedAgentMessages(job.thread.ID, result.NewMessages)

	saveErr := a.Store.Agents.AddMessages(saveCtx, newMessages)
	if saveErr != nil {
		tlog.Errorw("Failed to save agent reply", "thread_id", job.thread.ID, "error", saveErr)
	}

	waitingForApproval := len(result.WaitingToolCalls) > 0

	// Stop pressed while the other tools of the step ran ends the reply
	// instead of asking for approval.
	if err == nil && waitingForApproval {
		err = ctx.Err()
	}

	if err == nil && saveErr == nil && waitingForApproval {
		history := append(job.history, newMessages...)

		a.askForApproval(saveCtx, job, waitingToolCalls(history), release)

		return
	}

	status := model.AgentReplyReady
	reason := ""

	if err != nil {
		status, reason = agentReplyFailure(ctx, err)
		tlog.Infow("Agent reply ended early", "thread_id", job.thread.ID, "reason", reason, "error", err)
	}

	a.endAgentReply(saveCtx, job, status, reason, release)
}

func (a *App) runAgentReply(ctx context.Context, job agentReplyJob) (agents.ReplyResult, error) {
	provider, err := a.agentProvider(job.provider)
	if err != nil {
		return agents.ReplyResult{}, err
	}

	settings := a.ConfigStore.Config.AgentSettings

	limits := agents.Limits{
		MaxSteps:  *settings.MaxStepsPerReply,
		MaxTokens: int64(*settings.MaxTokensPerReply),
		Timeout:   time.Duration(*settings.ReplyTimeoutSeconds) * time.Second,
	}

	instructions := strings.TrimSpace(job.agent.Instructions + "\n\n" + agentCurrentTimeNote(job.user, time.Now()))

	request := agents.ReplyRequest{
		User:         job.user,
		Provider:     provider,
		Model:        job.agent.Model,
		Instructions: instructions,
		History:      agentHistory(job.history),
		Tools:        a.agentToolsFor(job.agent.ToolOverrides),
		Limits:       agentLimitsLeft(limits, job.history),

		NeedsApproval: a.agentToolChangesData,
	}

	onEvent := func(event agents.ReplyEvent) {
		a.sendAgentReplyEvent(job.user.ID, job.thread.ID, event)
	}

	return agents.WriteReply(ctx, request, onEvent)
}

func (a *App) agentProvider(provider model.AIProvider) (agents.Provider, error) {
	if a.testAgentProvider != nil {
		return a.testAgentProvider, nil
	}

	return agents.NewProvider(provider.Kind, provider.BaseURL, provider.APIKey)
}

func (a *App) lifetimeContext() context.Context {
	if a.ctx == nil {
		return context.Background()
	}

	return a.ctx
}

func (a *App) sendAgentReplyEvent(userID string, threadID string, event agents.ReplyEvent) {
	switch event.Type {
	case agents.EventText:
		a.sendAgentEvent(userID, model.AgentEventReplyText, map[string]any{
			"thread_id": threadID,
			"text":      event.Text,
		})

	case agents.EventToolStarted:
		a.sendAgentEvent(userID, model.AgentEventToolStarted, map[string]any{
			"thread_id":    threadID,
			"tool_call_id": event.ToolCall.ID,
			"tool_name":    event.ToolCall.ToolName,
			"input_json":   event.ToolCall.InputJSON,
		})

	case agents.EventToolFinished:
		a.sendAgentEvent(userID, model.AgentEventToolFinished, map[string]any{
			"thread_id":    threadID,
			"tool_call_id": event.ToolCall.ID,
			"tool_name":    event.ToolCall.ToolName,
			"is_error":     event.ToolResult.IsError,
		})
	}
}

func (a *App) sendAgentEvent(userID string, eventName string, data map[string]any) {
	hub := a.Server.NotificationHub
	if hub == nil {
		return
	}

	event := model.WebsocketEvent{
		Event: eventName,
		App:   model.AppAgents,
		Data:  data,
	}

	message, err := json.Marshal(event)
	if err != nil {
		tlog.Errorw("Failed to encode agent event", "event", eventName, "error", err)
		return
	}

	onlyThisUser := func(client *Client) bool {
		return client.user == userID
	}

	hub.send(message, onlyThisUser)
}

func agentReplyFailure(ctx context.Context, err error) (string, string) {
	if errors.Is(ctx.Err(), context.Canceled) {
		return model.AgentReplyStopped, "stopped"
	}

	if errors.Is(err, context.DeadlineExceeded) {
		return model.AgentReplyFailed, "timeout"
	}

	if errors.Is(err, agents.ErrStepLimit) {
		return model.AgentReplyFailed, "step_limit"
	}

	if errors.Is(err, agents.ErrTokenLimit) {
		return model.AgentReplyFailed, "token_limit"
	}

	return model.AgentReplyFailed, "error"
}

func agentHistory(stored []model.AgentMessage) []agents.Message {
	history := []agents.Message{}

	for _, storedMessage := range stored {
		toolCalls := []agents.ToolCall{}

		for _, storedCall := range storedMessage.ToolCalls {
			toolCall := agents.ToolCall{
				ID:        storedCall.ID,
				ToolName:  storedCall.ToolName,
				InputJSON: storedCall.InputJSON,
			}

			toolCalls = append(toolCalls, toolCall)
		}

		message := agents.Message{
			Role:       agents.Role(storedMessage.Role),
			Text:       storedMessage.Text,
			ToolCalls:  toolCalls,
			ToolCallID: storedMessage.ToolCallID,
			IsError:    storedMessage.IsError,
		}

		history = append(history, message)
	}

	return history
}

func storedAgentMessages(threadID string, messages []agents.Message) []model.AgentMessage {
	stored := []model.AgentMessage{}
	now := time.Now().Unix()

	for _, message := range messages {
		toolCalls := []model.AgentToolCall{}

		for _, toolCall := range message.ToolCalls {
			storedCall := model.AgentToolCall{
				ID:        toolCall.ID,
				ToolName:  toolCall.ToolName,
				InputJSON: toolCall.InputJSON,
			}

			toolCalls = append(toolCalls, storedCall)
		}

		storedMessage := model.AgentMessage{
			ID:           model.NewID(),
			ThreadID:     threadID,
			Role:         string(message.Role),
			Text:         message.Text,
			ToolCalls:    toolCalls,
			ToolCallID:   message.ToolCallID,
			IsError:      message.IsError,
			InputTokens:  message.TokenUsage.InputTokens,
			OutputTokens: message.TokenUsage.OutputTokens,
			CreatedAt:    now,
		}

		stored = append(stored, storedMessage)
	}

	return stored
}

func validateAgentMessage(text string) *model.AppError {
	if text == "" || utf8.RuneCountInString(text) > agentMessageMaxLength {
		return model.NewAppError("agents.invalid_message", http.StatusBadRequest)
	}

	return nil
}

func agentThreadTitle(text string) string {
	firstLine, _, _ := strings.Cut(text, "\n")
	firstLine = strings.TrimSpace(firstLine)

	if utf8.RuneCountInString(firstLine) <= agentThreadTitleLength {
		return firstLine
	}

	runes := []rune(firstLine)
	shortened := string(runes[:agentThreadTitleLength])

	return shortened + "…"
}
