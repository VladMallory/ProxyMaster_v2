//go:build integration

package platform

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"
)

const defaultIntegrationDSN = "postgres://app:change_me@localhost:5432/app?sslmode=disable"

// openIntegrationDB поднимает отдельную схему, чтобы тест не видел боевые таблицы.
func openIntegrationDB(t *testing.T) *sql.DB {
	t.Helper()

	ctx := context.Background()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = defaultIntegrationDSN
	}

	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open admin db: %v", err)
	}
	if err := admin.PingContext(ctx); err != nil {
		_ = admin.Close()
		t.Fatalf("ping admin db: %v", err)
	}

	schema := fmt.Sprintf("migrate_test_%d", time.Now().UnixNano())
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		_ = admin.Close()
		t.Fatalf("create schema: %v", err)
	}

	t.Cleanup(func() {
		_, _ = admin.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		_ = admin.Close()
	})

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}

	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()

	db, err := Open(ctx, u.String())
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	return db
}

func TestMigrateCreatesFullSchemaAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	db := openIntegrationDB(t)

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("первый Migrate: %v", err)
	}

	tables := []string{
		"devices",
		"processed_payments",
		"referrals",
		"referral_rewards",
		"host_manager_disabled_hosts",
		"autopayments",
	}
	for _, table := range tables {
		var exists bool
		err := db.QueryRowContext(
			ctx,
			`SELECT EXISTS (
				SELECT 1 FROM information_schema.tables
				WHERE table_schema = current_schema() AND table_name = $1
			)`,
			table,
		).Scan(&exists)
		if err != nil {
			t.Fatalf("проверка таблицы %s: %v", table, err)
		}
		if !exists {
			t.Fatalf("после миграции нет таблицы %s", table)
		}
	}

	statuses, err := Status(ctx, db)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(statuses) != 1 {
		t.Fatalf("миграций %d, ожидалась 1", len(statuses))
	}
	if !statuses[0].Applied || statuses[0].Version != 1 {
		t.Fatalf("миграция не отмечена применённой: %+v", statuses[0])
	}

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("повторный Migrate: %v", err)
	}

	current, target, err := Version(ctx, db)
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	if current != 1 || target != 1 {
		t.Fatalf("версия %d из %d, ожидалось 1 из 1", current, target)
	}
}

func TestMigrateUpgradesLegacySchema(t *testing.T) {
	ctx := context.Background()
	db := openIntegrationDB(t)

	legacy := []string{
		`CREATE TABLE devices (
			id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
			username   TEXT        NOT NULL,
			hwid       TEXT,
			label      TEXT,
			expires_at TIMESTAMPTZ NOT NULL,
			revoked_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL DEFAULT now()
		)`,
		`INSERT INTO devices (username, expires_at)
		 VALUES ('legacy-user', now() + interval '1 day')`,
		`CREATE TABLE referrals (
			invitee_id          BIGINT PRIMARY KEY,
			inviter_id          BIGINT NOT NULL,
			invitee_username    TEXT,
			invitee_name        TEXT,
			status              TEXT NOT NULL DEFAULT 'pending',
			activated_by        TEXT,
			threshold_bytes     BIGINT NOT NULL,
			activation_deadline TIMESTAMPTZ NOT NULL,
			last_traffic_bytes  BIGINT NOT NULL DEFAULT 0,
			last_checked_at     TIMESTAMPTZ,
			registered_at       TIMESTAMPTZ,
			activated_at        TIMESTAMPTZ,
			last_error          TEXT,
			created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
		)`,
		`INSERT INTO referrals (invitee_id, inviter_id, threshold_bytes, activation_deadline)
		 VALUES (100, 1, 1073741824, now() + interval '30 days')`,
		`CREATE TABLE referral_rewards (
			id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
			invitee_id       BIGINT NOT NULL REFERENCES referrals(invitee_id) ON DELETE CASCADE,
			recipient_id     BIGINT NOT NULL,
			role             TEXT NOT NULL,
			months           SMALLINT NOT NULL,
			status           TEXT NOT NULL DEFAULT 'pending',
			target_expire_at TIMESTAMPTZ,
			applied_at       TIMESTAMPTZ,
			attempts         INT NOT NULL DEFAULT 0,
			next_attempt_at  TIMESTAMPTZ,
			last_error       TEXT,
			created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
			updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
		)`,
		`INSERT INTO referral_rewards (invitee_id, recipient_id, role, months)
		 VALUES (100, 100, 'invitee', 2)`,
	}
	for _, statement := range legacy {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("подготовка старой схемы: %v", err)
		}
	}

	if err := Migrate(ctx, db); err != nil {
		t.Fatalf("Migrate на старой схеме: %v", err)
	}

	var kind string
	if err := db.QueryRowContext(
		ctx,
		`SELECT kind FROM devices WHERE username = 'legacy-user'`,
	).Scan(&kind); err != nil {
		t.Fatalf("чтение kind старого устройства: %v", err)
	}
	if kind != "base" {
		t.Fatalf("kind старого устройства %q, ожидалось base", kind)
	}

	var hasMonths bool
	if err := db.QueryRowContext(
		ctx,
		`SELECT EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = current_schema()
			  AND table_name = 'referral_rewards'
			  AND column_name = 'months'
		)`,
	).Scan(&hasMonths); err != nil {
		t.Fatalf("проверка колонки months: %v", err)
	}
	if hasMonths {
		t.Fatal("колонка months осталась после миграции")
	}

	var days int
	if err := db.QueryRowContext(
		ctx,
		`SELECT days FROM referral_rewards WHERE invitee_id = 100`,
	).Scan(&days); err != nil {
		t.Fatalf("чтение days после миграции: %v", err)
	}
	if days != 60 {
		t.Fatalf("days = %d, ожидалось 60 (2 месяца * 30)", days)
	}
}

func TestMigrateConcurrentStart(t *testing.T) {
	ctx := context.Background()
	db := openIntegrationDB(t)

	start := make(chan struct{})
	errs := make(chan error, 2)

	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			<-start
			errs <- Migrate(ctx, db)
		})
	}

	close(start)
	wg.Wait()
	close(errs)

	for err := range errs {
		if err != nil {
			t.Fatalf("параллельный Migrate: %v", err)
		}
	}

	current, target, err := Version(ctx, db)
	if err != nil {
		t.Fatalf("Version: %v", err)
	}
	if current != 1 || target != 1 {
		t.Fatalf("версия %d из %d, ожидалось 1 из 1", current, target)
	}
}
