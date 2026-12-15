// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package api

import (
	"net/http"
	"strconv"

	"github.com/gorilla/mux"
	"github.com/twigex/twigex/model"
)

func (a *API) initAgents() {
	a.BaseRoutes.Agents.HandleFunc("", a.getAgents).Methods("GET")
	a.BaseRoutes.Agents.HandleFunc("", a.createAgent).Methods("POST")
	a.BaseRoutes.Agents.HandleFunc("/models", a.getAgentProviderChoices).Methods("GET")
	a.BaseRoutes.Agents.HandleFunc("/tools", a.getAgentToolChoices).Methods("GET")
	a.BaseRoutes.Agents.HandleFunc("/threads", a.getAgentThreads).Methods("GET")
	a.BaseRoutes.Agents.HandleFunc("/threads", a.createAgentThread).Methods("POST")
	a.BaseRoutes.Agents.HandleFunc("/threads/{id}", a.renameAgentThread).Methods("PUT")
	a.BaseRoutes.Agents.HandleFunc("/threads/{id}", a.deleteAgentThread).Methods("DELETE")
	a.BaseRoutes.Agents.HandleFunc("/threads/{id}/messages", a.getAgentThreadMessages).Methods("GET")
	a.BaseRoutes.Agents.HandleFunc("/threads/{id}/messages", a.sendAgentMessage).Methods("POST")
	a.BaseRoutes.Agents.HandleFunc("/threads/{id}/messages/{message_id}/edit", a.editAgentMessage).Methods("POST")
	a.BaseRoutes.Agents.HandleFunc("/threads/{id}/stop", a.stopAgentReply).Methods("POST")
	a.BaseRoutes.Agents.HandleFunc("/threads/{id}/archive", a.archiveAgentThread).Methods("POST")
	a.BaseRoutes.Agents.HandleFunc("/threads/{id}/summarize", a.summarizeAgentThread).Methods("POST")
	a.BaseRoutes.Agents.HandleFunc("/threads/{id}/unarchive", a.unarchiveAgentThread).Methods("POST")
	a.BaseRoutes.Agents.HandleFunc("/threads/{id}/tool-calls/{call_id}/approve", a.approveAgentToolCall).Methods("POST")
	a.BaseRoutes.Agents.HandleFunc("/threads/{id}/tool-calls/{call_id}/decline", a.declineAgentToolCall).Methods("POST")
	a.BaseRoutes.Agents.HandleFunc("/{id}", a.updateAgent).Methods("PUT")
	a.BaseRoutes.Agents.HandleFunc("/{id}", a.deleteAgent).Methods("DELETE")

	a.BaseRoutes.Agents.Use(a.RequireSession)
	a.BaseRoutes.Agents.Use(a.RequireCSRF)
}

func (a *API) getAgents(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	agents, appErr := a.app.GetAgents(r.Context(), *user)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	respondJSON(w, http.StatusOK, agents)
}

func (a *API) createAgent(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	var input model.AgentInput
	if !decodeBody(w, r, &input) {
		return
	}

	agent, appErr := a.app.CreateAgent(r.Context(), *user, input)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	respondJSON(w, http.StatusOK, agent)
}

func (a *API) updateAgent(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	var input model.AgentInput
	if !decodeBody(w, r, &input) {
		return
	}

	agent, appErr := a.app.UpdateAgent(r.Context(), *user, mux.Vars(r)["id"], input)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	respondJSON(w, http.StatusOK, agent)
}

func (a *API) deleteAgent(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	appErr = a.app.DeleteAgent(r.Context(), *user, mux.Vars(r)["id"])
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (a *API) getAgentProviderChoices(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	choices, appErr := a.app.GetAgentProviderChoices(*user)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	respondJSON(w, http.StatusOK, choices)
}

func (a *API) getAgentThreads(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	archived := r.URL.Query().Get("archived") == "true"

	threads, appErr := a.app.GetAgentThreads(r.Context(), *user, archived)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	respondJSON(w, http.StatusOK, threads)
}

func (a *API) createAgentThread(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	var input model.AgentThreadInput
	if !decodeBody(w, r, &input) {
		return
	}

	query := r.URL.Query()
	ctx := a.app.WithAgentClock(r.Context(), *user, query.Get("tz"), query.Get("clock"))

	thread, appErr := a.app.CreateAgentThread(ctx, *user, input)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	respondJSON(w, http.StatusOK, thread)
}

func (a *API) getAgentThreadMessages(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	threadID := mux.Vars(r)["id"]
	query := r.URL.Query()
	ctx := a.app.WithAgentClock(r.Context(), *user, query.Get("tz"), query.Get("clock"))

	var threadMessages *model.AgentThreadMessages

	afterPosition, err := strconv.Atoi(r.URL.Query().Get("after"))
	if err == nil {
		threadMessages, appErr = a.app.GetAgentThreadMessagesAfter(ctx, *user, threadID, afterPosition)
	} else {
		beforePosition, err := strconv.Atoi(r.URL.Query().Get("before"))
		if err != nil {
			beforePosition = 0
		}

		threadMessages, appErr = a.app.GetAgentThreadMessages(ctx, *user, threadID, beforePosition)
	}

	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	respondJSON(w, http.StatusOK, threadMessages)
}

func (a *API) sendAgentMessage(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	var input model.AgentMessageInput
	if !decodeBody(w, r, &input) {
		return
	}

	query := r.URL.Query()
	ctx := a.app.WithAgentClock(r.Context(), *user, query.Get("tz"), query.Get("clock"))

	message, appErr := a.app.SendAgentMessage(ctx, *user, mux.Vars(r)["id"], input)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	respondJSON(w, http.StatusOK, message)
}

func (a *API) editAgentMessage(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	var input model.AgentMessageInput
	if !decodeBody(w, r, &input) {
		return
	}

	query := r.URL.Query()
	ctx := a.app.WithAgentClock(r.Context(), *user, query.Get("tz"), query.Get("clock"))
	vars := mux.Vars(r)

	message, appErr := a.app.EditAgentMessage(ctx, *user, vars["id"], vars["message_id"], input)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	respondJSON(w, http.StatusOK, message)
}

func (a *API) stopAgentReply(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	appErr = a.app.StopAgentReply(r.Context(), *user, mux.Vars(r)["id"])
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (a *API) renameAgentThread(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	var input model.AgentThreadRenameInput
	if !decodeBody(w, r, &input) {
		return
	}

	thread, appErr := a.app.RenameAgentThread(r.Context(), *user, mux.Vars(r)["id"], input.Title)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	respondJSON(w, http.StatusOK, thread)
}

func (a *API) summarizeAgentThread(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	appErr = a.app.SummarizeAgentThread(r.Context(), *user, mux.Vars(r)["id"])
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	w.WriteHeader(http.StatusAccepted)
}

func (a *API) archiveAgentThread(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	thread, appErr := a.app.ArchiveAgentThread(r.Context(), *user, mux.Vars(r)["id"])
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	respondJSON(w, http.StatusOK, thread)
}

func (a *API) unarchiveAgentThread(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	thread, appErr := a.app.UnarchiveAgentThread(r.Context(), *user, mux.Vars(r)["id"])
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	respondJSON(w, http.StatusOK, thread)
}

func (a *API) deleteAgentThread(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	appErr = a.app.DeleteAgentThread(r.Context(), *user, mux.Vars(r)["id"])
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (a *API) approveAgentToolCall(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	vars := mux.Vars(r)

	query := r.URL.Query()
	ctx := a.app.WithAgentClock(r.Context(), *user, query.Get("tz"), query.Get("clock"))

	appErr = a.app.ApproveAgentToolCall(ctx, *user, vars["id"], vars["call_id"])
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (a *API) declineAgentToolCall(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	vars := mux.Vars(r)

	query := r.URL.Query()
	ctx := a.app.WithAgentClock(r.Context(), *user, query.Get("tz"), query.Get("clock"))

	appErr = a.app.DeclineAgentToolCall(ctx, *user, vars["id"], vars["call_id"])
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	w.WriteHeader(http.StatusOK)
}

func (a *API) getAgentToolChoices(w http.ResponseWriter, r *http.Request) {
	user, appErr := a.app.GetCurrentUser(r)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	choices, appErr := a.app.GetAgentToolChoices(*user)
	if appErr != nil {
		respondAppError(w, r, appErr)
		return
	}

	respondJSON(w, http.StatusOK, choices)
}
