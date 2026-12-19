package subnotification

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	panel "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
)

type Sender interface {
	Send(ctx context.Context, chatID int64, text string) error
}

type subscription struct {
	Username string    `json:"username"`
	Status   string    `json:"status"`
	ExpireAt time.Time `json:"expireAt"`
}

type page struct {
	Response struct {
		Total int            `json:"total"`
		Users []subscription `json:"users"`
	} `json:"response"`
}

// Run checks subscriptions on startup and every fifteen minutes until cancellation.
func Run(ctx context.Context, db *sql.DB, client *panel.Client, key string, sender Sender) {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	ready := false
	for ctx.Err() == nil {
		if !ready {
			err := prepare(ctx, db, time.Now())
			if err != nil {
				log.Printf("subscription reminders schema: %v", err)
			}
			ready = err == nil
		}
		if ready {
			if err := scan(ctx, db, client, key, sender, time.Now); err != nil && ctx.Err() == nil {
				log.Printf("subscription reminders: %v", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// prepare records the current window for legacy deliveries whose send time is unknown.
func prepare(ctx context.Context, db *sql.DB, now time.Time) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, statement := range []string{
		`SELECT pg_advisory_xact_lock(hashtext('subscription_reminders.schema')::bigint)`,
		`CREATE TABLE IF NOT EXISTS subscription_reminders (
 chat_id BIGINT NOT NULL, expires_at TIMESTAMPTZ NOT NULL, PRIMARY KEY(chat_id, expires_at))`,
		`ALTER TABLE subscription_reminders ADD COLUMN IF NOT EXISTS last_window smallint`,
	} {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE subscription_reminders SET last_window = CASE
 WHEN expires_at <= $1::timestamptz + interval '24 hours' THEN 1
 WHEN expires_at <= $1::timestamptz + interval '48 hours' THEN 2
 ELSE 3 END WHERE last_window IS NULL`, now)
	if err != nil {
		return err
	}

	return tx.Commit()
}

func scan(
	ctx context.Context,
	db *sql.DB,
	client *panel.Client,
	key string,
	sender Sender,
	now func() time.Time,
) error {
	const size = 100
	for start := 0; ; {
		path := fmt.Sprintf("/api/users?start=%d&size=%d&%s", start, size, key)
		p, err := panel.Do[page](ctx, client, http.MethodGet, path, nil)
		if err != nil {
			return err
		}
		for _, sub := range p.Response.Users {
			id, window := sub.recipient(now())
			if window == 0 {
				continue
			}
			if err := deliver(ctx, db, sender, id, sub.ExpireAt, window); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				log.Printf("subscription reminder for %d: %v", id, err)
			}
		}
		start += len(p.Response.Users)
		if len(p.Response.Users) == 0 || start >= p.Response.Total {
			return nil
		}
	}
}

func (s subscription) recipient(now time.Time) (int64, int) {
	left := s.ExpireAt.Sub(now)
	if s.Status != "ACTIVE" || left <= 0 || left > 72*time.Hour {
		return 0, 0
	}
	id, err := strconv.ParseInt(s.Username, 10, 64)
	if err != nil || id <= 0 {
		return 0, 0
	}
	switch {
	case left <= 24*time.Hour:
		return id, 1
	case left <= 48*time.Hour:
		return id, 2
	default:
		return id, 3
	}
}

func deliver(
	ctx context.Context,
	db *sql.DB,
	sender Sender,
	id int64,
	expiry time.Time,
	window int,
) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// The unique key serializes workers for the same subscription period.
	result, err := tx.ExecContext(
		ctx,
		`INSERT INTO subscription_reminders(chat_id, expires_at,last_window)
 VALUES($1,$2,$3) ON CONFLICT (chat_id,expires_at) DO UPDATE SET last_window=EXCLUDED.last_window
 WHERE subscription_reminders.last_window > EXCLUDED.last_window`,
		id,
		expiry,
		window,
	)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n == 0 {
		return err
	}
	msg := "Ваша подписка заканчивается " + expiry.UTC().Format("02.01.2006 в 15:04 UTC") + "."
	if err := sender.Send(ctx, id, msg); err != nil {
		return err
	}

	return tx.Commit()
}
