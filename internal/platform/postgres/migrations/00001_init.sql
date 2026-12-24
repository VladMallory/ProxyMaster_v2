-- +goose Up
-- Baseline: полная схема на момент перевода приложения на версионированные
-- миграции. Все объекты создаются через IF NOT EXISTS, а старые колонки
-- приводятся к актуальному виду, поэтому миграция безопасна и для пустой базы,
-- и для базы, где схема уже была создана прежним platform.Migrate.

-- Устройства: одна строка = одно оплаченное место со своим сроком.
CREATE TABLE IF NOT EXISTS devices (
    id         BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    username   TEXT        NOT NULL,
    hwid       TEXT,
    label      TEXT,
    kind       TEXT        NOT NULL DEFAULT 'base',
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Для уже существующих баз: дописываем колонку вида места.
ALTER TABLE devices ADD COLUMN IF NOT EXISTS kind TEXT NOT NULL DEFAULT 'base';

CREATE UNIQUE INDEX IF NOT EXISTS devices_username_hwid_uq
    ON devices (username, hwid) WHERE hwid IS NOT NULL;

CREATE INDEX IF NOT EXISTS devices_username_idx ON devices (username);

CREATE INDEX IF NOT EXISTS devices_to_revoke_idx
    ON devices (expires_at) WHERE revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS devices_extra_to_revoke_idx
    ON devices (expires_at) WHERE kind = 'extra' AND revoked_at IS NULL;

-- Дедупликация оплат: одна строка на платёж.
CREATE TABLE IF NOT EXISTS processed_payments (
    payment_id TEXT PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Рефералка: привязка «кто кого привёл» и проверка активации по трафику.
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
);

CREATE INDEX IF NOT EXISTS referrals_inviter_idx
    ON referrals (inviter_id, created_at DESC);

CREATE INDEX IF NOT EXISTS referrals_pending_idx
    ON referrals (last_checked_at) WHERE status = 'pending';

-- Журнал начислений: по строке на каждую сторону реферала.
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
);

-- Старые базы хранили бонус в месяцах; переводим в дни при первом запуске.
-- +goose StatementBegin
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
END $$;
-- +goose StatementEnd

CREATE INDEX IF NOT EXISTS referral_rewards_pending_idx
    ON referral_rewards (next_attempt_at) WHERE status = 'pending';

-- Хосты, которые выключил hostManager, и их профиль для обратного включения.
CREATE TABLE IF NOT EXISTS host_manager_disabled_hosts (
    host_uuid    TEXT PRIMARY KEY,
    profile_uuid TEXT NOT NULL,
    disabled_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS host_manager_disabled_hosts_profile_idx
    ON host_manager_disabled_hosts (profile_uuid);

-- Автоплатежи: привязанная карта и параметры ежемесячного списания.
CREATE TABLE IF NOT EXISTS autopayments (
    username           TEXT PRIMARY KEY,
    method_id          TEXT        NOT NULL,
    months             INTEGER     NOT NULL,
    amount_kopecks     BIGINT      NOT NULL,
    pending_payment_id TEXT        NOT NULL DEFAULT '',
    pending_target     TIMESTAMPTZ,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- +goose Down
-- Baseline фиксирует уже существовавшую схему и намеренно не откатывается:
-- удаление этих таблиц уничтожило бы данные. Откатываются только новые миграции.
-- +goose StatementBegin
DO $$
BEGIN
    RAISE EXCEPTION 'baseline migration 00001 is irreversible';
END $$;
-- +goose StatementEnd
