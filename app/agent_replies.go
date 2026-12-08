// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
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
	agentThreadTitleMax     = 255
	agentTurnsPerPage       = 10
	agentSaveTimeoutSeconds = 30
	agentCharactersPerToken = 4
	agentHistoryTokenShare  = 4
)

// Used when neither the admin nor the provider says how many tokens a model
// can read. Local servers often run with a small window.
const (
	agentCloudContextTokens = 128_000
	agentLocalContextTokens = 32_000
)

const (
	agentContextLookupTimeout = 5 * time.Second
	agentCloudContextKeep     = time.Hour
	agentLocalContextKeep     = 30 * time.Second
	agentFailedContextKeep    = 5 * time.Minute
)

const agentHistoryTrimmedNote = "Older messages of this conversation were left out to save space. If the user refers to something you cannot see, say so and ask them to repeat it."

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

func (a *App) GetAgentThreads(ctx context.Context, user model.User, archived bool) ([]model.AgentThread, *model.AppError) {
	if !a.canUseAgents(user) {
		return nil, model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	ctx, cancel := a.dbCtx(ctx)
	defer cancel()

	threads, err := a.Store.Agents.GetThreadsForUser(ctx, user.ID, archived, agentThreadListLimit)
	if err != nil {
		tlog.Errorw("Failed to get agent threads", "user_id", user.ID, "error", err)
		return nil, model.NewAppError("agents.get_failed", http.StatusInternalServerError)
	}

	return threads, nil
}

func (a *App) GetAgentThreadMessages(ctx context.Context, user model.User, threadID string, beforePosition int) (*model.AgentThreadMessages, *model.AppError) {
	loadPage := func(ctx context.Context) ([]model.AgentMessage, error) {
		return a.Store.Agents.GetMessagePage(ctx, threadID, beforePosition, agentTurnsPerPage)
	}

	return a.agentThreadMessages(ctx, user, threadID, loadPage)
}

func (a *App) GetAgentThreadMessagesAfter(ctx context.Context, user model.User, threadID string, afterPosition int) (*model.AgentThreadMessages, *model.AppError) {
	loadAfter := func(ctx context.Context) ([]model.AgentMessage, error) {
		return a.Store.Agents.GetMessagesAfter(ctx, threadID, afterPosition)
	}

	return a.agentThreadMessages(ctx, user, threadID, loadAfter)
}

func (a *App) agentThreadMessages(ctx context.Context, user model.User, threadID string, loadMessages func(ctx context.Context) ([]model.AgentMessage, error)) (*model.AgentThreadMessages, *model.AppError) {
	if !a.canUseAgents(user) {
		return nil, model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	ctx, cancel := a.dbCtx(ctx)
	defer cancel()

	thread, appErr := a.getOwnAgentThread(ctx, user, threadID)
	if appErr != nil {
		return nil, appErr
	}

	messages, err := loadMessages(ctx)
	if err != nil {
		tlog.Errorw("Failed to get agent messages", "thread_id", threadID, "error", err)
		return nil, model.NewAppError("agents.get_failed", http.StatusInternalServerError)
	}

	hasOlder := len(messages) > 0 && messages[0].Position > 0

	for index := range messages {
		messages[index].Outcome = agentToolCallOutcome(messages[index])
	}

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
	if !a.canUseAgents(user) {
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
		a.deleteUnstartedAgentThread(thread.ID)
		return nil, appErr
	}

	thread.ReplyStatus = model.AgentReplyWriting

	return &thread, nil
}

// A thread whose first reply could not start would only sit empty in the list.
func (a *App) deleteUnstartedAgentThread(threadID string) {
	ctx, cancel := context.WithTimeout(context.Background(), agentSaveTimeoutSeconds*time.Second)
	defer cancel()

	err := a.Store.Agents.DeleteThread(ctx, threadID)
	if err != nil {
		tlog.Errorw("Failed to delete agent thread", "thread_id", threadID, "error", err)
	}
}

func (a *App) SendAgentMessage(ctx context.Context, user model.User, threadID string, input model.AgentMessageInput) (*model.AgentMessage, *model.AppError) {
	if !a.canUseAgents(user) {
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
	if !a.canUseAgents(user) {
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

// Deleting is refused while a reply or a decision is running, because that
// would save into the deleted conversation; the user can stop the reply first.
func (a *App) DeleteAgentThread(ctx context.Context, user model.User, threadID string) *model.AppError {
	if !a.canUseAgents(user) {
		return model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	ctx, cancel := a.dbCtx(ctx)
	defer cancel()

	_, appErr := a.getOwnAgentThread(ctx, user, threadID)
	if appErr != nil {
		return appErr
	}

	started := a.agentReplies.start(threadID, func() {})
	if !started {
		return model.NewAppError("agents.reply_in_progress", http.StatusConflict)
	}
	defer a.agentReplies.finish(threadID)

	err := a.Store.Agents.DeleteThread(ctx, threadID)
	if err != nil {
		tlog.Errorw("Failed to delete agent thread", "thread_id", threadID, "error", err)
		return model.NewAppError("agents.delete_failed", http.StatusInternalServerError)
	}

	a.sendAgentEvent(user.ID, model.AgentEventThreadDeleted, map[string]any{
		"thread_id": threadID,
	})

	return nil
}

func (a *App) RenameAgentThread(ctx context.Context, user model.User, threadID string, title string) (*model.AgentThread, *model.AppError) {
	if !a.canUseAgents(user) {
		return nil, model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	title = strings.TrimSpace(title)

	if title == "" || utf8.RuneCountInString(title) > agentThreadTitleMax {
		return nil, model.NewAppError("agents.invalid_thread_title", http.StatusBadRequest)
	}

	ctx, cancel := a.dbCtx(ctx)
	defer cancel()

	thread, appErr := a.getOwnAgentThread(ctx, user, threadID)
	if appErr != nil {
		return nil, appErr
	}

	err := a.Store.Agents.RenameThread(ctx, threadID, title)
	if err != nil {
		tlog.Errorw("Failed to rename agent thread", "thread_id", threadID, "error", err)
		return nil, model.NewAppError("agents.save_failed", http.StatusInternalServerError)
	}

	thread.Title = title

	a.sendAgentThreadChanged(user, *thread)

	return thread, nil
}

// The user's other tabs and devices move the thread to its new place too.
func (a *App) sendAgentThreadChanged(user model.User, thread model.AgentThread) {
	a.sendAgentEvent(user.ID, model.AgentEventThreadChanged, map[string]any{
		"thread": thread,
	})
}

// refuseArchivedAgentThread reads the thread again once its reply guard is
// held: it may have been archived after it was first read, and archiving
// takes the same guard, so it cannot happen any more until the guard is let go.
func (a *App) refuseArchivedAgentThread(ctx context.Context, threadID string) *model.AppError {
	thread, err := a.Store.Agents.GetThread(ctx, threadID)
	if errors.Is(err, sql.ErrNoRows) {
		return model.NewAppError("agents.thread_not_found", http.StatusNotFound)
	}

	if err != nil {
		tlog.Errorw("Failed to get agent thread", "thread_id", threadID, "error", err)
		return model.NewAppError("agents.get_failed", http.StatusInternalServerError)
	}

	if thread.ArchivedAt != 0 {
		return model.NewAppError("agents.thread_archived", http.StatusConflict)
	}

	return nil
}

func (a *App) ArchiveAgentThread(ctx context.Context, user model.User, threadID string) (*model.AgentThread, *model.AppError) {
	return a.setAgentThreadArchivedAt(ctx, user, threadID, time.Now().Unix())
}

func (a *App) UnarchiveAgentThread(ctx context.Context, user model.User, threadID string) (*model.AgentThread, *model.AppError) {
	return a.setAgentThreadArchivedAt(ctx, user, threadID, 0)
}

func (a *App) setAgentThreadArchivedAt(ctx context.Context, user model.User, threadID string, archivedAt int64) (*model.AgentThread, *model.AppError) {
	if !a.canUseAgents(user) {
		return nil, model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	ctx, cancel := a.dbCtx(ctx)
	defer cancel()

	thread, appErr := a.getOwnAgentThread(ctx, user, threadID)
	if appErr != nil {
		return nil, appErr
	}

	// A reply being written would go on in an archived thread, and none may
	// start while the change is saved.
	started := a.agentReplies.start(threadID, func() {})
	if !started {
		return nil, model.NewAppError("agents.reply_in_progress", http.StatusConflict)
	}
	defer a.agentReplies.finish(threadID)

	err := a.Store.Agents.SetThreadArchivedAt(ctx, threadID, archivedAt)
	if err != nil {
		tlog.Errorw("Failed to archive or unarchive agent thread", "thread_id", threadID, "error", err)
		return nil, model.NewAppError("agents.save_failed", http.StatusInternalServerError)
	}

	thread.ArchivedAt = archivedAt

	a.sendAgentThreadChanged(user, *thread)

	return thread, nil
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

	appErr = a.refuseArchivedAgentThread(dbCtx, thread.ID)
	if appErr != nil {
		a.agentReplies.finish(thread.ID)
		cancelReply()
		return nil, appErr
	}

	userMessage, history, err := a.saveUserMessage(dbCtx, thread, text)
	if errors.Is(err, sql.ErrNoRows) {
		a.agentReplies.finish(thread.ID)
		cancelReply()
		return nil, model.NewAppError("agents.thread_not_found", http.StatusNotFound)
	}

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

func (a *App) saveUserMessage(ctx context.Context, thread model.AgentThread, text string) (*model.AgentMessage, []model.AgentMessage, error) {
	threadID := thread.ID

	history, err := a.Store.Agents.GetMessages(ctx, threadID)
	if err != nil {
		return nil, nil, err
	}

	newMessages := skippedToolCallAnswers(threadID, waitingToolCalls(history), thread.ReplyStatus)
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

	history, err = a.Store.Agents.GetMessages(ctx, threadID)
	if err != nil {
		return nil, nil, err
	}

	err = a.Store.Agents.SetThreadReplyStatus(ctx, threadID, model.AgentReplyWriting, now)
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
		status, reason = a.agentReplyFailure(ctx, err)
		tlog.Infow("Agent reply ended early", "thread_id", job.thread.ID, "reason", reason, "error", err)
	}

	if err == nil && saveErr != nil {
		status = model.AgentReplyFailed
		reason = "error"
	}

	a.endAgentReply(saveCtx, job, status, reason, release)
}

// agentReplyLimits uses the agent's own limits where they are lower than the
// admin's, which an admin may have lowered since the agent was saved. Limits
// set through environment variables are not checked when read, so all of
// them are kept within the ranges the settings page allows.
func agentReplyLimits(settings model.AgentSettings, own model.AgentLimits) agents.Limits {
	steps := agentStepsRange.clamp(agentLowerLimit(own.MaxSteps, *settings.MaxStepsPerReply))
	tokens := agentTokensRange.clamp(agentLowerLimit(own.MaxTokens, *settings.MaxTokensPerReply))
	seconds := agentTimeoutRange.clamp(agentLowerLimit(own.TimeoutSeconds, *settings.ReplyTimeoutSeconds))

	limits := agents.Limits{
		MaxSteps:  steps,
		MaxTokens: int64(tokens),
		Timeout:   time.Duration(seconds) * time.Second,
	}

	return limits
}

func agentLowerLimit(own int, admin int) int {
	if own > 0 && own < admin {
		return own
	}

	return admin
}

// agentWorkRules come before every agent's own instructions. Without them a
// model fills gaps by changing things in other apps that only sound related,
// such as knowledge graph relations for "linked tables".
const agentWorkRules = `Do only what the user asks. Do not create or change anything they did not ask for, in any app: no charts, dashboards, data models or knowledge graph entries unless they asked for them.
If the tools cannot do what the user asks, or the request is unclear, say so and ask, rather than using a tool that only sounds related.`

func agentInstructions(own string) string {
	return strings.TrimSpace(agentWorkRules + "\n\n" + strings.TrimSpace(own))
}

func (a *App) runAgentReply(ctx context.Context, job agentReplyJob) (agents.ReplyResult, error) {
	provider, err := a.agentProvider(job.provider)
	if err != nil {
		return agents.ReplyResult{}, err
	}

	limits := agentReplyLimits(a.ConfigStore.Config.AgentSettings, job.agent.Limits)
	tools := a.agentToolsFor(job.agent.ToolOverrides)

	contextTokens := a.agentContextTokens(ctx, job.provider, job.agent.Model)
	baseInstructions := agentInstructions(job.agent.Instructions)
	historyTokens := agentHistoryTokens(limits, contextTokens, baseInstructions, tools)
	historyCharacters := historyTokens * agentCharactersPerToken

	shortenedHistory := agents.ShortenOldToolResults(agentHistory(job.history))
	history, trimmed := agents.TrimHistory(shortenedHistory, historyCharacters)

	tlog.Infow("Agent reply history",
		"thread_id", job.thread.ID,
		"model", job.agent.Model,
		"context_tokens", contextTokens,
		"history_tokens_allowed", historyTokens,
		"messages_sent", len(history),
		"messages_saved", len(job.history),
		"trimmed", trimmed,
	)

	instructions := baseInstructions
	if trimmed {
		instructions = strings.TrimSpace(instructions + "\n\n" + agentHistoryTrimmedNote)
	}

	timeNote := agentCurrentTimeNote(job.user, time.Now())

	request := agents.ReplyRequest{
		ThreadID:     job.thread.ID,
		User:         job.user,
		Provider:     provider,
		Model:        job.agent.Model,
		Instructions: instructions,
		History:      withNoteOnLastUserMessage(history, timeNote),
		Tools:        tools,
		Limits:       agentLimitsLeft(limits, job.history),

		ContextTokens: contextTokens,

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

func (a *App) agentReplyFailure(ctx context.Context, err error) (string, string) {
	// The server shutting down cancels every reply, the same as Stop does.
	if a.lifetimeContext().Err() != nil {
		return model.AgentReplyInterrupted, ""
	}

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

	if errors.Is(err, agents.ErrAnswerCut) {
		return model.AgentReplyFailed, "answer_cut"
	}

	// The same as the provider refusing it, which the reply stopped short of.
	if errors.Is(err, agents.ErrContextFull) {
		return model.AgentReplyFailed, string(agents.ProblemTooLong)
	}

	var providerErr *agents.ProviderError
	if errors.As(err, &providerErr) {
		return model.AgentReplyFailed, string(providerErr.Problem)
	}

	return model.AgentReplyFailed, "error"
}

// agentHistoryTokens is how much of the conversation may be sent. The history
// may fill half of what the model can read, after the tools and
// instructions; the rest is left for the tool results and the answer of the
// reply being written. Every step sends the history again, so it may also use
// only a share of the tokens one reply is allowed.
func agentHistoryTokens(limits agents.Limits, contextTokens int, instructions string, tools []agents.Tool) int {
	fixedTokens := agents.EstimateToolTokens(tools) + len(instructions)/agentCharactersPerToken

	historyTokens := contextTokens/2 - fixedTokens

	replyShare := int(limits.MaxTokens) / agentHistoryTokenShare
	if replyShare < historyTokens {
		historyTokens = replyShare
	}

	if historyTokens < 0 {
		return 0
	}

	return historyTokens
}

// agentContextTokens is how many tokens the model can read at once: the size
// the admin set, else what the provider reports, else a default for its kind.
func (a *App) agentContextTokens(ctx context.Context, provider model.AIProvider, modelName string) int {
	// A size from the environment is not checked when it is read, so one out
	// of range is not used here.
	setTokens := provider.ModelContextTokens[modelName]
	if setTokens >= agentContextTokensMin && setTokens <= agentContextTokensMax {
		return setTokens
	}

	reported := a.reportedAgentContextTokens(ctx, provider, modelName)
	if reported > 0 {
		return reported
	}

	fallback := agentDefaultContextTokens(provider.Kind)

	key := agentContextSizeKey(provider, modelName)
	if a.agentContextSizes.firstWarning(key) {
		tlog.Warnw("The provider does not report how many tokens this agent model can read, so a default is used. Set the provider's context size if it is wrong.",
			"provider_id", provider.ID,
			"model", modelName,
			"default_tokens", fallback,
		)
	}

	return fallback
}

func (a *App) reportedAgentContextTokens(ctx context.Context, provider model.AIProvider, modelName string) int {
	if a.testAgentProvider != nil {
		return a.testAgentContextTokens
	}

	key := agentContextSizeKey(provider, modelName)
	now := time.Now()

	cached, found := a.agentContextSizes.get(key, now)
	if found {
		return cached
	}

	lookupCtx, cancel := context.WithTimeout(ctx, agentContextLookupTimeout)
	defer cancel()

	tokens, err := agents.LookupContextTokens(lookupCtx, provider.Kind, provider.BaseURL, provider.APIKey, modelName)

	keepFor := agentCloudContextKeep

	if provider.Kind == agents.ProviderKindOpenAICompatible {
		keepFor = agentLocalContextKeep
	}

	if err != nil {
		tlog.Infow("Failed to look up the context size of an agent model", "provider_id", provider.ID, "model", modelName, "error", err)

		tokens = 0
		keepFor = agentFailedContextKeep
	}

	a.agentContextSizes.remember(key, tokens, now.Add(keepFor))

	return tokens
}

func agentDefaultContextTokens(kind string) int {
	if kind == agents.ProviderKindOpenAICompatible {
		return agentLocalContextTokens
	}

	return agentCloudContextTokens
}

func agentContextSizeKey(provider model.AIProvider, modelName string) string {
	return provider.ID + "|" + provider.Kind + "|" + provider.BaseURL + "|" + modelName
}

// agentContextSizes remembers what providers reported about their models'
// context sizes, so a reply does not wait for the provider every time. A
// local server can be restarted with another size, so its answer is kept
// only briefly.
type agentContextSizes struct {
	mu     sync.Mutex
	known  map[string]agentContextSize
	warned map[string]bool
}

type agentContextSize struct {
	tokens    int
	expiresAt time.Time
}

func (s *agentContextSizes) get(key string, now time.Time) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	size, found := s.known[key]
	if !found || now.After(size.expiresAt) {
		return 0, false
	}

	return size.tokens, true
}

func (s *agentContextSizes) remember(key string, tokens int, expiresAt time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.known == nil {
		s.known = map[string]agentContextSize{}
	}

	s.known[key] = agentContextSize{tokens: tokens, expiresAt: expiresAt}
}

func (s *agentContextSizes) firstWarning(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.warned == nil {
		s.warned = map[string]bool{}
	}

	if s.warned[key] {
		return false
	}

	s.warned[key] = true

	return true
}

// The current time goes on the newest user message, not in the instructions.
// Providers cache a request from its start up to the first change, so a time
// near the start would change the cached part on every new message. The note
// is only sent, never saved.
func withNoteOnLastUserMessage(history []agents.Message, note string) []agents.Message {
	withNote := slices.Clone(history)

	for index := len(withNote) - 1; index >= 0; index-- {
		if withNote[index].Role == agents.RoleUser {
			withNote[index].Text = withNote[index].Text + "\n\n" + note
			break
		}
	}

	return withNote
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
