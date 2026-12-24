package platform

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	// Для init().
	_ "github.com/jackc/pgx/v5/stdlib"
)

// Open открывает пул к Postgres и проверяет соединение.
func Open(ctx context.Context, dsn string) (*sql.DB, error) {
	if dsn == "" {
		return nil, errors.New("postgres: пустой DATABASE_URL")
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("postgres open: %w", err)
	}

	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(30 * time.Minute)
	db.SetConnMaxIdleTime(5 * time.Minute)

	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()

		return nil, fmt.Errorf("postgres ping: %w", err)
	}

	return db, nil
}

// Хосты, которые выключил hostManager, и их профиль для обратного включения.
const (
	hostManagerDisabledHosts = `
	CREATE TABLE IF NOT EXISTS host_manager_disabled_hosts (
    host_uuid    TEXT PRIMARY KEY,
    profile_uuid TEXT NOT NULL,
    disabled_at  TIMESTAMPTZ NOT NULL DEFAULT now()
)`
	hostManagerDisabledHostsProfile = `
	CREATE INDEX IF NOT EXISTS host_manager_disabled_hosts_profile_idx
    ON host_manager_disabled_hosts (profile_uuid)`
)

func Migrate(ctx context.Context, db *sql.DB) error {
	// Модель «каждое устройство отдельно»: одна строка devices = одно
	// оплаченное место со своим сроком. hwid пуст, пока устройство не подключилось.
	const devices = `
	CREATE TABLE IF NOT EXISTS devices (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username   TEXT        NOT NULL,
    hwid       TEXT,
    label      TEXT,
    kind       TEXT        NOT NULL DEFAULT 'base',
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
	)`
	// Для уже существующих баз: дописываем колонку вида места.
	const devicesKind = `
	ALTER TABLE devices ADD COLUMN IF NOT EXISTS kind TEXT NOT NULL DEFAULT 'base'`
	// Уникальность (username, hwid) только для привязанных мест: свободных
	// строк с hwid IS NULL может быть сколько угодно, поэтому индекс частичный.
	const devicesUsernameHwid = `
	CREATE UNIQUE INDEX IF NOT EXISTS devices_username_hwid_uq
    ON devices (username, hwid) WHERE hwid IS NOT NULL`
	const devicesUsername = `
	CREATE INDEX IF NOT EXISTS devices_username_idx ON devices (username)`
	const devicesToRevoke = `
	CREATE INDEX IF NOT EXISTS devices_to_revoke_idx
    ON devices (expires_at) WHERE revoked_at IS NULL`
	// По нему ходит воркер отзыва истёкших дополнительных мест.
	const devicesExtraToRevoke = `
	CREATE INDEX IF NOT EXISTS devices_extra_to_revoke_idx
    ON devices (expires_at) WHERE kind = 'extra' AND revoked_at IS NULL`
	// Дедупликация оплат: одна строка на платёж, вставляется В ТРАНЗАКЦИИ покупки,
	// поэтому повторный вебхук не создаст места дважды.
	const processedPayments = `
	CREATE TABLE IF NOT EXISTS processed_payments (
    payment_id TEXT PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
)`
	// Рефералка: привязка «кто кого привёл» и проверка активации по трафику.
	const referrals = `
	CREATE TABLE IF NOT EXISTS referrals (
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
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT referrals_not_self CHECK (invitee_id <> inviter_id),
    CONSTRAINT referrals_status CHECK (
        status IN ('pending', 'activated', 'expired')
    ),
    CONSTRAINT referrals_activated_by CHECK (
        activated_by IS NULL OR activated_by IN ('traffic', 'payment')
    )
)`
	const referralsInviter = `
	CREATE INDEX IF NOT EXISTS referrals_inviter_idx
    ON referrals (inviter_id, created_at DESC)`
	// Воркер берёт самых давно проверенных pending, чтобы свежие не голодали.
	const referralsPending = `
	CREATE INDEX IF NOT EXISTS referrals_pending_idx
    ON referrals (last_checked_at) WHERE status = 'pending'`
	// Журнал начислений: по строке на каждую сторону реферала. target_expire_at
	// делает повторное продление идемпотентным: это абсолютная дата, а не +days.
	const referralRewards = `
	CREATE TABLE IF NOT EXISTS referral_rewards (
    id               BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    invitee_id       BIGINT NOT NULL REFERENCES referrals(invitee_id) ON DELETE CASCADE,
    recipient_id     BIGINT NOT NULL,
    role             TEXT NOT NULL,
    days             SMALLINT NOT NULL,
    status           TEXT NOT NULL DEFAULT 'pending',
    target_expire_at TIMESTAMPTZ,
    applied_at       TIMESTAMPTZ,
    attempts         INT NOT NULL DEFAULT 0,
    next_attempt_at  TIMESTAMPTZ,
    last_error       TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT referral_rewards_role CHECK (
        role IN ('invitee', 'inviter')
    ),
    CONSTRAINT referral_rewards_days CHECK (days > 0),
    CONSTRAINT referral_rewards_status CHECK (
        status IN ('pending', 'applied', 'failed')
    ),
    CONSTRAINT referral_rewards_once UNIQUE (invitee_id, role)
)`
	// Старые базы хранили бонус в месяцах; переводим в дни при первом запуске.
	const referralRewardsDays = `
	DO $$
	BEGIN
		IF EXISTS (
			SELECT 1 FROM information_schema.columns
			WHERE table_schema = current_schema()
			  AND table_name = 'referral_rewards'
			  AND column_name = 'months'
		) THEN
			ALTER TABLE referral_rewards RENAME COLUMN months TO days;
			UPDATE referral_rewards SET days = days * 30;
		END IF;
	END $$`
	const referralRewardsPending = `
	CREATE INDEX IF NOT EXISTS referral_rewards_pending_idx
    ON referral_rewards (next_attempt_at) WHERE status = 'pending'`
	// Выполняем в том же ctx из main отмена старта прервёт и миграцию.
	statements := []struct {
		name string
		sql  string
	}{
		{"devices", devices},
		{"devices_kind", devicesKind},
		{"devices_username_hwid_uq", devicesUsernameHwid},
		{"devices_username_idx", devicesUsername},
		{"devices_to_revoke_idx", devicesToRevoke},
		{"devices_extra_to_revoke_idx", devicesExtraToRevoke},
		{"processed_payments", processedPayments},
		{"referrals", referrals},
		{"referrals_inviter_idx", referralsInviter},
		{"referrals_pending_idx", referralsPending},
		{"referral_rewards", referralRewards},
		{"referral_rewards_days", referralRewardsDays},
		{"referral_rewards_pending_idx", referralRewardsPending},
		{"host_manager_disabled_hosts", hostManagerDisabledHosts},
		{"host_manager_disabled_hosts_profile", hostManagerDisabledHostsProfile},
	}

	for _, s := range statements {
		if _, err := db.ExecContext(ctx, s.sql); err != nil {
			return fmt.Errorf("postgres migrate %s: %w", s.name, err)
		}
	}

	return nil
}
