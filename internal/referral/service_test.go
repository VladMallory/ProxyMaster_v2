package referral

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Договорённости, из которых выведены ожидания:
//   - бонусы задаются в днях: приглашённому 30, пригласившему 90 по умолчанию;
//   - при привязке фиксируются порог из env и дедлайн 60 дней;
//   - приглашённому добавляется 30 дней к текущему сроку,
//     пригласившему — 90 дней к текущему сроку;
//   - если срок уже истёк, добавка считается от now;
//   - активация только из pending, по трафику >= порога;
//   - после дедлайна или пропажи пользователя из панели приглашение истекает;
//   - награда идемпотентна: если срок уже не меньше target, панель не трогаем;
//   - ошибка панели оставляет награду pending и откладывает повтор.

type fakeRepo struct {
	claimFunc          func(context.Context, Referral) (bool, error)
	pendingFunc        func(context.Context, int) ([]Referral, error)
	touchFunc          func(context.Context, int64, int64, time.Time) error
	expireFunc         func(context.Context, int64, time.Time, string) error
	activateFunc       func(context.Context, int64, string, time.Time, int, int) error
	pendingRewardsFunc func(context.Context, time.Time, int) ([]Reward, error)
	setTargetFunc      func(context.Context, int64, time.Time) error
	applyFunc          func(context.Context, int64, time.Time) error
	failFunc           func(context.Context, int64, string) error
	retryFunc          func(context.Context, int64, time.Time, string) error

	claims       []Referral
	touches      []touchCall
	expirations  []expireCall
	activations  []activateCall
	setTargets   []setTargetCall
	applied      []applyCall
	failed       []failCall
	retries      []retryCall
	stats        Stats
	listViews    []InviteeView
	listErr      error
	statsErr     error
	rewardChecks int
}

type touchCall struct {
	inviteeID int64
	bytes     int64
	at        time.Time
}

type expireCall struct {
	inviteeID int64
	at        time.Time
	reason    string
}

type activateCall struct {
	inviteeID   int64
	activatedBy string
	at          time.Time
	inviteeDays int
	inviterDays int
}

type setTargetCall struct {
	id     int64
	target time.Time
}

type applyCall struct {
	id int64
	at time.Time
}

type failCall struct {
	id     int64
	reason string
}

type retryCall struct {
	id     int64
	next   time.Time
	reason string
}

func (f *fakeRepo) Claim(ctx context.Context, item Referral) (bool, error) {
	f.claims = append(f.claims, item)
	if f.claimFunc != nil {
		return f.claimFunc(ctx, item)
	}

	return true, nil
}

func (f *fakeRepo) Pending(ctx context.Context, limit int) ([]Referral, error) {
	if f.pendingFunc != nil {
		return f.pendingFunc(ctx, limit)
	}

	return nil, nil
}

func (f *fakeRepo) Touch(
	ctx context.Context,
	inviteeID int64,
	trafficBytes int64,
	at time.Time,
) error {
	f.touches = append(f.touches, touchCall{inviteeID, trafficBytes, at})
	if f.touchFunc != nil {
		return f.touchFunc(ctx, inviteeID, trafficBytes, at)
	}

	return nil
}

func (f *fakeRepo) Expire(
	ctx context.Context,
	inviteeID int64,
	at time.Time,
	reason string,
) error {
	f.expirations = append(f.expirations, expireCall{inviteeID, at, reason})
	if f.expireFunc != nil {
		return f.expireFunc(ctx, inviteeID, at, reason)
	}

	return nil
}

func (f *fakeRepo) Activate(
	ctx context.Context,
	inviteeID int64,
	activatedBy string,
	at time.Time,
	inviteeDays, inviterDays int,
) error {
	f.activations = append(f.activations, activateCall{
		inviteeID, activatedBy, at, inviteeDays, inviterDays,
	})
	if f.activateFunc != nil {
		return f.activateFunc(
			ctx, inviteeID, activatedBy, at, inviteeDays, inviterDays,
		)
	}

	return nil
}

func (f *fakeRepo) PendingRewards(
	ctx context.Context,
	now time.Time,
	limit int,
) ([]Reward, error) {
	f.rewardChecks++
	if f.pendingRewardsFunc != nil {
		return f.pendingRewardsFunc(ctx, now, limit)
	}

	return nil, nil
}

func (f *fakeRepo) SetRewardTarget(ctx context.Context, id int64, target time.Time) error {
	f.setTargets = append(f.setTargets, setTargetCall{id, target})
	if f.setTargetFunc != nil {
		return f.setTargetFunc(ctx, id, target)
	}

	return nil
}

func (f *fakeRepo) ApplyReward(ctx context.Context, id int64, at time.Time) error {
	f.applied = append(f.applied, applyCall{id, at})
	if f.applyFunc != nil {
		return f.applyFunc(ctx, id, at)
	}

	return nil
}

func (f *fakeRepo) FailReward(ctx context.Context, id int64, reason string) error {
	f.failed = append(f.failed, failCall{id, reason})
	if f.failFunc != nil {
		return f.failFunc(ctx, id, reason)
	}

	return nil
}

func (f *fakeRepo) RetryReward(
	ctx context.Context,
	id int64,
	next time.Time,
	reason string,
) error {
	f.retries = append(f.retries, retryCall{id, next, reason})
	if f.retryFunc != nil {
		return f.retryFunc(ctx, id, next, reason)
	}

	return nil
}

func (f *fakeRepo) ListByInviter(
	context.Context,
	int64,
	int,
) ([]InviteeView, error) {
	return f.listViews, f.listErr
}

func (f *fakeRepo) Stats(context.Context, int64) (Stats, error) {
	return f.stats, f.statsErr
}

type extendCall struct {
	userID int
	target time.Time
}

type fakePanel struct {
	userFunc    func(context.Context, string) (PanelUser, error)
	extendFunc  func(context.Context, int, time.Time) error
	userCalls   []string
	extendCalls []extendCall
}

func (f *fakePanel) User(ctx context.Context, username string) (PanelUser, error) {
	f.userCalls = append(f.userCalls, username)
	if f.userFunc != nil {
		return f.userFunc(ctx, username)
	}

	return PanelUser{}, ErrUserNotFound
}

func (f *fakePanel) ExtendTo(ctx context.Context, userID int, target time.Time) error {
	f.extendCalls = append(f.extendCalls, extendCall{userID, target})
	if f.extendFunc != nil {
		return f.extendFunc(ctx, userID, target)
	}

	return nil
}

var testNow = time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)

func newTestService(repo Repository, panel Panel, thresholdMB int64) *Service {
	svc := NewService(
		repo,
		panel,
		thresholdMB,
		DefaultInviteeDays,
		DefaultInviterDays,
		nil,
	)
	svc.now = func() time.Time { return testNow }

	return svc
}

func TestFormatMegabytes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mb   int64
		want string
	}{
		{name: "меньше гигабайта", mb: 512, want: "512 МБ"},
		{name: "ровно гигабайт", mb: 1024, want: "1 ГБ"},
		{name: "полтора гигабайта", mb: 1536, want: "1.5 ГБ"},
		{name: "пять гигабайт", mb: 5120, want: "5 ГБ"},
		{name: "сто мегабайт", mb: 100, want: "100 МБ"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.want, FormatMegabytes(tt.mb))
		})
	}
}

func TestNewServiceThreshold(t *testing.T) {
	t.Parallel()

	t.Run("порог из env переводится в байты", func(t *testing.T) {
		t.Parallel()
		svc := newTestService(&fakeRepo{}, &fakePanel{}, 512)

		require.Equal(t, int64(512*1024*1024), svc.ThresholdBytes())
		require.Equal(t, "512 МБ", svc.ThresholdLabel())
	})

	t.Run("нулевой порог заменяется на гигабайт", func(t *testing.T) {
		t.Parallel()
		svc := newTestService(&fakeRepo{}, &fakePanel{}, 0)

		require.Equal(t, int64(1024*1024*1024), svc.ThresholdBytes())
		require.Equal(t, "1 ГБ", svc.ThresholdLabel())
	})
}

func TestNewServiceBonusDays(t *testing.T) {
	t.Parallel()

	t.Run("бонусы берутся из конфига", func(t *testing.T) {
		t.Parallel()
		svc := NewService(&fakeRepo{}, &fakePanel{}, 1024, 15, 45, nil)

		require.Equal(t, 15, svc.InviteeDays())
		require.Equal(t, 45, svc.InviterDays())
	})

	t.Run("неположительные бонусы заменяются на значения по умолчанию", func(t *testing.T) {
		t.Parallel()
		svc := NewService(&fakeRepo{}, &fakePanel{}, 1024, 0, -1, nil)

		require.Equal(t, DefaultInviteeDays, svc.InviteeDays())
		require.Equal(t, DefaultInviterDays, svc.InviterDays())
	})
}

//nolint:funlen
func TestRegisterInvite(t *testing.T) {
	t.Parallel()

	t.Run("новый приглашённый привязывается с порогом и дедлайном", func(t *testing.T) {
		t.Parallel()
		repo := &fakeRepo{}
		svc := newTestService(repo, nil, 4096)
		startedAt := testNow.Add(-time.Second)

		err := svc.RegisterInvite(
			context.Background(), 200, 100, "friend", "Иван", startedAt,
		)
		require.NoError(t, err)
		require.Len(t, repo.claims, 1)

		got := repo.claims[0]
		require.Equal(t, int64(200), got.InviteeID)
		require.Equal(t, int64(100), got.InviterID)
		require.Equal(t, "friend", got.InviteeUsername)
		require.Equal(t, "Иван", got.InviteeName)
		require.Equal(t, StatusPending, got.Status)
		require.Equal(t, int64(4096*1024*1024), got.ThresholdBytes)
		require.Equal(t, startedAt, got.RegisteredAt)
		require.Equal(t, startedAt.Add(60*24*time.Hour), got.ActivationDeadline)
	})

	t.Run("сам себя пригласить нельзя", func(t *testing.T) {
		t.Parallel()
		repo := &fakeRepo{}
		svc := newTestService(repo, nil, 1024)

		err := svc.RegisterInvite(context.Background(), 100, 100, "", "", testNow)
		require.ErrorIs(t, err, ErrSelfInvite)
		require.Empty(t, repo.claims)
	})

	t.Run("пустой или отрицательный id отклоняется", func(t *testing.T) {
		t.Parallel()

		for _, pair := range [][2]int64{{0, 100}, {200, 0}, {-1, 100}, {200, -1}} {
			repo := &fakeRepo{}
			svc := newTestService(repo, nil, 1024)

			err := svc.RegisterInvite(
				context.Background(), pair[0], pair[1], "", "", testNow,
			)
			require.Error(t, err)
			require.Empty(t, repo.claims)
		}
	})

	t.Run("повторная привязка того же приглашённого не ошибка", func(t *testing.T) {
		t.Parallel()
		repo := &fakeRepo{
			claimFunc: func(context.Context, Referral) (bool, error) {
				return false, nil
			},
		}
		svc := newTestService(repo, nil, 1024)

		err := svc.RegisterInvite(context.Background(), 200, 101, "", "", testNow)
		require.NoError(t, err)
		require.Len(t, repo.claims, 1)
	})
}

//nolint:funlen
func TestCheckReferrals(t *testing.T) {
	t.Parallel()

	registeredAt := testNow.Add(-48 * time.Hour)
	ref := func() Referral {
		return Referral{
			InviteeID:          200,
			InviterID:          100,
			Status:             StatusPending,
			ThresholdBytes:     1024 * 1024 * 1024,
			ActivationDeadline: testNow.Add(24 * time.Hour),
			RegisteredAt:       registeredAt,
		}
	}

	t.Run("трафик ниже порога — сохраняем прогресс, не активируем", func(t *testing.T) {
		t.Parallel()
		item := ref()
		repo := &fakeRepo{
			pendingFunc: func(context.Context, int) ([]Referral, error) {
				return []Referral{item}, nil
			},
		}
		panel := &fakePanel{
			userFunc: func(context.Context, string) (PanelUser, error) {
				return PanelUser{
					ID:                   55,
					ExpireAt:             testNow.Add(20 * 24 * time.Hour),
					LifetimeTrafficBytes: item.ThresholdBytes - 1,
				}, nil
			},
		}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.checkReferrals(context.Background()))
		require.Len(t, panel.userCalls, 1)
		require.Equal(t, "200", panel.userCalls[0])
		require.Len(t, repo.touches, 1)
		require.Equal(t, int64(200), repo.touches[0].inviteeID)
		require.Equal(t, item.ThresholdBytes-1, repo.touches[0].bytes)
		require.Equal(t, testNow, repo.touches[0].at)
		require.Empty(t, repo.activations)
		require.Empty(t, repo.expirations)
	})

	t.Run("трафик ровно на пороге — активируем по трафику", func(t *testing.T) {
		t.Parallel()
		item := ref()
		repo := &fakeRepo{
			pendingFunc: func(context.Context, int) ([]Referral, error) {
				return []Referral{item}, nil
			},
		}
		panel := &fakePanel{
			userFunc: func(context.Context, string) (PanelUser, error) {
				return PanelUser{
					ID:                   55,
					ExpireAt:             testNow.Add(20 * 24 * time.Hour),
					LifetimeTrafficBytes: item.ThresholdBytes,
				}, nil
			},
		}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.checkReferrals(context.Background()))
		require.Empty(t, repo.touches)
		require.Len(t, repo.activations, 1)

		got := repo.activations[0]
		require.Equal(t, int64(200), got.inviteeID)
		require.Equal(t, ActivatedByTraffic, got.activatedBy)
		require.Equal(t, testNow, got.at)
		require.Equal(t, DefaultInviteeDays, got.inviteeDays)
		require.Equal(t, DefaultInviterDays, got.inviterDays)
	})

	t.Run("трафик выше порога — активируем", func(t *testing.T) {
		t.Parallel()
		item := ref()
		repo := &fakeRepo{
			pendingFunc: func(context.Context, int) ([]Referral, error) {
				return []Referral{item}, nil
			},
		}
		panel := &fakePanel{
			userFunc: func(context.Context, string) (PanelUser, error) {
				return PanelUser{
					ID:                   55,
					LifetimeTrafficBytes: item.ThresholdBytes * 2,
				}, nil
			},
		}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.checkReferrals(context.Background()))
		require.Len(t, repo.activations, 1)
	})

	t.Run("дедлайн прошёл — приглашение истекает без похода в панель", func(t *testing.T) {
		t.Parallel()
		item := ref()
		item.ActivationDeadline = testNow.Add(-time.Second)
		repo := &fakeRepo{
			pendingFunc: func(context.Context, int) ([]Referral, error) {
				return []Referral{item}, nil
			},
		}
		panel := &fakePanel{}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.checkReferrals(context.Background()))
		require.Empty(t, panel.userCalls)
		require.Len(t, repo.expirations, 1)
		require.Equal(t, int64(200), repo.expirations[0].inviteeID)
		require.Equal(t, testNow, repo.expirations[0].at)
		require.Empty(t, repo.activations)
	})

	t.Run("дедлайн ровно сейчас — приглашение уже истекло", func(t *testing.T) {
		t.Parallel()
		item := ref()
		item.ActivationDeadline = testNow
		repo := &fakeRepo{
			pendingFunc: func(context.Context, int) ([]Referral, error) {
				return []Referral{item}, nil
			},
		}
		panel := &fakePanel{}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.checkReferrals(context.Background()))
		require.Empty(t, panel.userCalls)
		require.Len(t, repo.expirations, 1)
		require.Empty(t, repo.activations)
	})

	t.Run("пользователя нет в панели — приглашение истекает", func(t *testing.T) {
		t.Parallel()
		repo := &fakeRepo{
			pendingFunc: func(context.Context, int) ([]Referral, error) {
				return []Referral{ref()}, nil
			},
		}
		panel := &fakePanel{
			userFunc: func(context.Context, string) (PanelUser, error) {
				return PanelUser{}, ErrUserNotFound
			},
		}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.checkReferrals(context.Background()))
		require.Len(t, repo.expirations, 1)
		require.Empty(t, repo.activations)
		require.Empty(t, repo.touches)
	})

	t.Run("панель недоступна — приглашение остаётся pending", func(t *testing.T) {
		t.Parallel()
		repo := &fakeRepo{
			pendingFunc: func(context.Context, int) ([]Referral, error) {
				return []Referral{ref()}, nil
			},
		}
		panel := &fakePanel{
			userFunc: func(context.Context, string) (PanelUser, error) {
				return PanelUser{}, errors.New("panel down")
			},
		}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.checkReferrals(context.Background()))
		require.Empty(t, repo.expirations)
		require.Empty(t, repo.activations)
		require.Empty(t, repo.touches)
	})

	t.Run("ошибка выборки pending возвращается", func(t *testing.T) {
		t.Parallel()
		repo := &fakeRepo{
			pendingFunc: func(context.Context, int) ([]Referral, error) {
				return nil, errors.New("db down")
			},
		}
		svc := newTestService(repo, &fakePanel{}, 1024)

		require.ErrorContains(t, svc.checkReferrals(context.Background()), "db down")
	})
}

func TestCheckReferralsUsesConfiguredBonusDays(t *testing.T) {
	t.Parallel()

	item := Referral{
		InviteeID:          200,
		InviterID:          100,
		Status:             StatusPending,
		ThresholdBytes:     1024 * 1024 * 1024,
		ActivationDeadline: testNow.Add(24 * time.Hour),
		RegisteredAt:       testNow.Add(-48 * time.Hour),
	}
	repo := &fakeRepo{
		pendingFunc: func(context.Context, int) ([]Referral, error) {
			return []Referral{item}, nil
		},
	}
	panel := &fakePanel{
		userFunc: func(context.Context, string) (PanelUser, error) {
			return PanelUser{
				ID:                   55,
				LifetimeTrafficBytes: item.ThresholdBytes,
			}, nil
		},
	}
	svc := NewService(repo, panel, 1024, 15, 45, nil)
	svc.now = func() time.Time { return testNow }

	require.NoError(t, svc.checkReferrals(context.Background()))
	require.Len(t, repo.activations, 1)
	require.Equal(t, 15, repo.activations[0].inviteeDays)
	require.Equal(t, 45, repo.activations[0].inviterDays)
}

//nolint:funlen
func TestApplyRewards(t *testing.T) {
	t.Parallel()

	inviterReward := Reward{
		ID:          7,
		InviteeID:   200,
		RecipientID: 100,
		Role:        RoleInviter,
		Days:        90,
		Status:      RewardPending,
	}

	t.Run("пригласившему цель считается от текущего срока на 90 дней", func(t *testing.T) {
		t.Parallel()
		repo := &fakeRepo{
			pendingRewardsFunc: func(context.Context, time.Time, int) ([]Reward, error) {
				return []Reward{inviterReward}, nil
			},
		}
		currentExpire := testNow.Add(10 * 24 * time.Hour)
		panel := &fakePanel{
			userFunc: func(context.Context, string) (PanelUser, error) {
				return PanelUser{ID: 55, ExpireAt: currentExpire}, nil
			},
		}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.applyRewards(context.Background()))
		wantTarget := testNow.Add(100 * 24 * time.Hour)

		require.Len(t, repo.setTargets, 1)
		require.Equal(t, int64(7), repo.setTargets[0].id)
		require.Equal(t, wantTarget, repo.setTargets[0].target)
		require.Len(t, panel.extendCalls, 1)
		require.Equal(t, 55, panel.extendCalls[0].userID)
		require.Equal(t, wantTarget, panel.extendCalls[0].target)
		require.Len(t, repo.applied, 1)
		require.Equal(t, int64(7), repo.applied[0].id)
		require.Equal(t, testNow, repo.applied[0].at)
		require.Empty(t, repo.retries)
		require.Empty(t, repo.failed)
	})

	t.Run("просроченная подписка пригласившего продлевается от now", func(t *testing.T) {
		t.Parallel()
		repo := &fakeRepo{
			pendingRewardsFunc: func(context.Context, time.Time, int) ([]Reward, error) {
				return []Reward{inviterReward}, nil
			},
		}
		panel := &fakePanel{
			userFunc: func(context.Context, string) (PanelUser, error) {
				return PanelUser{ID: 55, ExpireAt: testNow.Add(-5 * 24 * time.Hour)}, nil
			},
		}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.applyRewards(context.Background()))
		wantTarget := testNow.Add(90 * 24 * time.Hour)

		require.Len(t, repo.setTargets, 1)
		require.Equal(t, wantTarget, repo.setTargets[0].target)
		require.Len(t, panel.extendCalls, 1)
		require.Equal(t, wantTarget, panel.extendCalls[0].target)
		require.Len(t, repo.applied, 1)
	})

	t.Run("срок уже дальше цели — панель не трогаем, награда applied", func(t *testing.T) {
		t.Parallel()
		reward := inviterReward
		reward.TargetExpireAt = testNow.Add(30 * 24 * time.Hour)
		repo := &fakeRepo{
			pendingRewardsFunc: func(context.Context, time.Time, int) ([]Reward, error) {
				return []Reward{reward}, nil
			},
		}
		panel := &fakePanel{
			userFunc: func(context.Context, string) (PanelUser, error) {
				return PanelUser{ID: 55, ExpireAt: testNow.Add(40 * 24 * time.Hour)}, nil
			},
		}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.applyRewards(context.Background()))
		require.Empty(t, repo.setTargets)
		require.Empty(t, panel.extendCalls)
		require.Len(t, repo.applied, 1)
	})

	t.Run("срок ровно равен цели — панель не трогаем", func(t *testing.T) {
		t.Parallel()
		target := testNow.Add(30 * 24 * time.Hour)
		reward := inviterReward
		reward.TargetExpireAt = target
		repo := &fakeRepo{
			pendingRewardsFunc: func(context.Context, time.Time, int) ([]Reward, error) {
				return []Reward{reward}, nil
			},
		}
		panel := &fakePanel{
			userFunc: func(context.Context, string) (PanelUser, error) {
				return PanelUser{ID: 55, ExpireAt: target}, nil
			},
		}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.applyRewards(context.Background()))
		require.Empty(t, panel.extendCalls)
		require.Len(t, repo.applied, 1)
	})

	t.Run("30 дней приглашённому добавляются к триалу в 30 дней", func(t *testing.T) {
		t.Parallel()
		reward := Reward{
			ID:          8,
			InviteeID:   200,
			RecipientID: 200,
			Role:        RoleInvitee,
			Days:        30,
			Status:      RewardPending,
		}
		repo := &fakeRepo{
			pendingRewardsFunc: func(context.Context, time.Time, int) ([]Reward, error) {
				return []Reward{reward}, nil
			},
		}
		panel := &fakePanel{
			userFunc: func(context.Context, string) (PanelUser, error) {
				return PanelUser{
					ID:                   77,
					ExpireAt:             testNow.Add(30 * 24 * time.Hour),
					LifetimeTrafficBytes: 0,
				}, nil
			},
		}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.applyRewards(context.Background()))
		wantTarget := testNow.Add(60 * 24 * time.Hour)

		require.Len(t, repo.setTargets, 1)
		require.Equal(t, int64(8), repo.setTargets[0].id)
		require.Equal(t, wantTarget, repo.setTargets[0].target)
		require.Len(t, panel.extendCalls, 1)
		require.Equal(t, 77, panel.extendCalls[0].userID)
		require.Equal(t, wantTarget, panel.extendCalls[0].target)
		require.Len(t, repo.applied, 1)
	})

	t.Run("короткий триал приглашённого продлевается на 30 дней", func(t *testing.T) {
		t.Parallel()
		reward := Reward{
			ID:          8,
			InviteeID:   200,
			RecipientID: 200,
			Role:        RoleInvitee,
			Days:        30,
			Status:      RewardPending,
		}
		repo := &fakeRepo{
			pendingRewardsFunc: func(context.Context, time.Time, int) ([]Reward, error) {
				return []Reward{reward}, nil
			},
		}
		panel := &fakePanel{
			userFunc: func(context.Context, string) (PanelUser, error) {
				return PanelUser{ID: 77, ExpireAt: testNow.Add(7 * 24 * time.Hour)}, nil
			},
		}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.applyRewards(context.Background()))
		wantTarget := testNow.Add(37 * 24 * time.Hour)

		require.Len(t, panel.extendCalls, 1)
		require.Equal(t, 77, panel.extendCalls[0].userID)
		require.Equal(t, wantTarget, panel.extendCalls[0].target)
		require.Len(t, repo.applied, 1)
	})

	t.Run("ошибка панели откладывает награду на 10 минут", func(t *testing.T) {
		t.Parallel()
		repo := &fakeRepo{
			pendingRewardsFunc: func(context.Context, time.Time, int) ([]Reward, error) {
				return []Reward{inviterReward}, nil
			},
		}
		panel := &fakePanel{
			userFunc: func(context.Context, string) (PanelUser, error) {
				return PanelUser{ID: 55, ExpireAt: testNow}, nil
			},
			extendFunc: func(context.Context, int, time.Time) error {
				return errors.New("panel down")
			},
		}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.applyRewards(context.Background()))
		require.Len(t, repo.retries, 1)
		require.Equal(t, int64(7), repo.retries[0].id)
		require.Equal(t, testNow.Add(10*time.Minute), repo.retries[0].next)
		require.Contains(t, repo.retries[0].reason, "panel down")
		require.Empty(t, repo.applied)
		require.Empty(t, repo.failed)
	})

	t.Run("получателя нет в панели — награда failed", func(t *testing.T) {
		t.Parallel()
		repo := &fakeRepo{
			pendingRewardsFunc: func(context.Context, time.Time, int) ([]Reward, error) {
				return []Reward{inviterReward}, nil
			},
		}
		panel := &fakePanel{
			userFunc: func(context.Context, string) (PanelUser, error) {
				return PanelUser{}, ErrUserNotFound
			},
		}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.applyRewards(context.Background()))
		require.Len(t, repo.failed, 1)
		require.Equal(t, int64(7), repo.failed[0].id)
		require.NotEmpty(t, repo.failed[0].reason)
		require.Empty(t, repo.retries)
		require.Empty(t, repo.applied)
	})

	t.Run("ошибка сохранения цели не продлевает подписку", func(t *testing.T) {
		t.Parallel()
		repo := &fakeRepo{
			pendingRewardsFunc: func(context.Context, time.Time, int) ([]Reward, error) {
				return []Reward{inviterReward}, nil
			},
			setTargetFunc: func(context.Context, int64, time.Time) error {
				return errors.New("db down")
			},
		}
		panel := &fakePanel{
			userFunc: func(context.Context, string) (PanelUser, error) {
				return PanelUser{ID: 55, ExpireAt: testNow.Add(10 * 24 * time.Hour)}, nil
			},
		}
		svc := newTestService(repo, panel, 1024)

		require.NoError(t, svc.applyRewards(context.Background()))
		require.Empty(t, panel.extendCalls)
		require.Empty(t, repo.applied)
		require.Len(t, repo.retries, 1)
		require.Contains(t, repo.retries[0].reason, "db down")
	})

	t.Run("ошибка выборки наград возвращается", func(t *testing.T) {
		t.Parallel()
		repo := &fakeRepo{
			pendingRewardsFunc: func(context.Context, time.Time, int) ([]Reward, error) {
				return nil, errors.New("db down")
			},
		}
		svc := newTestService(repo, &fakePanel{}, 1024)

		require.ErrorContains(t, svc.applyRewards(context.Background()), "db down")
	})
}
