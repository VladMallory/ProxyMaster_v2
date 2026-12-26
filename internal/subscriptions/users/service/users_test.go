package userscase

import (
	"context"
	"errors"
	"testing"
	"time"

	subdomain "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/users/domain"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

type fakeUserRepository struct {
	getByUsernameFunc func(ctx context.Context, username string) (subdomain.UserResponse, error)
	getByIDFunc       func(ctx context.Context, userID int) (subdomain.UserResponse, error)
	createUserFunc    func(
		ctx context.Context,
		username, telegramUsername string,
		days int,
		trafficLimit int64,
	) (subdomain.User, error)
	extendExpire func(ctx context.Context, userID int, expireAt time.Time) error
}

func (f *fakeUserRepository) GetByUsername(
	ctx context.Context,
	username string,
) (subdomain.UserResponse, error) {
	return f.getByUsernameFunc(ctx, username)
}

func (f *fakeUserRepository) GetByID(
	ctx context.Context,
	userID int,
) (subdomain.UserResponse, error) {
	return f.getByIDFunc(ctx, userID)
}

func (f *fakeUserRepository) CreateUser(
	ctx context.Context,
	username string,
	telegramUsername string,
	days int,
	trafficLimit int64,
) (subdomain.User, error) {
	return f.createUserFunc(ctx, username, telegramUsername, days, trafficLimit)
}

func (f *fakeUserRepository) ExtendExpire(
	ctx context.Context,
	userID int,
	expireAt time.Time,
) error {
	return f.extendExpire(ctx, userID, expireAt)
}

//nolint:funlen
func TestUserUseCase_GetOrCreateSub(t *testing.T) {
	t.Parallel()

	futureExpire := time.Now().Add(72 * time.Hour).Format(time.RFC3339)

	tests := []struct {
		name               string
		repo               *fakeUserRepository
		defaultDeviceLimit int
		wantErr            bool
		wantErrSubstr      string
		wantCreated        bool
		check              func(t *testing.T, got subdomain.User)
	}{
		{
			name:        "юзер не найден -> создаём нового на 30 дней",
			wantCreated: true,
			repo: &fakeUserRepository{
				getByUsernameFunc: func(_ context.Context, _ string) (subdomain.UserResponse, error) {
					return subdomain.UserResponse{}, subdomain.ErrNoFindUser
				},
				createUserFunc: func(
					_ context.Context,
					username, telegramUsername string,
					days int,
					_ int64,
				) (subdomain.User, error) {
					require.Equal(t, "vlad", username)
					require.Equal(t, "vlad_tg", telegramUsername)
					require.Equal(t, 30, days)

					return subdomain.User{Name: username, Days: days, UUID: "uuid-new"}, nil
				},
			},
			check: func(t *testing.T, got subdomain.User) {
				require.Equal(t, "vlad", got.Name)
				require.Equal(t, 30, got.Days)
				require.Equal(t, "uuid-new", got.UUID)
			},
		},
		{
			name: "создание нового юзера упало -> ошибка пробрасывается как есть",
			repo: &fakeUserRepository{
				getByUsernameFunc: func(_ context.Context, _ string) (subdomain.UserResponse, error) {
					return subdomain.UserResponse{}, subdomain.ErrNoFindUser
				},
				createUserFunc: func(_ context.Context, _, _ string, _ int, _ int64) (subdomain.User, error) {
					return subdomain.User{}, errors.New("create failed")
				},
			},
			wantErr:       true,
			wantErrSubstr: "create failed",
		},
		{
			name: "репозиторий вернул произвольную ошибку -> пробрасывается как есть",
			repo: &fakeUserRepository{
				getByUsernameFunc: func(_ context.Context, _ string) (subdomain.UserResponse, error) {
					return subdomain.UserResponse{}, errors.New("db unavailable")
				},
			},
			wantErr:       true,
			wantErrSubstr: "db unavailable",
		},
		{
			name: "существующий юзер с валидной датой -> корректный маппинг + remainingDays",
			repo: &fakeUserRepository{
				getByUsernameFunc: func(_ context.Context, _ string) (subdomain.UserResponse, error) {
					return subdomain.UserResponse{
						Username:        "people1",
						UUID:            "uuid-123",
						HWIDDeviceLimit: 3,
						SubscriptionURL: "https://sub.example.com/vlad",
						ExpireAt:        futureExpire,
					}, nil
				},
			},
			check: func(t *testing.T, got subdomain.User) {
				require.Equal(t, "people1", got.Name)
				require.Equal(t, "uuid-123", got.UUID)
				require.Equal(t, 3, got.Device)
				require.Equal(t, "https://sub.example.com/vlad", got.URL)
				require.InDelta(t, 3, got.Days, 1)
			},
		},
		{
			name: "панель вернула 0 устройств -> подставляем defaultDeviceLimit из env",
			repo: &fakeUserRepository{
				getByUsernameFunc: func(_ context.Context, _ string) (subdomain.UserResponse, error) {
					return subdomain.UserResponse{
						Username:        "people1",
						UUID:            "uuid-123",
						HWIDDeviceLimit: 0,
						SubscriptionURL: "https://sub.example.com/vlad",
						ExpireAt:        futureExpire,
					}, nil
				},
			},
			defaultDeviceLimit: 3,
			check: func(t *testing.T, got subdomain.User) {
				require.Equal(t, 3, got.Device)
			},
		},
		{
			name: "панель вернула 0 устройств и env не задан -> остаётся 0",
			repo: &fakeUserRepository{
				getByUsernameFunc: func(_ context.Context, _ string) (subdomain.UserResponse, error) {
					return subdomain.UserResponse{
						Username:        "people1",
						HWIDDeviceLimit: 0,
						ExpireAt:        futureExpire,
					}, nil
				},
			},
			defaultDeviceLimit: 0,
			check: func(t *testing.T, got subdomain.User) {
				require.Equal(t, 0, got.Device)
			},
		},
		{
			name: "панель вернула свой лимит -> defaultDeviceLimit из env игнорируется",
			repo: &fakeUserRepository{
				getByUsernameFunc: func(_ context.Context, _ string) (subdomain.UserResponse, error) {
					return subdomain.UserResponse{
						Username:        "people1",
						HWIDDeviceLimit: 5,
						ExpireAt:        futureExpire,
					}, nil
				},
			},
			defaultDeviceLimit: 3,
			check: func(t *testing.T, got subdomain.User) {
				require.Equal(t, 5, got.Device)
			},
		},
		{
			name: "битая дата ExpireAt -> ошибка парсинга",
			repo: &fakeUserRepository{
				getByUsernameFunc: func(_ context.Context, _ string) (subdomain.UserResponse, error) {
					return subdomain.UserResponse{Username: "people1", ExpireAt: "not-a-date"}, nil
				},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			uc := NewUserUseCase(tt.repo, tt.defaultDeviceLimit, zap.NewNop())
			got, created, err := uc.GetOrCreateSub(
				context.Background(), "vlad", "vlad_tg", 30, 0,
			)

			if tt.wantErr {
				require.Error(t, err)
				if tt.wantErrSubstr != "" {
					require.ErrorContains(t, err, tt.wantErrSubstr)
				}

				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantCreated, created)
			tt.check(t, got)
		})
	}
}

//nolint:funlen
func TestUserUseCase_GetURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name               string
		repo               *fakeUserRepository
		defaultDeviceLimit int
		wantErr            bool
		wantErrSubstr      string
		want               subdomain.User
	}{
		{
			name: "успех",
			repo: &fakeUserRepository{
				getByUsernameFunc: func(_ context.Context, _ string) (subdomain.UserResponse, error) {
					return subdomain.UserResponse{
						Username:        "vlad",
						UUID:            "uuid-123",
						HWIDDeviceLimit: 3,
						SubscriptionURL: "https://sub.example.com/vlad",
					}, nil
				},
			},
			want: subdomain.User{
				Name:   "vlad",
				UUID:   "uuid-123",
				Device: 3,
				URL:    "https://sub.example.com/vlad",
			},
		},
		{
			name: "панель вернула 0 устройств -> подставляем defaultDeviceLimit из env",
			repo: &fakeUserRepository{
				getByUsernameFunc: func(_ context.Context, _ string) (subdomain.UserResponse, error) {
					return subdomain.UserResponse{
						Username:        "vlad",
						HWIDDeviceLimit: 0,
						SubscriptionURL: "https://sub.example.com/vlad",
					}, nil
				},
			},
			defaultDeviceLimit: 3,
			want: subdomain.User{
				Name:   "vlad",
				Device: 3,
				URL:    "https://sub.example.com/vlad",
			},
		},
		{
			name: "панель вернула 0 устройств и env не задан -> остаётся 0",
			repo: &fakeUserRepository{
				getByUsernameFunc: func(_ context.Context, _ string) (subdomain.UserResponse, error) {
					return subdomain.UserResponse{
						Username:        "vlad",
						HWIDDeviceLimit: 0,
						SubscriptionURL: "https://sub.example.com/vlad",
					}, nil
				},
			},
			defaultDeviceLimit: 0,
			want: subdomain.User{
				Name:   "vlad",
				Device: 0,
				URL:    "https://sub.example.com/vlad",
			},
		},
		{
			name: "ошибка репозитория пробрасывается",
			repo: &fakeUserRepository{
				getByUsernameFunc: func(_ context.Context, _ string) (subdomain.UserResponse, error) {
					return subdomain.UserResponse{}, errors.New("timeout")
				},
			},
			wantErr:       true,
			wantErrSubstr: "timeout",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			uc := NewUserUseCase(tt.repo, tt.defaultDeviceLimit, zap.NewNop())
			got, err := uc.GetURL(context.Background(), "vlad")

			if tt.wantErr {
				require.Error(t, err)
				require.ErrorContains(t, err, tt.wantErrSubstr)

				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestDeviceCheck(t *testing.T) {
	t.Parallel()

	uc := NewUserUseCase(nil, 3, zap.NewNop())

	tests := []struct {
		name string
		got  int
		want int
	}{
		{name: "панель вернула 0 -> подставляем default из env", got: 0, want: 3},
		{name: "панель вернула лимит -> оставляем как есть", got: 2, want: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.Equal(t, tt.want, uc.deviceCheck(tt.got))
		})
	}

	t.Run("default из env тоже 0 -> возвращаем 0", func(t *testing.T) {
		t.Parallel()

		ucZero := NewUserUseCase(nil, 0, zap.NewNop())
		require.Equal(t, 0, ucZero.deviceCheck(0))
	})
}

func TestRemainingDays(t *testing.T) {
	t.Parallel()

	now := time.Now()

	tests := []struct {
		name     string
		expireAt string
		check    func(t *testing.T, got int)
	}{
		{
			name:     "будущая дата -> положительное число",
			expireAt: now.Add(3 * 24 * time.Hour).Format(time.RFC3339),

			check: func(t *testing.T, got int) {
				require.InDelta(t, 3, got, 1)
			},
		},
		{
			name:     "истекла -> отрицательное число",
			expireAt: now.Add(-3 * 24 * time.Hour).Format(time.RFC3339),
			check: func(t *testing.T, got int) {
				require.InDelta(t, -3, got, 1)
			},
		},
		{
			name:     "битая дата -> 0 без ошибки",
			expireAt: "не-дата",
			check: func(t *testing.T, got int) {
				require.Zero(t, got)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.check(t, remainingDays(tt.expireAt))
		})
	}
}
