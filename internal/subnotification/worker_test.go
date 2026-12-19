package subnotification

import (
	"testing"
	"time"
)

func TestReminderRecipient(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, status, username string
		left                   time.Duration
		id                     int64
		want                   int
	}{
		{"exactly three days", "ACTIVE", "42", 72 * time.Hour, 42, 3},
		{"catch up after downtime", "ACTIVE", "42", time.Hour, 42, 1},
		{"exactly two days", "ACTIVE", "42", 48 * time.Hour, 42, 2},
		{"just over two days", "ACTIVE", "42", 48*time.Hour + 1, 42, 3},
		{"exactly one day", "ACTIVE", "42", 24 * time.Hour, 42, 1},
		{"just over one day", "ACTIVE", "42", 24*time.Hour + 1, 42, 2},
		{"too early", "ACTIVE", "42", 72*time.Hour + time.Nanosecond, 0, 0},
		{"expires now", "ACTIVE", "42", 0, 0, 0},
		{"expired", "ACTIVE", "42", -time.Hour, 0, 0},
		{"disabled", "DISABLED", "42", time.Hour, 0, 0},
		{"non telegram user", "ACTIVE", "admin", time.Hour, 0, 0},
		{"invalid chat", "ACTIVE", "0", time.Hour, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s := subscription{Username: tc.username, Status: tc.status, ExpireAt: now.Add(tc.left)}
			id, ok := s.recipient(now)
			if id != tc.id || ok != tc.want {
				t.Fatalf("recipient = (%d, %d), want (%d, %d)", id, ok, tc.id, tc.want)
			}
		})
	}
}
