package main

import (
	"context"
	"database/sql"

	"github.com/VladMallory/ProxyMaster_v2/internal/autoconnect"
	autoconnecttg "github.com/VladMallory/ProxyMaster_v2/internal/autoconnect/adapter/inbound/telegram"
	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	"github.com/VladMallory/ProxyMaster_v2/internal/distribution"
	disttg "github.com/VladMallory/ProxyMaster_v2/internal/distribution/adapter/inbound/telegram"
	distremnawave "github.com/VladMallory/ProxyMaster_v2/internal/distribution/adapter/outbound/remnawave"
	disttelegram "github.com/VladMallory/ProxyMaster_v2/internal/distribution/adapter/outbound/telegram"
	"github.com/VladMallory/ProxyMaster_v2/internal/nodemonitor"
	platformremnawave "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
	platformtg "github.com/VladMallory/ProxyMaster_v2/internal/platform/telegram"
	"github.com/VladMallory/ProxyMaster_v2/internal/subnotification"
	"github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/device"
	telegramdevice "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/device/adapter/inbound/telegram"
	devicepostgres "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/device/adapter/outbound/postgres"
	deviceremnawave "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/device/adapter/outbound/remnawave"
	"github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/users/adapter/inbound/telegram"
	usersremnawave "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/users/adapter/outbound/remnawave"
	userscase "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/users/service"
	"go.uber.org/zap"
	"gopkg.in/telebot.v4"
)

func newDistribution(
	cfg config.Config,
	bot *telebot.Bot,
	panel *platformremnawave.Client,
	logger *zap.Logger,
) (*disttg.Handler, *disttelegram.Sender) {
	recipients := distremnawave.NewUsers(panel, cfg.RemnawaveAPIKey, logger)
	sender := disttelegram.NewSender(bot)
	service := distribution.NewService(recipients, sender, logger)

	return disttg.NewHandler(service, sender, cfg.TelegramAdminIDs, logger), sender
}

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

	return userscase.NewUserUseCase(adapter, cfg.DeviceLimit)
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

func setupSubscriptions(
	cfg config.Config,
	usersUseCase userscase.UserUseCase,
) (platformtg.MenuContributor, platformtg.UserProvider) {
	handler := telegram.NewHandler(usersUseCase, cfg.TrialDays)
	contributor := telegram.NewSubscriptionContributor(handler)
	userProvider := telegram.NewPlatformUserAdapter(usersUseCase)

	return contributor, userProvider
}

func newRegistry(
	subContributor platformtg.MenuContributor,
	autoConnect *autoconnect.Service,
	deviceHandler *telegramdevice.HandlerTelegram,
	payContributor platformtg.MenuContributor,
	autopayContributor platformtg.MenuContributor,
	support platformtg.MenuContributor,
) *platformtg.Registry {
	registry := &platformtg.Registry{}
	registry.Register(subContributor)
	registry.Register(autoconnecttg.NewContributor(autoConnect))
	registry.Register(telegramdevice.NewContributor(deviceHandler))
	registry.Register(payContributor)

	// deadcode yookassa: регистрация временной кнопки отключения автоплатежа.
	if autopayContributor != nil {
		registry.Register(autopayContributor)
	}
	// end deadcode yookassa

	registry.Register(support)

	return registry
}

func setupTelegram(
	bot *telebot.Bot,
	cfg config.Config,
	registry *platformtg.Registry,
	userProvider platformtg.UserProvider,
	distHandler *disttg.Handler,
) {
	startHandler := platformtg.NewStartHandler(
		bot,
		registry,
		userProvider,
		cfg.TrialDays,
		cfg.TrafficLimit,
	)
	platformtg.Setup(bot, registry, startHandler)
	bot.Handle(disttg.Command, distHandler.Handle)
	bot.Handle(platformtg.CheckCommand, platformtg.NewCheckCommand(cfg.TelegramAdminIDs).Handle)
	platformtg.SetupCommands(bot)
}

func newWorkers(
	cfg config.Config,
	db *sql.DB,
	panel *platformremnawave.Client,
	sender *disttelegram.Sender,
	devices *device.Service,
	logger *zap.Logger,
) []func(context.Context) {
	return []func(context.Context){
		func(ctx context.Context) {
			devices.RunExpiryWorker(ctx, device.DefaultExpiryInterval)
		},
		func(ctx context.Context) {
			subnotification.Run(ctx, db, panel, cfg.RemnawaveAPIKey, sender)
		},
		func(ctx context.Context) {
			nodemonitor.Run(ctx, panel, cfg.RemnawaveAPIKey, sender, cfg.TelegramAdminIDs, logger)
		},
	}
}
