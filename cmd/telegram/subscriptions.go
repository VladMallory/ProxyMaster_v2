package main

import (
	"database/sql"

	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	telegramhandler "github.com/VladMallory/ProxyMaster_v2/internal/payment/adapter/inbound/telegram"
	paymentsvc "github.com/VladMallory/ProxyMaster_v2/internal/payment/service"
	platformremnawave "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
	platformtg "github.com/VladMallory/ProxyMaster_v2/internal/platform/telegram"
	"github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/device"
	telegramdevice "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/device/adapter/inbound/telegram"
	devicepostgres "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/device/adapter/outbound/postgres"
	deviceremnawave "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/device/adapter/outbound/remnawave"
	usertelegram "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/users/adapter/inbound/telegram"
	usersremnawave "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/users/adapter/outbound/remnawave"
	userscase "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/users/service"
	"go.uber.org/zap"
	"gopkg.in/telebot.v4"
)

func newUsersUseCase(
	cfg config.Config,
	bot *telebot.Bot,
	panel *platformremnawave.Client,
	logger *zap.Logger,
) userscase.UserUseCase {
	adminNotifier := usersremnawave.NewAdminNotifier(bot, cfg.TelegramAdminIDs)
	adapter := usersremnawave.NewRemnawaveClient(
		panel,
		cfg.RemnawaveAPIKey,
		cfg.RemnawaveSquadUUID,
		logger,
		adminNotifier,
	)

	return userscase.NewUserUseCase(adapter, cfg.DeviceLimit, logger)
}

func setupSubscriptions(
	cfg config.Config,
	usersUseCase userscase.UserUseCase,
) (platformtg.MenuContributor, platformtg.UserProvider) {
	handler := usertelegram.NewHandler(usersUseCase, cfg.TrialDays)
	contributor := usertelegram.NewSubscriptionContributor(handler)
	userProvider := usertelegram.NewPlatformUserAdapter(usersUseCase)

	return contributor, userProvider
}

func newDeviceService(
	cfg config.Config,
	db *sql.DB,
	panel *platformremnawave.Client,
	logger *zap.Logger,
) *device.Service {
	repo := devicepostgres.NewDeviceDB(db)
	panelClient := deviceremnawave.NewPanel(panel, cfg.RemnawaveAPIKey)

	return device.NewService(
		repo,
		panelClient,
		cfg.DeviceLimit,
		cfg.MaxDeviceLimit,
		logger,
	)
}

func newDeviceHandler(
	cfg config.Config,
	devices *device.Service,
	paySvc *paymentsvc.Service,
	notifier *telegramhandler.Notifier,
) *telegramdevice.HandlerTelegram {
	return telegramdevice.NewHandlerTelegram(
		devices,
		paySvc,
		notifier,
		cfg.ExtraDevicePriceRub,
	)
}
