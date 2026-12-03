//go:build integration

package subnotification

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	panel "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"go.uber.org/zap"
)

type sendFunc func(context.Context, int64, string) error

func (f sendFunc) Send(ctx context.Context, id int64, msg string) error { return f(ctx, id, msg) }

func TestReminderDelivery(t *testing.T) {
	cfg, err := pgx.ParseConfig(os.Getenv("REMINDER_TEST_DATABASE_URL"))
	if err != nil || os.Getenv("REMINDER_TEST_DATABASE_URL") == "" {
		t.Fatal("set REMINDER_TEST_DATABASE_URL to a test database")
	}
	admin := stdlib.OpenDB(*cfg)
	defer admin.Close()
	schema := fmt.Sprintf("reminder_test_%d", time.Now().UnixNano())
	if _, err := admin.Exec("CREATE SCHEMA " + schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec("DROP SCHEMA " + schema + " CASCADE")
	cfg.RuntimeParams["search_path"] = schema
	db := stdlib.OpenDB(*cfg)
	defer db.Close()
	expiry := "2026-12-04T12:00:00Z"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Query().Get("start") {
		case "0":
			fmt.Fprint(w, `{"response":{"total":2,"users":[{"username":"admin"}]}}`)
		case "1":
			fmt.Fprintf(w, `{"response":{"total":2,"users":[{"username":"42","status":"ACTIVE","expireAt":%q}]}}`, expiry)
		default:
			t.Errorf("unexpected offset %s", r.URL.RawQuery)
		}
	}))
	defer srv.Close()
	client := panel.New(srv.URL, "", zap.NewNop())
	now := func() time.Time { return time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC) }
	clock := now()
	if err := prepare(t.Context(), db, clock); err != nil {
		t.Fatal(err)
	}
	run := func(sender sendFunc) {
		if err := scan(t.Context(), db, client, "", sender, func() time.Time { return clock }); err != nil {
			t.Error(err)
		}
	}
	run(func(context.Context, int64, string) error { return errors.New("temporary send failure") })
	count := func(db *sql.DB, want int) {
		var got int
		if err := db.QueryRow("SELECT count(*) FROM subscription_reminders").Scan(&got); err != nil || got != want {
			t.Fatalf("rows=%d want %d err=%v", got, want, err)
		}
	}
	count(db, 0)
	var mu sync.Mutex
	var messages []string
	send := func(_ context.Context, id int64, msg string) error {
		mu.Lock()
		defer mu.Unlock()
		messages = append(messages, fmt.Sprintf("%d %s", id, msg))
		return nil
	}
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() { run(send) })
	}
	wg.Wait()
	count(db, 1)
	clock = clock.Add(24 * time.Hour)
	run(send)
	run(send)
	clock = clock.Add(24 * time.Hour)
	run(send)
	run(send)
	if len(messages) != 3 {
		t.Fatalf("expected one delivery in each window, got %v", messages)
	}
	// Recreate a legacy row for a client with only one day left.
	if _, err := db.Exec("ALTER TABLE subscription_reminders DROP COLUMN last_window"); err != nil {
		t.Fatal(err)
	}
	if err := prepare(t.Context(), db, clock); err != nil {
		t.Fatal(err)
	}
	run(send)
	if len(messages) != 3 {
		t.Fatal("duplicate after migration", messages)
	}
	expiry = "2026-12-04T11:00:00Z"
	run(send)
	count(db, 2)
	if len(messages) != 4 || messages[0] != "42 Ваша подписка заканчивается 04.12.2026 в 12:00 UTC." || messages[3] != "42 Ваша подписка заканчивается 04.12.2026 в 11:00 UTC." {
		t.Fatal(messages)
	}
}
