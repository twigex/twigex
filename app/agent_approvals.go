// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/twigex/twigex/internal/agents"
	"github.com/twigex/twigex/model"
	"github.com/twigex/twigex/tlog"
)

const (
	agentDeclinedText    = "The user declined this action, so it was not done."
	agentSkippedText     = "The user sent a new message instead of approving this action, so it was not done."
	agentToolOffText     = "This tool is turned off for this agent, so the action was not done."
	agentNotFinishedText = "This action was stopped or interrupted before its result was saved, so it may or may not have been done. Check before doing it again."
	// Only text quoted for context is shortened; what will run is shown in full.
	agentApprovalTextMax = 2000
)

var agentApprovalFieldOrder = []string{
	"name",
	"plural_name",
	"reverse_name",
	"key",
	"title",
	"type_id",
	"from_type_id",
	"to_type_id",
	"dataset_id",
	"key_field_id",
	"title_field_id",
	"field_id",
	"from_field_id",
	"cardinality",
	"meeting_id",
	"start",
	"duration_minutes",
	"channel_id",
	"person_id",
	"person_ids",
	"project_id",
	"table_id",
	"parent_task_id",
	"task_id",
	"parent_folder_id",
	"workspace_id",
	"dashboard_id",
	"chart_ids",
	"connection_id",
	"tables",
	"chart_type",
	"dataset",
	"measures",
	"fields",
	"time_field",
	"time_granularity",
	"date_range",
	"filters",
	"order_by",
	"order_direction",
	"status",
	"assignee_id",
	"start_date",
	"due_date",
	"private",
	"with_subtasks",
	"reply_to_message_id",
	"color",
	"icon",
	"description",
	"text",
}

func agentToolCallOutcome(message model.AgentMessage) string {
	if message.Role != model.AgentRoleToolResult {
		return ""
	}

	switch message.Text {
	case agentDeclinedText, agentSkippedText:
		return model.AgentOutcomeDeclined
	case agentNotFinishedText, agentToolOffText:
		return model.AgentOutcomeNotDone
	default:
		return ""
	}
}

func (a *App) agentToolChangesData(toolName string) bool {
	for _, entry := range a.agentToolList() {
		if entry.tool.Definition().Name == toolName {
			return entry.changesData
		}
	}

	return false
}

func waitingToolCalls(history []model.AgentMessage) []model.AgentToolCall {
	lastAgentIndex := -1

	for index, message := range history {
		if message.Role == model.AgentRoleAgent {
			lastAgentIndex = index
		}
	}

	if lastAgentIndex == -1 {
		return nil
	}

	answered := map[string]bool{}

	for _, message := range history[lastAgentIndex+1:] {
		if message.Role == model.AgentRoleToolResult {
			answered[message.ToolCallID] = true
		}
	}

	waiting := []model.AgentToolCall{}

	for _, toolCall := range history[lastAgentIndex].ToolCalls {
		if !answered[toolCall.ID] {
			waiting = append(waiting, toolCall)
		}
	}

	return waiting
}

func skippedToolCallAnswers(threadID string, waiting []model.AgentToolCall, replyStatus string) []model.AgentMessage {
	text := agentNotFinishedText
	if replyStatus == model.AgentReplyNeedsApproval {
		text = agentSkippedText
	}

	answers := []agents.Message{}

	for _, toolCall := range waiting {
		call := agents.ToolCall{
			ID:        toolCall.ID,
			ToolName:  toolCall.ToolName,
			InputJSON: toolCall.InputJSON,
		}

		answers = append(answers, agents.ToolErrorResult(call, text))
	}

	return storedAgentMessages(threadID, answers)
}

func (a *App) ApproveAgentToolCall(ctx context.Context, user model.User, threadID string, toolCallID string) *model.AppError {
	return a.decideAgentToolCall(ctx, user, threadID, toolCallID, true)
}

func (a *App) DeclineAgentToolCall(ctx context.Context, user model.User, threadID string, toolCallID string) *model.AppError {
	return a.decideAgentToolCall(ctx, user, threadID, toolCallID, false)
}

func (a *App) decideAgentToolCall(ctx context.Context, user model.User, threadID string, toolCallID string, approved bool) *model.AppError {
	if !a.canUseAgents(user) {
		return model.NewAppError("agents.disabled", http.StatusNotFound)
	}

	dbCtx, cancelDB := a.dbCtx(ctx)
	defer cancelDB()

	thread, appErr := a.getOwnAgentThread(dbCtx, user, threadID)
	if appErr != nil {
		return appErr
	}

	if thread.ReplyStatus != model.AgentReplyNeedsApproval {
		return model.NewAppError("agents.no_approval_waiting", http.StatusConflict)
	}

	agent, appErr := a.getVisibleAgent(dbCtx, user, thread.AgentID)
	if appErr != nil {
		return model.NewAppError("agents.agent_unavailable", http.StatusConflict)
	}

	provider, allowed := a.findAgentProvider(agent.ProviderID, agent.Model)
	if !allowed {
		return model.NewAppError("agents.agent_unavailable", http.StatusConflict)
	}

	clock := agentClockOf(ctx, user)
	replyContext := withAgentClock(a.lifetimeContext(), clock)
	replyCtx, cancelReply := context.WithCancel(replyContext)

	started := a.agentReplies.start(threadID, cancelReply)
	if !started {
		cancelReply()
		return model.NewAppError("agents.reply_in_progress", http.StatusConflict)
	}

	release := func() {
		a.agentReplies.finish(threadID)
		cancelReply()
	}

	appErr = a.refuseArchivedAgentThread(dbCtx, threadID)
	if appErr != nil {
		release()
		return appErr
	}

	changed, err := a.Store.Agents.ChangeThreadReplyStatus(dbCtx, threadID, model.AgentReplyNeedsApproval, model.AgentReplyWriting, time.Now().Unix())
	if err != nil {
		release()
		tlog.Errorw("Failed to set agent reply status", "thread_id", threadID, "error", err)
		return model.NewAppError("agents.save_failed", http.StatusInternalServerError)
	}

	if !changed {
		release()
		return model.NewAppError("agents.no_approval_waiting", http.StatusConflict)
	}

	// Read only now, so a decision that finished just before this one is
	// already in the history.
	history, err := a.Store.Agents.GetMessages(dbCtx, threadID)
	if err != nil {
		a.putApprovalBack(threadID, release)
		tlog.Errorw("Failed to get agent messages", "thread_id", threadID, "error", err)
		return model.NewAppError("agents.get_failed", http.StatusInternalServerError)
	}

	waiting := waitingToolCalls(history)

	waitingIndex := slices.IndexFunc(waiting, func(toolCall model.AgentToolCall) bool {
		return toolCall.ID == toolCallID
	})
	if waitingIndex == -1 {
		a.putApprovalBack(threadID, release)
		return model.NewAppError("agents.approval_not_found", http.StatusNotFound)
	}

	job := agentReplyJob{
		user:     user,
		thread:   *thread,
		agent:    *agent,
		provider: provider,
		history:  history,
	}

	go a.continueAgentReply(replyCtx, cancelReply, job, waiting[waitingIndex], approved)

	return nil
}

func (a *App) putApprovalBack(threadID string, release func()) {
	ctx, cancel := context.WithTimeout(context.Background(), agentSaveTimeoutSeconds*time.Second)
	defer cancel()

	err := a.Store.Agents.SetThreadReplyStatus(ctx, threadID, model.AgentReplyNeedsApproval, time.Now().Unix())
	if err != nil {
		tlog.Errorw("Failed to set agent reply status", "thread_id", threadID, "error", err)
	}

	release()
}

func (a *App) continueAgentReply(ctx context.Context, cancel context.CancelFunc, job agentReplyJob, toolCall model.AgentToolCall, approved bool) {
	release := func() {
		a.agentReplies.finish(job.thread.ID)
		cancel()
	}

	answer := a.answerWaitingToolCall(ctx, job, toolCall, approved)

	saveCtx, cancelSave := context.WithTimeout(context.Background(), agentSaveTimeoutSeconds*time.Second)
	defer cancelSave()

	stored := storedAgentMessages(job.thread.ID, []agents.Message{answer})

	err := a.Store.Agents.AddMessages(saveCtx, stored)
	if err != nil {
		tlog.Errorw("Failed to save agent tool result", "thread_id", job.thread.ID, "error", err)

		a.endAgentReply(saveCtx, job, model.AgentReplyFailed, "error", release)

		return
	}

	job.history = append(job.history, stored...)

	if ctx.Err() != nil {
		status, reason := a.agentReplyFailure(ctx, ctx.Err())

		a.endAgentReply(saveCtx, job, status, reason, release)

		return
	}

	waiting := waitingToolCalls(job.history)
	if len(waiting) > 0 {
		a.askForApproval(saveCtx, job, waiting, release)

		return
	}

	a.writeAgentReply(ctx, cancel, job)
}

// A reply that waited for approvals carries on with the steps and tokens it
// has left, so asking for approval does not start its limits again.
func agentLimitsLeft(limits agents.Limits, history []model.AgentMessage) agents.Limits {
	stepsUsed := 0
	tokensUsed := int64(0)

	for index := len(history) - 1; index >= 0; index-- {
		message := history[index]

		if message.Role == model.AgentRoleUser {
			break
		}

		if message.Role == model.AgentRoleAgent {
			stepsUsed++
			tokensUsed += message.InputTokens + message.OutputTokens
		}
	}

	limits.MaxSteps -= stepsUsed
	limits.MaxTokens -= tokensUsed

	return limits
}

func (a *App) answerWaitingToolCall(ctx context.Context, job agentReplyJob, toolCall model.AgentToolCall, approved bool) agents.Message {
	call := agents.ToolCall{
		ID:        toolCall.ID,
		ToolName:  toolCall.ToolName,
		InputJSON: toolCall.InputJSON,
	}

	if !approved {
		return agents.ToolErrorResult(call, agentDeclinedText)
	}

	tools := a.agentToolsFor(job.agent.ToolOverrides)

	toolEnabled := slices.ContainsFunc(tools, func(tool agents.Tool) bool {
		return tool.Definition().Name == call.ToolName
	})
	if !toolEnabled {
		return agents.ToolErrorResult(call, agentToolOffText)
	}

	a.sendAgentReplyEvent(job.user.ID, job.thread.ID, agents.ReplyEvent{Type: agents.EventToolStarted, ToolCall: &call})

	limits := agentReplyLimits(a.ConfigStore.Config.AgentSettings, job.agent.Limits)

	toolCtx, cancel := context.WithTimeout(ctx, limits.Timeout)
	defer cancel()

	result := agents.RunToolCall(toolCtx, job.user, tools, call)

	a.sendAgentReplyEvent(job.user.ID, job.thread.ID, agents.ReplyEvent{Type: agents.EventToolFinished, ToolCall: &call, ToolResult: &result})

	return result
}

// askForApproval and endAgentReply release the running reply after saving
// its status but before telling the browser, so a click on the event is not
// refused as a reply still in progress.
func (a *App) askForApproval(ctx context.Context, job agentReplyJob, waiting []model.AgentToolCall, release func()) {
	err := a.Store.Agents.SetThreadReplyStatus(ctx, job.thread.ID, model.AgentReplyNeedsApproval, time.Now().Unix())
	if err != nil {
		tlog.Errorw("Failed to set agent reply status", "thread_id", job.thread.ID, "error", err)
	}

	release()

	a.sendAgentEvent(job.user.ID, model.AgentEventApprovalNeeded, map[string]any{
		"thread_id": job.thread.ID,
		"approvals": a.agentApprovals(ctx, job.user, waiting),
	})
}

func (a *App) endAgentReply(ctx context.Context, job agentReplyJob, status string, reason string, release func()) {
	err := a.Store.Agents.EndThreadReply(ctx, job.thread.ID, status, reason, time.Now().Unix())
	if err != nil {
		tlog.Errorw("Failed to set agent reply status", "thread_id", job.thread.ID, "error", err)
	}

	release()

	if status == model.AgentReplyReady {
		a.sendAgentEvent(job.user.ID, model.AgentEventReplyFinished, map[string]any{
			"thread_id": job.thread.ID,
		})

		return
	}

	a.sendAgentEvent(job.user.ID, model.AgentEventReplyFailed, map[string]any{
		"thread_id": job.thread.ID,
		"status":    status,
		"reason":    reason,
	})
}

func (a *App) agentApprovals(ctx context.Context, user model.User, waiting []model.AgentToolCall) []model.AgentApproval {
	approvals := []model.AgentApproval{}

	for _, toolCall := range waiting {
		approval := model.AgentApproval{
			ToolCallID: toolCall.ID,
			ToolName:   toolCall.ToolName,
			Details:    a.agentApprovalDetails(ctx, user, toolCall.InputJSON),
		}

		approvals = append(approvals, approval)
	}

	return approvals
}

func (a *App) agentApprovalDetails(ctx context.Context, user model.User, inputJSON string) []model.AgentApprovalDetail {
	details := []model.AgentApprovalDetail{}
	input := map[string]any{}

	err := json.Unmarshal([]byte(inputJSON), &input)
	if err != nil {
		return details
	}

	names := agentApprovalNames{app: a, ctx: ctx, user: user, input: input}

	for _, field := range agentApprovalFields(input) {
		detail, shown := names.detail(field, input[field])
		if shown {
			details = append(details, detail)
		}
	}

	return details
}

func agentApprovalFields(input map[string]any) []string {
	fields := []string{}

	for _, field := range agentApprovalFieldOrder {
		_, present := input[field]
		if present {
			fields = append(fields, field)
		}
	}

	others := []string{}

	for field := range input {
		if !slices.Contains(agentApprovalFieldOrder, field) {
			others = append(others, field)
		}
	}

	slices.Sort(others)

	return append(fields, others...)
}

// agentApprovalNames turns the ids in a tool call into names, looked up with
// the user's own access, so the card never names something they cannot see.
type agentApprovalNames struct {
	app      *App
	ctx      context.Context
	user     model.User
	input    map[string]any
	channels []agentChannel

	// Each is read once per card: listing the graph's datasets reads every
	// workspace's field list.
	graphChoices []model.GraphDatasetChoice
	graphTypes   *model.GraphTypes
}

func (n *agentApprovalNames) detail(field string, value any) (model.AgentApprovalDetail, bool) {
	detail := model.AgentApprovalDetail{Field: field}

	switch typed := value.(type) {
	case string:
		text := strings.TrimSpace(typed)
		if text == "" {
			return detail, false
		}

		detail.Value, detail.NotFound = n.describe(field, text)

	case bool:
		detail.Value = fmt.Sprint(typed)

	case map[string]any:
		if field == "columns" {
			detail.Value = describeColumnValues(typed)

			return detail, detail.Value != ""
		}

		encoded, err := json.Marshal(typed)
		if err != nil {
			return detail, false
		}

		detail.Value = string(encoded)

	case []any:
		if field == "filters" {
			detail.Value = describeFilters(typed)

			return detail, detail.Value != ""
		}

		describeItems, isModelChange := modelChangeDescribers[field]
		if isModelChange {
			detail.Value = describeItems(typed)

			return detail, detail.Value != ""
		}

		// An empty list can mean "nobody", such as a meeting whose invitees
		// are all removed, so it is shown rather than left out.
		if len(typed) == 0 {
			detail.Value = "none"

			return detail, true
		}

		ids := []string{}

		for _, item := range typed {
			id, isText := item.(string)
			if isText && strings.TrimSpace(id) != "" {
				ids = append(ids, strings.TrimSpace(id))
			}
		}

		if len(ids) == 0 {
			return detail, false
		}

		detail.Value, detail.NotFound = n.describeList(field, ids)

	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return detail, false
		}

		detail.Value = string(encoded)
	}

	return detail, true
}

func (n *agentApprovalNames) describe(field string, value string) (string, bool) {
	switch field {
	case "channel_id":
		return n.channelName(value)
	case "person_id", "assignee_id":
		if strings.EqualFold(value, "none") {
			return value, false
		}

		return n.describeList(field, []string{value})
	case "parent_folder_id":
		return n.folderName(value)
	case "project_id":
		return n.projectName(value)
	case "table_id", "link_table_id":
		return n.tableName(value)
	case "workspace_id":
		return n.collimatoWorkspaceName(value)
	case "dashboard_id":
		return n.dashboardTitle(value)
	case "task_id", "parent_task_id":
		return n.taskName(value)
	case "reply_to_message_id":
		return n.messageText(value)
	case "meeting_id":
		return n.meetingTitle(value)
	case "connection_id":
		return n.connectionName(value)
	case "chart_id":
		return n.chartName(value)
	case "dataset_id":
		return n.graphDatasetName(value)
	case "key_field_id", "title_field_id", "field_id", "from_field_id":
		return n.graphFieldName(value)
	case "type_id", "from_type_id", "to_type_id":
		return n.graphTypeName(value)
	}

	return value, false
}

func (n *agentApprovalNames) describeList(field string, ids []string) (string, bool) {
	if field == "chart_ids" {
		return n.chartNames(ids)
	}

	if field != "person_ids" && field != "person_id" && field != "assignee_id" {
		return strings.Join(ids, ", "), false
	}

	names := n.app.agentUserNames(uniqueValues(ids))
	shown := []string{}
	notFound := false

	for _, id := range ids {
		name, found := names[id]
		if !found {
			notFound = true
			name = id
		}

		shown = append(shown, name)
	}

	return strings.Join(shown, ", "), notFound
}

func (n *agentApprovalNames) channelName(channelID string) (string, bool) {
	if n.channels == nil {
		channels, err := n.app.agentChannelsFor(n.user)
		if err != nil {
			return channelID, true
		}

		n.channels = channels
	}

	for _, channel := range n.channels {
		if channel.ID == channelID {
			return channel.Name, false
		}
	}

	return channelID, true
}

func (n *agentApprovalNames) folderName(folderID string) (string, bool) {
	folder, err := n.app.openFileForAgent(n.user, folderID)
	if err != nil {
		return folderID, true
	}

	return folder.Name, false
}

func (n *agentApprovalNames) projectName(projectID string) (string, bool) {
	projects, appErr := n.app.GetProjectWorkspaces(n.ctx, n.user)
	if appErr != nil {
		return projectID, true
	}

	for _, project := range projects {
		if project.ID == projectID {
			return project.Title, false
		}
	}

	return projectID, true
}

func (n *agentApprovalNames) tableName(tableID string) (string, bool) {
	projectID := n.inputText("project_id")
	if projectID == "" {
		return tableID, true
	}

	tables, appErr := n.app.GetWorkspaceTables(projectID, n.user, "nav", 0, 0)
	if appErr != nil {
		return tableID, true
	}

	for _, table := range tables {
		if table.ID == tableID {
			return agentTableName(table), false
		}
	}

	return tableID, true
}

func (n *agentApprovalNames) taskName(taskID string) (string, bool) {
	projectID := n.inputText("project_id")
	tableID := n.inputText("table_id")

	if projectID == "" || tableID == "" {
		return taskID, true
	}

	task, _, appErr := n.app.GetItemForTableByID(n.ctx, projectID, tableID, taskID, n.user)
	if appErr != nil {
		return taskID, true
	}

	name, isText := task["name"].(string)
	if !isText || name == "" {
		return taskID, true
	}

	return name, false
}

func (n *agentApprovalNames) meetingTitle(meetingID string) (string, bool) {
	meeting, appErr := n.app.GetMeeting(n.ctx, n.user, meetingID)
	if appErr != nil {
		return meetingID, true
	}

	location := agentClockOf(n.ctx, n.user).location
	start := agentMeetingTime(meeting.ScheduledAt, location)

	if start == "" {
		return meeting.Title, false
	}

	return meeting.Title + " (" + start + ")", false
}

// Only those who may change data models make datasets, and they may not be
// allowed to open the connection settings, so this reads the connection's name
// directly instead of through GetConnectionByID.
func (n *agentApprovalNames) connectionName(connectionID string) (string, bool) {
	if connectionID == model.TwigexDataConnectionID {
		return twigexDataConnection.DisplayName, false
	}

	workspaceID := n.inputText("workspace_id")

	canCreate := n.app.CollimatoWorkspaceHasPermission(n.user, workspaceID, model.CollimatoPermissions.PermissionCreateDataModels)
	canEdit := n.app.CollimatoWorkspaceHasPermission(n.user, workspaceID, model.CollimatoPermissions.PermissionEditDataModels)

	if !canCreate && !canEdit {
		return connectionID, false
	}

	connection, err := n.app.Store.Collimato.GetConnectionByID(connectionID)
	if err != nil || connection == nil || connection.WorkspaceID != workspaceID {
		return connectionID, true
	}

	return connection.DisplayName + " (" + connection.Database + ")", false
}

func (n *agentApprovalNames) loadGraphChoices() ([]model.GraphDatasetChoice, *model.AppError) {
	if n.graphChoices != nil {
		return n.graphChoices, nil
	}

	choices, appErr := n.app.GetGraphDatasetChoices(n.ctx, n.user)
	if appErr != nil {
		return nil, appErr
	}

	n.graphChoices = choices

	return choices, nil
}

func (n *agentApprovalNames) loadGraphTypes() (*model.GraphTypes, *model.AppError) {
	if n.graphTypes != nil {
		return n.graphTypes, nil
	}

	types, appErr := n.app.GetGraphTypes(n.ctx, n.user)
	if appErr != nil {
		return nil, appErr
	}

	n.graphTypes = types

	return types, nil
}

func (n *agentApprovalNames) graphDatasetName(datasetID string) (string, bool) {
	choices, appErr := n.loadGraphChoices()
	if appErr != nil {
		return datasetID, true
	}

	for _, choice := range choices {
		if choice.ID == datasetID {
			return choice.Name + " (" + choice.WorkspaceName + ")", false
		}
	}

	return datasetID, true
}

func (n *agentApprovalNames) graphFieldName(fieldID string) (string, bool) {
	choices, appErr := n.loadGraphChoices()
	if appErr != nil {
		return fieldID, true
	}

	for _, choice := range choices {
		for _, field := range choice.Fields {
			if field.ID == fieldID {
				return field.Name, false
			}
		}
	}

	return fieldID, true
}

func (n *agentApprovalNames) graphTypeName(typeID string) (string, bool) {
	types, appErr := n.loadGraphTypes()
	if appErr != nil {
		return typeID, true
	}

	for _, entityType := range types.EntityTypes {
		if entityType.ID == typeID {
			return entityType.Name, false
		}
	}

	return typeID, true
}

func (n *agentApprovalNames) messageText(messageID string) (string, bool) {
	channelID := n.inputText("channel_id")

	_, notFound := n.channelName(channelID)
	if notFound {
		return messageID, true
	}

	post, err := n.app.Store.Posts.Get(n.ctx, messageID)
	if err != nil || post == nil || post.ChannelID != channelID {
		return messageID, true
	}

	return shortenApprovalText(post.Message), false
}

func (n *agentApprovalNames) inputText(field string) string {
	value, isText := n.input[field].(string)
	if !isText {
		return ""
	}

	return strings.TrimSpace(value)
}

func shortenApprovalText(text string) string {
	runes := []rune(text)
	if len(runes) <= agentApprovalTextMax {
		return text
	}

	shortened := string(runes[:agentApprovalTextMax])

	return shortened + "…"
}

func (n *agentApprovalNames) collimatoWorkspaceName(workspaceID string) (string, bool) {
	workspaces, appErr := n.app.GetWorkspaces(n.ctx, n.user)
	if appErr != nil {
		return workspaceID, true
	}

	for _, workspace := range workspaces {
		if workspace.ID == workspaceID {
			return workspace.Name, false
		}
	}

	return workspaceID, true
}

func (n *agentApprovalNames) dashboardTitle(dashboardID string) (string, bool) {
	workspaceID := n.inputText("workspace_id")

	dashboard, appErr := n.app.GetDashboardByID(n.user, workspaceID, dashboardID)
	if appErr != nil {
		return dashboardID, true
	}

	return dashboard.Title, false
}

func (n *agentApprovalNames) chartNames(chartIDs []string) (string, bool) {
	workspaceID := n.inputText("workspace_id")

	charts, appErr := n.app.GetCharts(n.user, workspaceID)
	if appErr != nil {
		return strings.Join(chartIDs, ", "), true
	}

	shown := []string{}
	notFound := false

	for _, chartID := range chartIDs {
		name := chartID
		found := false

		for _, chart := range charts {
			if chart.ID == chartID {
				name = chart.Name
				found = true
			}
		}

		if !found {
			notFound = true
		}

		shown = append(shown, name)
	}

	return strings.Join(shown, ", "), notFound
}

func (n *agentApprovalNames) chartName(chartID string) (string, bool) {
	workspaceID := n.inputText("workspace_id")

	chart, appErr := n.app.GetChartByID(n.user, workspaceID, chartID)
	if appErr != nil {
		return chartID, true
	}

	return chart.Name, false
}

func describeFilters(filters []any) string {
	lines := []string{}

	for _, item := range filters {
		filter, isObject := item.(map[string]any)
		if !isObject {
			continue
		}

		parts := []string{}

		for _, key := range []string{"field", "operator"} {
			text, isText := filter[key].(string)
			if isText && strings.TrimSpace(text) != "" {
				parts = append(parts, strings.TrimSpace(text))
			}
		}

		values, isList := filter["values"].([]any)
		if isList {
			texts := []string{}

			for _, value := range values {
				texts = append(texts, fmt.Sprint(value))
			}

			if len(texts) > 0 {
				parts = append(parts, strings.Join(texts, ", "))
			}
		}

		if len(parts) > 0 {
			lines = append(lines, strings.Join(parts, " "))
		}
	}

	return strings.Join(lines, "\n")
}

// modelChangeDescribers write the joins, measures and view parts a tool call
// adds as lines a person can check before approving.
var modelChangeDescribers = map[string]func([]any) string{
	"add_joins":    describeJoins,
	"add_measures": describeMeasures,
	"parts":        describeViewParts,
	"add_parts":    describeViewParts,
}

func describeJoins(items []any) string {
	lines := []string{}

	for _, item := range items {
		join, isObject := item.(map[string]any)
		if !isObject {
			continue
		}

		line := fmt.Sprintf("%v on %v = %v (%v)", join["dataset"], join["column"], join["other_column"], join["relationship"])
		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

func describeMeasures(items []any) string {
	lines := []string{}

	for _, item := range items {
		measure, isObject := item.(map[string]any)
		if !isObject {
			continue
		}

		what := measure["column"]
		if measure["type"] == "formula" {
			what = measure["formula"]
		}

		line := fmt.Sprintf("%v: %v of %v", measure["name"], measure["type"], what)
		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

func describeViewParts(items []any) string {
	lines := []string{}

	for _, item := range items {
		part, isObject := item.(map[string]any)
		if !isObject {
			continue
		}

		fields := []string{}

		listed, _ := part["fields"].([]any)
		for _, field := range listed {
			fields = append(fields, fmt.Sprint(field))
		}

		line := fmt.Sprintf("%v: %s", part["path"], strings.Join(fields, ", "))
		lines = append(lines, line)
	}

	return strings.Join(lines, "\n")
}

// describeColumnValues writes the custom columns a task gets, one per line,
// sorted so the card reads the same each time.
func describeColumnValues(columns map[string]any) string {
	names := make([]string, 0, len(columns))
	for name := range columns {
		names = append(names, name)
	}

	slices.Sort(names)

	lines := make([]string, 0, len(names))

	for _, name := range names {
		value := columns[name]

		items, isList := value.([]any)
		if isList {
			texts := make([]string, 0, len(items))
			for _, item := range items {
				texts = append(texts, fmt.Sprint(item))
			}

			value = strings.Join(texts, ", ")
		}

		lines = append(lines, fmt.Sprintf("%s: %v", name, value))
	}

	return strings.Join(lines, "\n")
}
