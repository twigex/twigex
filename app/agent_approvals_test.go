// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"database/sql"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/twigex/twigex/internal/agents"
	"github.com/twigex/twigex/model"
)

type recordingTool struct {
	name string

	mu        sync.Mutex
	usersSeen []model.User
}

func (t *recordingTool) Definition() agents.ToolDefinition {
	return agents.ToolDefinition{
		Name:        t.name,
		Description: "Records who ran it.",
		InputSchema: objectSchema(map[string]any{
			"text": textField("Some text."),
		}),
	}
}

func (t *recordingTool) Run(ctx context.Context, user model.User, inputJSON string) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	t.usersSeen = append(t.usersSeen, user)

	return `{"result":"done"}`, nil
}

func (t *recordingTool) runs() int {
	t.mu.Lock()
	defer t.mu.Unlock()

	return len(t.usersSeen)
}

type approvalTest struct {
	app        *App
	agentStore *fakeAgentStore
	provider   *agents.TestProvider
	agent      model.Agent
	thread     model.AgentThread
	readTool   *recordingTool
	postTool   *recordingTool
}

func toolCallReply(toolCalls ...agents.ToolCall) agents.ProviderReply {
	return agents.ProviderReply{
		ToolCalls:    toolCalls,
		FinishReason: agents.FinishedToolCalls,
	}
}

func answerReply(text string) agents.ProviderReply {
	return agents.ProviderReply{
		Text:         text,
		FinishReason: agents.FinishedAnswer,
	}
}

func postCall(id string) agents.ToolCall {
	return agents.ToolCall{ID: id, ToolName: "post", InputJSON: `{"text":"Weekly summary"}`}
}

func newApprovalTest(replies ...agents.ProviderReply) *approvalTest {
	agentStore := newFakeAgentStore()
	a := newAgentTestApp(true, agentStore)

	readTool := &recordingTool{name: "read"}
	postTool := &recordingTool{name: "post"}

	a.testAgentTools = []agentTool{
		{tool: readTool, onByDefault: true},
		{tool: postTool, onByDefault: true, changesData: true},
	}

	provider := &agents.TestProvider{Replies: replies}
	a.testAgentProvider = provider

	agent := seedAgent(agentStore, "admin", true)
	thread := seedThread(agentStore, agent.ID, "user-a")

	return &approvalTest{
		app:        a,
		agentStore: agentStore,
		provider:   provider,
		agent:      agent,
		thread:     thread,
		readTool:   readTool,
		postTool:   postTool,
	}
}

func (test *approvalTest) waitForApproval(t *testing.T) {
	t.Helper()

	test.agentStore.waitForStatus(t, model.AgentReplyNeedsApproval)

	deadline := time.Now().Add(5 * time.Second)

	for test.replyRunning() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for the reply to be released")
		}

		time.Sleep(time.Millisecond)
	}
}

func (test *approvalTest) replyRunning() bool {
	registry := &test.app.agentReplies

	registry.mu.Lock()
	defer registry.mu.Unlock()

	_, running := registry.running[test.thread.ID]

	return running
}

func (test *approvalTest) send(t *testing.T, text string) {
	t.Helper()

	_, appErr := test.app.SendAgentMessage(context.Background(), agentTestUser(), test.thread.ID, model.AgentMessageInput{Text: text})
	if appErr != nil {
		t.Fatalf("SendAgentMessage: %v", appErr)
	}
}

func (test *approvalTest) messages(t *testing.T) []model.AgentMessage {
	t.Helper()

	messages, err := test.agentStore.GetMessages(context.Background(), test.thread.ID)
	if err != nil {
		t.Fatalf("GetMessages: %v", err)
	}

	return messages
}

func (test *approvalTest) resultFor(t *testing.T, toolCallID string) model.AgentMessage {
	t.Helper()

	for _, message := range test.messages(t) {
		if message.Role == model.AgentRoleToolResult && message.ToolCallID == toolCallID {
			return message
		}
	}

	t.Fatalf("no result for %s", toolCallID)

	return model.AgentMessage{}
}

func TestAgentWaitsForApprovalBeforeChangingData(t *testing.T) {
	readCall := agents.ToolCall{ID: "call-read", ToolName: "read", InputJSON: `{"text":"x"}`}
	test := newApprovalTest(toolCallReply(postCall("call-post"), readCall), answerReply("Posted"))

	test.send(t, "Post the summary")
	test.waitForApproval(t)

	if test.postTool.runs() != 0 {
		t.Errorf("want the post tool not run before approval, ran %d times", test.postTool.runs())
	}

	if test.readTool.runs() != 1 {
		t.Errorf("want the read tool run without approval, ran %d times", test.readTool.runs())
	}

	result, appErr := test.app.GetAgentThreadMessages(context.Background(), agentTestUser(), test.thread.ID, 0)
	if appErr != nil {
		t.Fatalf("GetAgentThreadMessages: %v", appErr)
	}

	if len(result.Approvals) != 1 || result.Approvals[0].ToolCallID != "call-post" {
		t.Fatalf("want call-post waiting, got %+v", result.Approvals)
	}

	details := result.Approvals[0].Details
	if len(details) != 1 || details[0].Field != "text" || details[0].Value != "Weekly summary" {
		t.Errorf("want the text shown on the card, got %+v", details)
	}
}

func TestApprovingRunsTheToolAndTheReplyCarriesOn(t *testing.T) {
	test := newApprovalTest(toolCallReply(postCall("call-post")), answerReply("Posted"))

	test.send(t, "Post the summary")
	test.waitForApproval(t)

	appErr := test.app.ApproveAgentToolCall(context.Background(), agentTestUser(), test.thread.ID, "call-post")
	if appErr != nil {
		t.Fatalf("ApproveAgentToolCall: %v", appErr)
	}

	test.agentStore.waitForStatus(t, model.AgentReplyReady)

	if test.postTool.runs() != 1 {
		t.Fatalf("want the post tool run once, ran %d times", test.postTool.runs())
	}

	if test.postTool.usersSeen[0].ID != "user-a" {
		t.Errorf("want the tool run as user-a, got %q", test.postTool.usersSeen[0].ID)
	}

	result := test.resultFor(t, "call-post")
	if result.IsError {
		t.Errorf("want a successful result, got %q", result.Text)
	}

	messages := test.messages(t)
	lastMessage := messages[len(messages)-1]

	if lastMessage.Role != model.AgentRoleAgent || lastMessage.Text != "Posted" {
		t.Errorf("want the agent to answer after the tool, got %+v", lastMessage)
	}
}

func TestDecliningTellsTheAgentAndSkipsTheTool(t *testing.T) {
	test := newApprovalTest(toolCallReply(postCall("call-post")), answerReply("Not posted"))

	test.send(t, "Post the summary")
	test.waitForApproval(t)

	appErr := test.app.DeclineAgentToolCall(context.Background(), agentTestUser(), test.thread.ID, "call-post")
	if appErr != nil {
		t.Fatalf("DeclineAgentToolCall: %v", appErr)
	}

	test.agentStore.waitForStatus(t, model.AgentReplyReady)

	if test.postTool.runs() != 0 {
		t.Errorf("want the post tool not run, ran %d times", test.postTool.runs())
	}

	result := test.resultFor(t, "call-post")
	if !result.IsError || result.Text != agentDeclinedText {
		t.Errorf("want the declined result, got %+v", result)
	}
}

func TestApprovingTwiceIsRefused(t *testing.T) {
	test := newApprovalTest(toolCallReply(postCall("call-post")), answerReply("Posted"))

	test.send(t, "Post the summary")
	test.waitForApproval(t)

	appErr := test.app.ApproveAgentToolCall(context.Background(), agentTestUser(), test.thread.ID, "call-post")
	if appErr != nil {
		t.Fatalf("ApproveAgentToolCall: %v", appErr)
	}

	appErr = test.app.ApproveAgentToolCall(context.Background(), agentTestUser(), test.thread.ID, "call-post")
	if appErr == nil || appErr.Status != http.StatusConflict {
		t.Fatalf("want 409 for the second approval, got %v", appErr)
	}

	test.agentStore.waitForStatus(t, model.AgentReplyReady)

	if test.postTool.runs() != 1 {
		t.Errorf("want the post tool run once, ran %d times", test.postTool.runs())
	}
}

func TestApprovingAToolTurnedOffSinceDoesNotRunIt(t *testing.T) {
	test := newApprovalTest(toolCallReply(postCall("call-post")), answerReply("Could not post"))

	test.send(t, "Post the summary")
	test.waitForApproval(t)

	test.agent.ToolOverrides = map[string]bool{"post": false}
	test.agentStore.agents[test.agent.ID] = test.agent

	appErr := test.app.ApproveAgentToolCall(context.Background(), agentTestUser(), test.thread.ID, "call-post")
	if appErr != nil {
		t.Fatalf("ApproveAgentToolCall: %v", appErr)
	}

	test.agentStore.waitForStatus(t, model.AgentReplyReady)

	if test.postTool.runs() != 0 {
		t.Errorf("want the turned-off tool not run, ran %d times", test.postTool.runs())
	}

	result := test.resultFor(t, "call-post")
	if !result.IsError || result.Text != agentToolOffText {
		t.Errorf("want the tool-off result, got %+v", result)
	}

	outcome := test.shownOutcomeFor(t, "call-post")
	if outcome != model.AgentOutcomeNotDone {
		t.Errorf("want %q, got %q", model.AgentOutcomeNotDone, outcome)
	}
}

func TestSomeoneElseCannotApprove(t *testing.T) {
	test := newApprovalTest(toolCallReply(postCall("call-post")))

	test.send(t, "Post the summary")
	test.waitForApproval(t)

	otherUser := model.User{ID: "user-b", Role: model.SystemUserRoleId}

	appErr := test.app.ApproveAgentToolCall(context.Background(), otherUser, test.thread.ID, "call-post")
	if appErr == nil || appErr.Status != http.StatusNotFound {
		t.Fatalf("want 404, got %v", appErr)
	}

	if test.postTool.runs() != 0 {
		t.Errorf("want the post tool not run, ran %d times", test.postTool.runs())
	}
}

func TestApprovingAnUnknownCallIsNotFound(t *testing.T) {
	test := newApprovalTest(toolCallReply(postCall("call-post")))

	test.send(t, "Post the summary")
	test.waitForApproval(t)

	appErr := test.app.ApproveAgentToolCall(context.Background(), agentTestUser(), test.thread.ID, "call-other")
	if appErr == nil || appErr.Status != http.StatusNotFound {
		t.Fatalf("want 404, got %v", appErr)
	}

	test.waitForApproval(t)

	appErr = test.app.ApproveAgentToolCall(context.Background(), agentTestUser(), test.thread.ID, "call-post")
	if appErr != nil {
		t.Fatalf("want the real call still approvable, got %v", appErr)
	}
}

func TestDecidingWhileAnotherDecisionRunsIsRefused(t *testing.T) {
	test := newApprovalTest(toolCallReply(postCall("call-1"), postCall("call-2")))

	test.send(t, "Post twice")
	test.waitForApproval(t)

	test.app.agentReplies.start(test.thread.ID, func() {})

	appErr := test.app.ApproveAgentToolCall(context.Background(), agentTestUser(), test.thread.ID, "call-2")
	if appErr == nil || appErr.Status != http.StatusConflict {
		t.Fatalf("want 409, got %v", appErr)
	}

	if test.agentStore.threads[test.thread.ID].ReplyStatus != model.AgentReplyNeedsApproval {
		t.Errorf("want the thread still waiting, got %s", test.agentStore.threads[test.thread.ID].ReplyStatus)
	}

	if test.postTool.runs() != 0 {
		t.Errorf("want nothing run, ran %d times", test.postTool.runs())
	}
}

func TestANewMessageDeclinesTheWaitingAction(t *testing.T) {
	test := newApprovalTest(toolCallReply(postCall("call-post")), answerReply("Something else"))

	test.send(t, "Post the summary")
	test.waitForApproval(t)

	test.send(t, "Never mind, what is on today?")
	test.agentStore.waitForStatus(t, model.AgentReplyReady)

	if test.postTool.runs() != 0 {
		t.Errorf("want the post tool not run, ran %d times", test.postTool.runs())
	}

	messages := test.messages(t)
	roles := []string{}

	for _, message := range messages {
		roles = append(roles, message.Role)
	}

	want := []string{
		model.AgentRoleUser,
		model.AgentRoleAgent,
		model.AgentRoleToolResult,
		model.AgentRoleUser,
		model.AgentRoleAgent,
	}

	if len(roles) != len(want) {
		t.Fatalf("want roles %v, got %v", want, roles)
	}

	for index := range want {
		if roles[index] != want[index] {
			t.Fatalf("want roles %v, got %v", want, roles)
		}
	}

	if messages[2].Text != agentSkippedText || !messages[2].IsError {
		t.Errorf("want the skipped result, got %+v", messages[2])
	}
}

func TestTheReplyCarriesOnOnlyAfterEveryCallIsDecided(t *testing.T) {
	test := newApprovalTest(toolCallReply(postCall("call-1"), postCall("call-2")), answerReply("Done"))

	test.send(t, "Post twice")
	test.waitForApproval(t)

	appErr := test.app.ApproveAgentToolCall(context.Background(), agentTestUser(), test.thread.ID, "call-1")
	if appErr != nil {
		t.Fatalf("ApproveAgentToolCall: %v", appErr)
	}

	test.waitForApproval(t)

	if len(test.provider.Requests) != 1 {
		t.Fatalf("want the model not asked again yet, asked %d times", len(test.provider.Requests))
	}

	appErr = test.app.DeclineAgentToolCall(context.Background(), agentTestUser(), test.thread.ID, "call-2")
	if appErr != nil {
		t.Fatalf("DeclineAgentToolCall: %v", appErr)
	}

	test.agentStore.waitForStatus(t, model.AgentReplyReady)

	if test.postTool.runs() != 1 {
		t.Errorf("want the post tool run once, ran %d times", test.postTool.runs())
	}

	if len(test.provider.Requests) != 2 {
		t.Errorf("want the model asked again once, asked %d times", len(test.provider.Requests))
	}
}

func TestWaitingToolCallsAreTheUnansweredCallsOfTheLastAgentMessage(t *testing.T) {
	history := []model.AgentMessage{
		{Role: model.AgentRoleUser, Text: "Hello"},
		{Role: model.AgentRoleAgent, ToolCalls: []model.AgentToolCall{{ID: "old"}}},
		{Role: model.AgentRoleToolResult, ToolCallID: "old"},
		{Role: model.AgentRoleAgent, ToolCalls: []model.AgentToolCall{{ID: "a"}, {ID: "b"}}},
		{Role: model.AgentRoleToolResult, ToolCallID: "a"},
	}

	waiting := waitingToolCalls(history)

	if len(waiting) != 1 || waiting[0].ID != "b" {
		t.Errorf("want only b waiting, got %+v", waiting)
	}
}

func TestAChartsQueryReadsPlainlyOnTheCard(t *testing.T) {
	names := agentApprovalNames{app: &App{}, ctx: context.Background(), user: agentTestUser(), input: map[string]any{}}

	filters := []any{
		map[string]any{"field": "orders.status", "operator": "notEquals", "values": []any{"cancelled", "refunded"}},
		map[string]any{"field": "orders.total", "operator": "set"},
	}

	detail, shown := names.detail("filters", filters)
	if !shown || detail.Value != "orders.status notEquals cancelled, refunded\norders.total set" {
		t.Errorf("want one line per filter, got %q", detail.Value)
	}

	detail, shown = names.detail("measures", []any{"orders.count", "orders.total"})
	if !shown || detail.Value != "orders.count, orders.total" {
		t.Errorf("want the measures listed, got %q", detail.Value)
	}

	fields := agentApprovalFields(map[string]any{"filters": filters, "name": "x", "workspace_id": "ws", "chart_type": "bar"})
	if !slices.Equal(fields, []string{"name", "workspace_id", "chart_type", "filters"}) {
		t.Errorf("want the chart's fields in reading order, got %v", fields)
	}
}

func TestADeclinedActionIsShownAsDeclined(t *testing.T) {
	test := newApprovalTest(toolCallReply(postCall("call-post")), answerReply("Not posted"))

	test.send(t, "Post the summary")
	test.waitForApproval(t)

	appErr := test.app.DeclineAgentToolCall(context.Background(), agentTestUser(), test.thread.ID, "call-post")
	if appErr != nil {
		t.Fatalf("DeclineAgentToolCall: %v", appErr)
	}

	test.agentStore.waitForStatus(t, model.AgentReplyReady)

	outcome := test.shownOutcomeFor(t, "call-post")
	if outcome != model.AgentOutcomeDeclined {
		t.Errorf("want %q, got %q", model.AgentOutcomeDeclined, outcome)
	}
}

func TestAnActionCutOffByARestartIsNotDone(t *testing.T) {
	test := newApprovalTest(answerReply("Sorry, it was not posted"))

	test.agentStore.messages[test.thread.ID] = []model.AgentMessage{
		{ID: "m1", ThreadID: test.thread.ID, Role: model.AgentRoleUser, Text: "Post the summary"},
		{
			ID:        "m2",
			ThreadID:  test.thread.ID,
			Role:      model.AgentRoleAgent,
			ToolCalls: []model.AgentToolCall{{ID: "call-post", ToolName: "post", InputJSON: `{"text":"Weekly summary"}`}},
		},
	}

	thread := test.agentStore.threads[test.thread.ID]
	thread.ReplyStatus = model.AgentReplyInterrupted
	test.agentStore.threads[test.thread.ID] = thread

	test.send(t, "Did it work?")
	test.agentStore.waitForStatus(t, model.AgentReplyReady)

	result := test.resultFor(t, "call-post")
	if result.Text != agentNotFinishedText {
		t.Errorf("want the agent told it was not finished, got %q", result.Text)
	}

	outcome := test.shownOutcomeFor(t, "call-post")
	if outcome != model.AgentOutcomeNotDone {
		t.Errorf("want %q, got %q", model.AgentOutcomeNotDone, outcome)
	}
}

func (test *approvalTest) shownOutcomeFor(t *testing.T, toolCallID string) string {
	t.Helper()

	result, appErr := test.app.GetAgentThreadMessages(context.Background(), agentTestUser(), test.thread.ID, 0)
	if appErr != nil {
		t.Fatalf("GetAgentThreadMessages: %v", appErr)
	}

	for _, message := range result.Messages {
		if message.Role == model.AgentRoleToolResult && message.ToolCallID == toolCallID {
			return message.Outcome
		}
	}

	t.Fatalf("no result for %s", toolCallID)

	return ""
}

func TestUnassigningATaskIsNotShownAsAMissingPerson(t *testing.T) {
	names := agentApprovalNames{app: &App{}, ctx: context.Background(), user: agentTestUser(), input: map[string]any{}}

	detail, shown := names.detail("assignee_id", "none")
	if !shown || detail.NotFound || detail.Value != "none" {
		t.Errorf("want none shown plainly, got %+v", detail)
	}

	fields := agentApprovalFields(map[string]any{"task_id": "t", "status": "Done", "start_date": "2026-11-20", "due_date": "2026-11-21"})
	if !slices.Equal(fields, []string{"task_id", "status", "start_date", "due_date"}) {
		t.Errorf("want the task's fields in reading order, got %v", fields)
	}

	fields = agentApprovalFields(map[string]any{"channel_id": "c", "start": "2026-11-18 10:00", "title": "Sync", "duration_minutes": 30})
	if !slices.Equal(fields, []string{"title", "start", "duration_minutes", "channel_id"}) {
		t.Errorf("want the meeting's fields in reading order, got %v", fields)
	}
}

func TestTheApprovalCardNamesGraphDatasetsFieldsAndTypes(t *testing.T) {
	g := newGraphTypesTestApp()
	g.collimato.workspaces = []model.CollimatoWorkspace{{ID: "ws", Name: "Sales"}}
	company, _ := createCompanyAndOrderTypes(t, g)

	names := agentApprovalNames{app: g.app, ctx: context.Background(), user: graphTypeAdmin, input: map[string]any{}}

	dataset, shown := names.detail("dataset_id", "ds-companies")
	if !shown || dataset.NotFound || dataset.Value != "companies (Sales)" {
		t.Errorf("want the dataset named, got %+v", dataset)
	}

	field, _ := names.detail("key_field_id", "f-companies.key")
	if field.NotFound || field.Value != "companies.key" {
		t.Errorf("want the field named, got %+v", field)
	}

	entityType, _ := names.detail("from_type_id", company.ID)
	if entityType.NotFound || entityType.Value != "Company" {
		t.Errorf("want the type named, got %+v", entityType)
	}

	missing, _ := names.detail("to_type_id", "no-such-type")
	if !missing.NotFound {
		t.Errorf("want an unknown type marked not found, got %+v", missing)
	}
}

func (f *fakeChartStore) GetConnectionByID(id string) (*model.Connection, error) {
	if id != "conn-1" {
		return nil, sql.ErrNoRows
	}

	return &model.Connection{ID: "conn-1", WorkspaceID: "ws", DisplayName: "Taxi", Database: "taxi"}, nil
}

func TestTheApprovalCardNamesTheConnection(t *testing.T) {
	dataModeller := []string{model.CollimatoPermissions.PermissionCreateDataModels.Id}
	a, _, _ := collimatoToolApp(dataModeller)

	names := agentApprovalNames{app: a, ctx: context.Background(), user: analyst(), input: map[string]any{"workspace_id": "ws"}}

	known, _ := names.detail("connection_id", "conn-1")
	if known.NotFound || known.Value != "Taxi (taxi)" {
		t.Errorf("want the connection named, got %+v", known)
	}

	unknown, _ := names.detail("connection_id", "conn-other")
	if !unknown.NotFound {
		t.Errorf("want an unknown connection marked not found, got %+v", unknown)
	}

	viewer, _, _ := collimatoToolApp(chartMaker)
	names.app = viewer

	hidden, _ := names.detail("connection_id", "conn-1")
	if hidden.NotFound || hidden.Value != "conn-1" {
		t.Errorf("want the id shown plainly to someone without data model rights, got %+v", hidden)
	}
}

type waitingTool struct {
	started chan struct{}
}

func (t *waitingTool) Definition() agents.ToolDefinition {
	return agents.ToolDefinition{
		Name:        "post",
		Description: "Waits until the reply is stopped.",
		InputSchema: objectSchema(map[string]any{
			"text": textField("Some text."),
		}),
	}
}

func (t *waitingTool) Run(ctx context.Context, user model.User, inputJSON string) (string, error) {
	close(t.started)

	<-ctx.Done()

	return "", ctx.Err()
}

func TestStoppingWhileAnApprovedToolRunsEndsTheReply(t *testing.T) {
	test := newApprovalTest(toolCallReply(postCall("call-1"), postCall("call-2")))

	tool := &waitingTool{started: make(chan struct{})}
	test.app.testAgentTools = []agentTool{{tool: tool, onByDefault: true, changesData: true}}

	test.send(t, "Post twice")
	test.waitForApproval(t)

	appErr := test.app.ApproveAgentToolCall(context.Background(), agentTestUser(), test.thread.ID, "call-1")
	if appErr != nil {
		t.Fatalf("ApproveAgentToolCall: %v", appErr)
	}

	<-tool.started

	appErr = test.app.StopAgentReply(context.Background(), agentTestUser(), test.thread.ID)
	if appErr != nil {
		t.Fatalf("StopAgentReply: %v", appErr)
	}

	test.agentStore.waitForStatus(t, model.AgentReplyStopped)
}

func TestAReplyCarriesOnWithTheLimitsItHasLeft(t *testing.T) {
	limits := agents.Limits{MaxSteps: 10, MaxTokens: 1000}

	history := []model.AgentMessage{
		{Role: model.AgentRoleUser, Text: "Earlier question"},
		{Role: model.AgentRoleAgent, InputTokens: 500, OutputTokens: 500},
		{Role: model.AgentRoleUser, Text: "Post twice"},
		{Role: model.AgentRoleAgent, InputTokens: 100, OutputTokens: 20},
		{Role: model.AgentRoleToolResult},
		{Role: model.AgentRoleAgent, InputTokens: 200, OutputTokens: 30},
	}

	left := agentLimitsLeft(limits, history)

	if left.MaxSteps != 8 {
		t.Errorf("want 8 steps left, got %d", left.MaxSteps)
	}

	if left.MaxTokens != 650 {
		t.Errorf("want 650 tokens left, got %d", left.MaxTokens)
	}
}

func TestTheCardShowsAnEmptyListOfPeople(t *testing.T) {
	names := agentApprovalNames{app: &App{}, ctx: context.Background(), user: agentTestUser(), input: map[string]any{}}

	detail, shown := names.detail("person_ids", []any{})
	if !shown || detail.Value != "none" {
		t.Errorf("want an empty invite list shown as none, got %+v shown=%v", detail, shown)
	}
}

func TestTheCardShowsTheWholeTextThatWillRun(t *testing.T) {
	names := agentApprovalNames{app: &App{}, ctx: context.Background(), user: agentTestUser(), input: map[string]any{}}
	message := strings.Repeat("a", agentApprovalTextMax) + " and the hidden end"

	detail, shown := names.detail("text", message)
	if !shown || detail.Value != message {
		t.Errorf("want the whole message on the card, got %d characters", len(detail.Value))
	}

	filters := []any{map[string]any{"field": "orders.note", "operator": "equals", "values": []any{message}}}

	detail, _ = names.detail("filters", filters)
	if !strings.HasSuffix(detail.Value, "the hidden end") {
		t.Errorf("want whole filters on the card, got one ending %q", detail.Value[len(detail.Value)-20:])
	}
}

func TestAnUnansweredActionAfterAnInterruptionIsNotCalledUndone(t *testing.T) {
	waiting := []model.AgentToolCall{{ID: "call-1", ToolName: "post_message", InputJSON: "{}"}}

	answers := skippedToolCallAnswers("thread-1", waiting, model.AgentReplyInterrupted)

	if len(answers) != 1 || !strings.Contains(answers[0].Text, "may or may not have been done") {
		t.Errorf("want the model told the result is unknown, got %+v", answers)
	}

	answers = skippedToolCallAnswers("thread-1", waiting, model.AgentReplyNeedsApproval)

	if len(answers) != 1 || answers[0].Text != agentSkippedText {
		t.Errorf("want a skipped approval called not done, got %+v", answers)
	}
}

func TestApprovalCardsSpellOutModelChanges(t *testing.T) {
	joins := []any{map[string]any{"dataset": "statuses", "column": "status", "other_column": "id", "relationship": "many_to_one"}}
	if got := describeJoins(joins); got != "statuses on status = id (many_to_one)" {
		t.Errorf("joins: got %q", got)
	}

	measures := []any{
		map[string]any{"name": "budget", "type": "sum", "column": "c1"},
		map[string]any{"name": "share", "type": "formula", "formula": "{budget} / {count}"},
	}
	if got := describeMeasures(measures); got != "budget: sum of c1\nshare: formula of {budget} / {count}" {
		t.Errorf("measures: got %q", got)
	}

	parts := []any{map[string]any{"path": "tasks.statuses", "fields": []any{"name", "color"}}}
	if got := describeViewParts(parts); got != "tasks.statuses: name, color" {
		t.Errorf("parts: got %q", got)
	}

	names := agentApprovalNames{input: map[string]any{}}
	if name, notFound := names.connectionName(model.TwigexDataConnectionID); name != "Twigex data" || notFound {
		t.Errorf("want Twigex data named, got %q (not found %v)", name, notFound)
	}
}
