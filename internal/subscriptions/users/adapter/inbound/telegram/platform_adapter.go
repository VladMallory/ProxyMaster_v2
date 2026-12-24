package telegram

import (
	"context"

	platformtg "github.com/VladMallory/ProxyMaster_v2/internal/platform/telegram"
	userscase "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/users/service"
)

type PlatformUserAdapter struct {
	uc userscase.UserUseCase
}

func NewPlatformUserAdapter(uc userscase.UserUseCase) PlatformUserAdapter {
	return PlatformUserAdapter{uc: uc}
}

func (a PlatformUserAdapter) GetOrCreateSub(
	ctx context.Context,
	username string,
	telegramUsername string,
	trialDays int,
	trafficLimits int64,
) (platformtg.UserView, bool, error) {
	u, created, err := a.uc.GetOrCreateSub(
		ctx,
		username,
		telegramUsername,
		trialDays,
		trafficLimits,
	)
	if err != nil {
		return platformtg.UserView{}, false, err
	}

	return platformtg.UserView{
		Name:     u.Name,
		URL:      u.URL,
		Device:   u.Device,
		ExpireAt: u.ExpireAt,
	}, created, nil
}
