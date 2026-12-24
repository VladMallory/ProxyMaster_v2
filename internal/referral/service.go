package referral

import (
	"context"
	"errors"
	"strconv"
	"time"

	"go.uber.org/zap"
)

const (
	// DefaultWorkerInterval как часто проверять трафик и доначислять награды.
	DefaultWorkerInterval = 10 * time.Minute
	// DefaultActivationWindow сколько времени ждём порог трафика.
	DefaultActivationWindow = 60 * 24 * time.Hour

	workerBatchSize  = 100
	rewardRetryDelay = 10 * time.Minute
)

// Repository состояние рефералов и наград в Postgres.
//
//nolint:interfacebloat // сервис использует все методы хранилища
type Repository interface {
	Claim(ctx context.Context, referral Referral) (bool, error)
	Pending(ctx context.Context, limit int) ([]Referral, error)
	Touch(ctx context.Context, inviteeID int64, trafficBytes int64, at time.Time) error
	Expire(ctx context.Context, inviteeID int64, at time.Time, reason string) error
	Activate(
		ctx context.Context,
		inviteeID int64,
		activatedBy string,
		at time.Time,
		inviteeDays, inviterDays int,
	) error

	PendingRewards(ctx context.Context, now time.Time, limit int) ([]Reward, error)
	SetRewardTarget(ctx context.Context, id int64, target time.Time) error
	ApplyReward(ctx context.Context, id int64, at time.Time) error
	FailReward(ctx context.Context, id int64, reason string) error
	RetryReward(ctx context.Context, id int64, next time.Time, reason string) error

	ListByInviter(ctx context.Context, inviterID int64, limit int) ([]InviteeView, error)
	Stats(ctx context.Context, inviterID int64) (Stats, error)
}

// PanelUser данные пользователя, нужные для активации и начисления.
type PanelUser struct {
	ID                   int
	ExpireAt             time.Time
	LifetimeTrafficBytes int64
}

// Panel операции с Remnawave, которые нужны рефералке.
type Panel interface {
	User(ctx context.Context, username string) (PanelUser, error)
	ExtendTo(ctx context.Context, userID int, target time.Time) error
}

// Service бизнес-логика рефералов.
type Service struct {
	repo             Repository
	panel            Panel
	thresholdBytes   int64
	thresholdMB      int64
	inviteeDays      int
	inviterDays      int
	activationWindow time.Duration
	retryDelay       time.Duration
	logger           *zap.Logger
	now              func() time.Time
}

// NewService создаёт сервис рефералов.
func NewService(
	repo Repository,
	panel Panel,
	thresholdMegabyte int64,
	inviteeDays, inviterDays int,
	logger *zap.Logger,
) *Service {
	if logger == nil {
		logger = zap.NewNop()
	}
	// Нулевой порог активировал бы реферал мгновенно, то есть без проверки.
	if thresholdMegabyte <= 0 {
		thresholdMegabyte = 1024
	}
	if inviteeDays <= 0 {
		inviteeDays = DefaultInviteeDays
	}
	if inviterDays <= 0 {
		inviterDays = DefaultInviterDays
	}

	return &Service{
		repo:             repo,
		panel:            panel,
		thresholdBytes:   thresholdMegabyte * 1024 * 1024,
		thresholdMB:      thresholdMegabyte,
		inviteeDays:      inviteeDays,
		inviterDays:      inviterDays,
		activationWindow: DefaultActivationWindow,
		retryDelay:       rewardRetryDelay,
		logger:           logger,
		now:              time.Now,
	}
}

// ThresholdBytes порог трафика в байтах.
func (s *Service) ThresholdBytes() int64 {
	return s.thresholdBytes
}

// ThresholdLabel порог в человекочитаемом виде для меню.
func (s *Service) ThresholdLabel() string {
	return FormatMegabytes(s.thresholdMB)
}

// InviteeDays сколько дней получает приглашённый.
func (s *Service) InviteeDays() int {
	return s.inviteeDays
}

// InviterDays сколько дней получает пригласивший.
func (s *Service) InviterDays() int {
	return s.inviterDays
}

// RegisterInvite запоминает, кто кого привёл. Вызывается только для нового
// пользователя, поэтому registered_at сразу считается выставленным.
func (s *Service) RegisterInvite(
	ctx context.Context,
	inviteeID, inviterID int64,
	inviteeUsername, inviteeName string,
	registeredAt time.Time,
) error {
	if inviteeID <= 0 || inviterID <= 0 {
		return errors.New("рефералка: пустой telegram id")
	}
	if inviteeID == inviterID {
		return ErrSelfInvite
	}
	if registeredAt.IsZero() {
		registeredAt = s.now()
	}

	_, err := s.repo.Claim(ctx, Referral{
		InviteeID:          inviteeID,
		InviterID:          inviterID,
		InviteeUsername:    inviteeUsername,
		InviteeName:        inviteeName,
		Status:             StatusPending,
		ThresholdBytes:     s.thresholdBytes,
		ActivationDeadline: registeredAt.Add(s.activationWindow),
		RegisteredAt:       registeredAt,
		CreatedAt:          registeredAt,
	})

	return err
}

// List возвращает приглашённых пользователя для экрана в Telegram.
func (s *Service) List(
	ctx context.Context,
	inviterID int64,
	limit int,
) ([]InviteeView, error) {
	if limit <= 0 {
		limit = 20
	}

	return s.repo.ListByInviter(ctx, inviterID, limit)
}

// Stats возвращает сводку по пригласившему.
func (s *Service) Stats(ctx context.Context, inviterID int64) (Stats, error) {
	return s.repo.Stats(ctx, inviterID)
}

// RunWorker запускает проверку трафика и начисление наград.
func (s *Service) RunWorker(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = DefaultWorkerInterval
	}

	s.runOnce(ctx)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runOnce(ctx)
		}
	}
}

func (s *Service) runOnce(ctx context.Context) {
	if err := s.checkReferrals(ctx); err != nil {
		s.logger.Error("рефералка: проверка приглашений", zap.Error(err))
	}

	if err := s.applyRewards(ctx); err != nil {
		s.logger.Error("рефералка: начисление наград", zap.Error(err))
	}
}

// checkReferrals проверяет трафик приглашённых и активирует рефералы.
func (s *Service) checkReferrals(ctx context.Context) error {
	now := s.now()

	refs, err := s.repo.Pending(ctx, workerBatchSize)
	if err != nil {
		return err
	}

	for _, ref := range refs {
		s.checkReferral(ctx, ref, now)
	}

	return nil
}

func (s *Service) checkReferral(ctx context.Context, ref Referral, now time.Time) {
	if !ref.ActivationDeadline.After(now) {
		s.expireReferral(ctx, ref.InviteeID, now, "истекло время активации")

		return
	}

	user, err := s.panel.User(ctx, strconv.FormatInt(ref.InviteeID, 10))
	if errors.Is(err, ErrUserNotFound) {
		s.expireReferral(ctx, ref.InviteeID, now, "пользователя нет в панели")

		return
	}
	if err != nil {
		s.logger.Warn(
			"рефералка: панель не отдала пользователя",
			zap.Int64("invitee_id", ref.InviteeID),
			zap.Error(err),
		)

		return
	}

	if user.LifetimeTrafficBytes < ref.ThresholdBytes {
		s.touchReferral(ctx, ref.InviteeID, user.LifetimeTrafficBytes, now)

		return
	}

	if err := s.activate(ctx, ref, ActivatedByTraffic, now); err != nil {
		s.logger.Warn(
			"рефералка: не удалось активировать приглашение",
			zap.Int64("invitee_id", ref.InviteeID),
			zap.Error(err),
		)
	}
}

func (s *Service) expireReferral(
	ctx context.Context,
	inviteeID int64,
	now time.Time,
	reason string,
) {
	if err := s.repo.Expire(ctx, inviteeID, now, reason); err != nil {
		s.logger.Warn(
			"рефералка: не удалось закрыть приглашение",
			zap.Int64("invitee_id", inviteeID),
			zap.Error(err),
		)
	}
}

func (s *Service) touchReferral(
	ctx context.Context,
	inviteeID int64,
	trafficBytes int64,
	now time.Time,
) {
	if err := s.repo.Touch(ctx, inviteeID, trafficBytes, now); err != nil {
		s.logger.Warn(
			"рефералка: не удалось сохранить трафик",
			zap.Int64("invitee_id", inviteeID),
			zap.Error(err),
		)
	}
}

// activate переводит приглашение в activated и создаёт обе награды.
func (s *Service) activate(
	ctx context.Context,
	ref Referral,
	activatedBy string,
	at time.Time,
) error {
	return s.repo.Activate(
		ctx,
		ref.InviteeID,
		activatedBy,
		at,
		s.inviteeDays,
		s.inviterDays,
	)
}

// applyRewards добавляет получателям дни к текущему сроку подписки.
func (s *Service) applyRewards(ctx context.Context) error {
	now := s.now()

	rewards, err := s.repo.PendingRewards(ctx, now, workerBatchSize)
	if err != nil {
		return err
	}

	for _, reward := range rewards {
		if err := s.applyReward(ctx, reward, now); err != nil {
			s.logger.Warn(
				"рефералка: награда отложена",
				zap.Int64("reward_id", reward.ID),
				zap.Int64("recipient_id", reward.RecipientID),
				zap.Error(err),
			)

			if rerr := s.repo.RetryReward(
				ctx,
				reward.ID,
				now.Add(s.retryDelay),
				err.Error(),
			); rerr != nil {
				s.logger.Warn(
					"рефералка: не удалось отложить награду",
					zap.Int64("reward_id", reward.ID),
					zap.Error(rerr),
				)
			}
		}
	}

	return nil
}

func (s *Service) applyReward(
	ctx context.Context,
	reward Reward,
	now time.Time,
) error {
	user, err := s.panel.User(ctx, strconv.FormatInt(reward.RecipientID, 10))
	if errors.Is(err, ErrUserNotFound) {
		return s.repo.FailReward(ctx, reward.ID, "пользователя нет в панели")
	}
	if err != nil {
		return err
	}

	target := reward.TargetExpireAt
	if target.IsZero() {
		base := user.ExpireAt
		if base.Before(now) {
			base = now
		}

		target = base.AddDate(0, 0, reward.Days)

		if err := s.repo.SetRewardTarget(ctx, reward.ID, target); err != nil {
			return err
		}
	}

	if user.ExpireAt.Before(target) {
		if err := s.panel.ExtendTo(ctx, user.ID, target); err != nil {
			return err
		}
	}

	return s.repo.ApplyReward(ctx, reward.ID, now)
}
