// Copyright (c) 2022 Twigex, SIA.
// SPDX-License-Identifier: AGPL-3.0-only

package sqlstore

import (
	"context"
	"strings"
	"testing"
)

func TestUserSearchFindsAFullName(t *testing.T) {
	db := requireDB(t)
	cleanTables(t, "users")

	repo := &userRepository{Db: db}

	daniel := insertUser(t, db, userRow{name: "Daniel", lastname: "Novak", email: "daniel@example.com", username: "daniel"})
	insertUser(t, db, userRow{name: "Daniel", lastname: "Berg", email: "dberg@example.com", username: "dberg"})

	for _, query := range []string{"Daniel Novak", "novak daniel", "  Daniel   Novak "} {
		users, err := repo.Search(context.Background(), query, 10)
		if err != nil {
			t.Fatalf("Search %q: %v", query, err)
		}

		if len(users) != 1 || users[0].ID != daniel {
			t.Errorf("search %q: want only Daniel Novak, got %+v", query, users)
		}
	}

	both, err := repo.Search(context.Background(), "Daniel", 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}

	if len(both) != 2 {
		t.Errorf("want a single word to match as before, got %d people", len(both))
	}

	long := "Daniel Novak" + strings.Repeat(" word", 10000)

	_, err = repo.Search(context.Background(), long, 10)
	if err != nil {
		t.Errorf("want a very long search to still run, got %v", err)
	}
}
