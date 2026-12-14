// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package app

import (
	"context"
	"strings"
	"time"

	"github.com/twigex/twigex/model"
)

const agentTimeLayout = "2006-01-02 15:04"

type agentClock struct {
	location   *time.Location
	twelveHour bool
}

type agentClockKey struct{}

func (a *App) WithAgentClock(ctx context.Context, user model.User, timezone string, clockDisplay string) context.Context {
	clock := agentClockFor(user, timezone, clockDisplay)

	return withAgentClock(ctx, clock)
}

func agentClockFor(user model.User, timezone string, clockDisplay string) agentClock {
	clock := agentClock{
		location:   agentUserLocation(user),
		twelveHour: clockDisplay == "12h",
	}

	name := strings.TrimSpace(timezone)

	// LoadLocation reads these as UTC and as the server's own zone, neither
	// of which is the user's.
	if name == "" || name == "Local" {
		return clock
	}

	location, err := time.LoadLocation(name)
	if err == nil {
		clock.location = location
	}

	return clock
}

func withAgentClock(ctx context.Context, clock agentClock) context.Context {
	return context.WithValue(ctx, agentClockKey{}, clock)
}

// Tools get the clock from the reply's context because the browser sends it
// with each request and the server does not store it.
func agentClockOf(ctx context.Context, user model.User) agentClock {
	clock, found := ctx.Value(agentClockKey{}).(agentClock)
	if found {
		return clock
	}

	fallback := agentClock{location: agentUserLocation(user)}

	return fallback
}

func agentUserTimezone(user model.User) string {
	useAutomatic := false

	switch flag := user.Timezone["useAutomaticTimezone"].(type) {
	case bool:
		useAutomatic = flag
	case string:
		useAutomatic = flag == "true"
	}

	key := "manualTimezone"
	if useAutomatic {
		key = "automaticTimezone"
	}

	name, _ := user.Timezone[key].(string)

	return strings.TrimSpace(name)
}

func agentUserLocation(user model.User) *time.Location {
	name := agentUserTimezone(user)
	if name == "" {
		return time.UTC
	}

	location, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}

	return location
}

// The model has no clock of its own, so without this it cannot work out
// "tomorrow" or "last week".
func agentCurrentTimeNote(clock agentClock, now time.Time) string {
	local := now.In(clock.location)
	zone := clock.location.String()

	if clock.twelveHour {
		current := local.Format("Monday 2 January 2006, 3:04 PM")

		return "The current date and time for the user is " + current + " (" + zone + "). " +
			"Tools give times in this time zone as YYYY-MM-DD HH:MM. Write times for the user on the 12-hour clock, such as 3:04 PM."
	}

	current := local.Format("Monday 2 January 2006, 15:04")

	return "The current date and time for the user is " + current + " (" + zone + "). " +
		"Tools give times in this time zone as YYYY-MM-DD HH:MM."
}
