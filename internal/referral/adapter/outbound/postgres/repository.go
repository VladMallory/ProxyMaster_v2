package referralpostgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/VladMallory/ProxyMaster_v2/internal/platform/closer"
	"github.com/VladMallory/ProxyMaster_v2/internal/referral"
)

// Repository хранит рефералы и награды в Postgres.
type Repository struct {
	db *sql.DB
}

func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

// Claim вставляет приглашение. false значит, что приглашённый уже привязан
// к кому-то раньше: первый реферал выигрывает.
func (r *Repository) Claim(
	ctx context.Context,
	item referral.Referral,
) (bool, error) {
	const q = `
	INSERT INTO referrals (
		invitee_id, inviter_id, invitee_username, invitee_name, status,
		threshold_bytes, activation_deadline, registered_at, created_at, updated_at
	)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)
	ON CONFLICT (invitee_id) DO NOTHING`

	res, err := r.db.ExecContext(
		ctx,
		q,
		item.InviteeID,
		item.InviterID,
		item.InviteeUsername,
		item.InviteeName,
		item.Status,
		item.ThresholdBytes,
		item.ActivationDeadline,
		item.RegisteredAt,
		item.CreatedAt,
	)
	if err != nil {
		return false, err
	}

	affected, err := res.RowsAffected()
	if err != nil {
		return false, err
	}

	return affected > 0, nil
}

// Pending возвращает приглашения, у которых ещё не было активации.
func (r *Repository) Pending(
	ctx context.Context,
	limit int,
) (out []referral.Referral, err error) {
	if limit <= 0 {
		return nil, nil
	}

	const q = `
	SELECT invitee_id, inviter_id, COALESCE(invitee_username, ''),
		COALESCE(invitee_name, ''), status, COALESCE(activated_by, ''),
		threshold_bytes, activation_deadline, last_traffic_bytes,
		last_checked_at, registered_at, activated_at, COALESCE(last_error, ''),
		created_at
	FROM referrals
	WHERE status = 'pending' AND registered_at IS NOT NULL
	ORDER BY last_checked_at ASC NULLS FIRST, created_at
	LIMIT $1`

	rows, err := r.db.QueryContext(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer func() { closer.HelpClose(rows, &err) }()

	for rows.Next() {
		item, err := scanReferral(rows)
		if err != nil {
			return nil, err
		}

		out = append(out, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return out, nil
}

func (r *Repository) Touch(
	ctx context.Context,
	inviteeID int64,
	trafficBytes int64,
	at time.Time,
) error {
	const q = `
	UPDATE referrals
	SET last_traffic_bytes = $2, last_checked_at = $3, updated_at = $3
	WHERE invitee_id = $1 AND status = 'pending'`

	_, err := r.db.ExecContext(ctx, q, inviteeID, trafficBytes, at)

	return err
}

// Expire закрывает приглашение и отменяет ещё не применённые награды.
func (r *Repository) Expire(
	ctx context.Context,
	inviteeID int64,
	at time.Time,
	reason string,
) error {
	return r.withTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE referrals
			SET status = 'expired', last_error = $3, updated_at = $2
			WHERE invitee_id = $1 AND status = 'pending'`,
			inviteeID, at, reason,
		)
		if err != nil {
			return err
		}

		affected, err := res.RowsAffected()
		if err != nil {
			return err
		}
		// Приглашение уже активировали, пока воркер шёл к этой строке.
		// Трогать его награды нельзя.
		if affected == 0 {
			return nil
		}

		_, err = tx.ExecContext(ctx, `
			UPDATE referral_rewards
			SET status = 'failed', last_error = $3, updated_at = $2
			WHERE invitee_id = $1 AND status = 'pending'`,
			inviteeID, at, reason,
		)

		return err
	})
}

// Activate переводит приглашение в activated и создаёт награды обеим сторонам.
// Повторный вызов ничего не делает: переход разрешён только из pending.
func (r *Repository) Activate(
	ctx context.Context,
	inviteeID int64,
	activatedBy string,
	at time.Time,
	inviteeDays, inviterDays int,
) error {
	return r.withTx(ctx, func(tx *sql.Tx) error {
		var inviterID int64

		err := tx.QueryRowContext(ctx, `
			UPDATE referrals
			SET status = 'activated', activated_by = $2, activated_at = $3, updated_at = $3
			WHERE invitee_id = $1 AND status = 'pending'
			RETURNING inviter_id`,
			inviteeID, activatedBy, at,
		).Scan(&inviterID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO referral_rewards (
				invitee_id, recipient_id, role, days, status, created_at, updated_at
			)
			VALUES
				($1, $1, 'invitee', $2, 'pending', $3, $3),
				($1, $4, 'inviter', $5, 'pending', $3, $3)
			ON CONFLICT (invitee_id, role) DO NOTHING`,
			inviteeID,
			int16(inviteeDays),
			at,
			inviterID,
			int16(inviterDays),
		)

		return err
	})
}

func (r *Repository) PendingRewards(
	ctx context.Context,
	now time.Time,
	limit int,
) (out []referral.Reward, err error) {
	if limit <= 0 {
		return nil, nil
	}

	const q = `
	SELECT id, invitee_id, recipient_id, role, days, status,
		target_expire_at, applied_at, attempts, next_attempt_at,
		COALESCE(last_error, ''), created_at
	FROM referral_rewards
	WHERE status = 'pending'
	  AND (next_attempt_at IS NULL OR next_attempt_at <= $1)
	ORDER BY next_attempt_at ASC NULLS FIRST, created_at
	LIMIT $2`

	rows, err := r.db.QueryContext(ctx, q, now, limit)
	if err != nil {
		return nil, err
	}
	defer func() { closer.HelpClose(rows, &err) }()

	for rows.Next() {
		item, err := scanReward(rows)
		if err != nil {
			return nil, err
		}

		out = append(out, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return out, nil
}

func (r *Repository) SetRewardTarget(
	ctx context.Context,
	id int64,
	target time.Time,
) error {
	const q = `
	UPDATE referral_rewards
	SET target_expire_at = $2, updated_at = now()
	WHERE id = $1 AND target_expire_at IS NULL`

	_, err := r.db.ExecContext(ctx, q, id, target)

	return err
}

func (r *Repository) ApplyReward(
	ctx context.Context,
	id int64,
	at time.Time,
) error {
	const q = `
	UPDATE referral_rewards
	SET status = 'applied', applied_at = $2, last_error = NULL, updated_at = $2
	WHERE id = $1 AND status = 'pending'`

	_, err := r.db.ExecContext(ctx, q, id, at)

	return err
}

func (r *Repository) FailReward(
	ctx context.Context,
	id int64,
	reason string,
) error {
	const q = `
	UPDATE referral_rewards
	SET status = 'failed', last_error = $2, updated_at = now()
	WHERE id = $1 AND status = 'pending'`

	_, err := r.db.ExecContext(ctx, q, id, reason)

	return err
}

func (r *Repository) RetryReward(
	ctx context.Context,
	id int64,
	next time.Time,
	reason string,
) error {
	const q = `
	UPDATE referral_rewards
	SET attempts = attempts + 1, next_attempt_at = $2,
		last_error = $3, updated_at = now()
	WHERE id = $1 AND status = 'pending'`

	_, err := r.db.ExecContext(ctx, q, id, next, reason)

	return err
}

func (r *Repository) ListByInviter(
	ctx context.Context,
	inviterID int64,
	limit int,
) (out []referral.InviteeView, err error) {
	if limit <= 0 {
		return nil, nil
	}

	const q = `
	SELECT r.invitee_id, COALESCE(r.invitee_username, ''),
		COALESCE(r.invitee_name, ''), r.status, r.activated_at,
		COALESCE((
			SELECT rr.status
			FROM referral_rewards rr
			WHERE rr.invitee_id = r.invitee_id AND rr.role = 'inviter'
		), '')
	FROM referrals r
	WHERE r.inviter_id = $1
	ORDER BY r.created_at DESC
	LIMIT $2`

	rows, err := r.db.QueryContext(ctx, q, inviterID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { closer.HelpClose(rows, &err) }()

	for rows.Next() {
		var (
			item        referral.InviteeView
			activatedAt sql.NullTime
		)

		if err := rows.Scan(
			&item.InviteeID,
			&item.Username,
			&item.Name,
			&item.Status,
			&activatedAt,
			&item.RewardStatus,
		); err != nil {
			return nil, err
		}

		item.ActivatedAt = nullableTime(activatedAt)

		out = append(out, item)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return out, nil
}

func (r *Repository) Stats(
	ctx context.Context,
	inviterID int64,
) (referral.Stats, error) {
	const q = `
	SELECT count(*),
		count(*) FILTER (WHERE r.status = 'activated'),
		COALESCE(sum(CASE
			WHEN rr.role = 'inviter' AND rr.status = 'applied' THEN rr.days
			ELSE 0
		END), 0)
	FROM referrals r
	LEFT JOIN referral_rewards rr
		ON rr.invitee_id = r.invitee_id AND rr.role = 'inviter'
	WHERE r.inviter_id = $1`

	var (
		stats referral.Stats
		days  int64
	)

	if err := r.db.QueryRowContext(ctx, q, inviterID).Scan(
		&stats.Total,
		&stats.Activated,
		&days,
	); err != nil {
		return referral.Stats{}, err
	}

	stats.Days = int(days)

	return stats, nil
}

func (r *Repository) withTx(ctx context.Context, fn func(*sql.Tx) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if err := fn(tx); err != nil {
		return err
	}

	return tx.Commit()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanReferral(row rowScanner) (referral.Referral, error) {
	var (
		item          referral.Referral
		lastCheckedAt sql.NullTime
		registeredAt  sql.NullTime
		activatedAt   sql.NullTime
	)

	if err := row.Scan(
		&item.InviteeID,
		&item.InviterID,
		&item.InviteeUsername,
		&item.InviteeName,
		&item.Status,
		&item.ActivatedBy,
		&item.ThresholdBytes,
		&item.ActivationDeadline,
		&item.LastTrafficBytes,
		&lastCheckedAt,
		&registeredAt,
		&activatedAt,
		&item.LastError,
		&item.CreatedAt,
	); err != nil {
		return referral.Referral{}, err
	}

	item.LastCheckedAt = nullableTime(lastCheckedAt)
	item.RegisteredAt = nullableTime(registeredAt)
	item.ActivatedAt = nullableTime(activatedAt)

	return item, nil
}

func scanReward(row rowScanner) (referral.Reward, error) {
	var (
		item          referral.Reward
		targetExpire  sql.NullTime
		appliedAt     sql.NullTime
		nextAttemptAt sql.NullTime
	)

	if err := row.Scan(
		&item.ID,
		&item.InviteeID,
		&item.RecipientID,
		&item.Role,
		&item.Days,
		&item.Status,
		&targetExpire,
		&appliedAt,
		&item.Attempts,
		&nextAttemptAt,
		&item.LastError,
		&item.CreatedAt,
	); err != nil {
		return referral.Reward{}, err
	}

	item.TargetExpireAt = nullableTime(targetExpire)
	item.AppliedAt = nullableTime(appliedAt)
	item.NextAttemptAt = nullableTime(nextAttemptAt)

	return item, nil
}

func nullableTime(value sql.NullTime) time.Time {
	if !value.Valid {
		return time.Time{}
	}

	return value.Time
}

var _ referral.Repository = (*Repository)(nil)
