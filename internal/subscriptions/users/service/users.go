package userscase

import (
	"context"
	"errors"
	"time"

	subdomain "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/users/domain"
	"go.uber.org/zap"
)

type UserRepository interface {
	GetByUsername(ctx context.Context, username string) (subdomain.UserResponse, error)
	GetByID(ctx context.Context, userID int) (subdomain.UserResponse, error)
	CreateUser(
		ctx context.Context,
		username string,
		telegramUsername string,
		days int,
		trafficLimit int64,
	) (subdomain.User, error)
	ExtendExpire(ctx context.Context, userID int, expireAt time.Time) error
}

type UserUseCase struct {
	repo               UserRepository
	defaultDeviceLimit int
	log                *zap.Logger
}

func NewUserUseCase(repo UserRepository, defaultDeface int, log *zap.Logger) UserUseCase {
	return UserUseCase{
		repo:               repo,
		defaultDeviceLimit: defaultDeface,
		log:                log,
	}
}

// deviceCheck если панель возвращает 0 device, то задаем значение из env
// чтобы пользователю не писать "у вас устройств 0".
func (u UserUseCase) deviceCheck(defaultDeviceLimit int) int {
	if defaultDeviceLimit == 0 {
		return u.defaultDeviceLimit
	}

	return defaultDeviceLimit
}

// GetOrCreateSub получает или создает подписку пользователя.
// created=true значит, что пользователь только что создан в панели.
func (u UserUseCase) GetOrCreateSub(
	ctx context.Context,
	username string,
	telegramUsername string,
	trialDays int,
	trafficLimit int64,
) (subdomain.User, bool, error) {
	resp, err := u.repo.GetByUsername(ctx, username)
	if errors.Is(err, subdomain.ErrNoFindUser) {
		createtUser, cerr := u.repo.CreateUser(
			ctx,
			username,
			telegramUsername,
			trialDays,
			trafficLimit,
		)
		if cerr != nil {
			return subdomain.User{}, false, cerr
		}

		resp.HWIDDeviceLimit = u.deviceCheck(resp.HWIDDeviceLimit)

		return createtUser, true, nil
	}
	if err != nil {
		return subdomain.User{}, false, err
	}

	expireAt, err := time.Parse(time.RFC3339, resp.ExpireAt)
	if err != nil {
		return subdomain.User{}, false, err
	}

	return subdomain.User{
		Name:     resp.Username,
		UUID:     resp.UUID,
		Device:   u.deviceCheck(resp.HWIDDeviceLimit),
		URL:      resp.SubscriptionURL,
		Days:     remainingDays(resp.ExpireAt),
		ExpireAt: expireAt,
	}, false, nil
}

// GetURL получает URL подписки пользователя.
func (u UserUseCase) GetURL(ctx context.Context, username string) (subdomain.User, error) {
	resp, err := u.repo.GetByUsername(ctx, username)
	if err != nil {
		return subdomain.User{}, err
	}

	return subdomain.User{
		Name:   resp.Username,
		UUID:   resp.UUID,
		Device: u.deviceCheck(resp.HWIDDeviceLimit),
		URL:    resp.SubscriptionURL,
	}, nil
}

// remainingDays считает сколько дней подписки осталось.
func remainingDays(expireAt string) int {
	t, err := time.Parse(time.RFC3339, expireAt)
	if err != nil {
		return 0
	}

	return int(time.Until(t).Hours() / 24)
}

// ExtendSubscription продление подписки для существующего пользователя.
func (u UserUseCase) ExtendSubscription(
	ctx context.Context,
	username string,
	term subdomain.Term,
) error {
	if username == "" {
		return subdomain.ErrNoFindUser
	}

	if !term.Valid() {
		return subdomain.ErrTermMust
	}

	resp, err := u.repo.GetByUsername(ctx, username)
	if err != nil {
		return err
	}

	current, err := time.Parse(time.RFC3339, resp.ExpireAt)
	if err != nil {
		return err
	}

	base := current
	if base.Before(time.Now()) {
		base = time.Now() // не даём остатку сгорать при просрочке
	}

	if err := u.repo.ExtendExpire(ctx, resp.ID, term.AddTo(base)); err != nil {
		return err
	}

	u.log.Info("продление произошло успешно", zap.String("username", username))

	return nil
}
