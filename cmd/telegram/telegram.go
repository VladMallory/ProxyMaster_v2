package main

import (
	"github.com/VladMallory/ProxyMaster_v2/internal/autoconnect"
	autoconnecttg "github.com/VladMallory/ProxyMaster_v2/internal/autoconnect/adapter/inbound/telegram"
	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	"github.com/VladMallory/ProxyMaster_v2/internal/distribution"
	disttg "github.com/VladMallory/ProxyMaster_v2/internal/distribution/adapter/inbound/telegram"
	distremnawave "github.com/VladMallory/ProxyMaster_v2/internal/distribution/adapter/outbound/remnawave"
	disttelegram "github.com/VladMallory/ProxyMaster_v2/internal/distribution/adapter/outbound/telegram"
	platformremnawave "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
	platformtg "github.com/VladMallory/ProxyMaster_v2/internal/platform/telegram"
	telegramdevice "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/device/adapter/inbound/telegram"
	"go.uber.org/zap"
	"gopkg.in/telebot.v4"
)

// newDistribution сборка рассылки для пользователей remnawave.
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

func newRegistry(
	subContributor platformtg.MenuContributor,
	referralContributor platformtg.MenuContributor,
	autoConnect *autoconnect.Service,
	deviceHandler *telegramdevice.HandlerTelegram,
	payContributor platformtg.MenuContributor,
	autopayContributor platformtg.MenuContributor,
	support platformtg.MenuContributor,
) *platformtg.Registry {
	registry := &platformtg.Registry{}
	registry.Register(subContributor)
	registry.Register(referralContributor)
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
	referrals platformtg.ReferralRegistrar,
	distHandler *disttg.Handler,
) {
	startHandler := platformtg.NewStartHandler(
		bot,
		registry,
		userProvider,
		referrals,
		cfg.TrialDays,
		cfg.TrafficLimit,
	)
	platformtg.Setup(bot, registry, startHandler)
	bot.Handle(disttg.Command, distHandler.Handle)
	bot.Handle(platformtg.CheckCommand, platformtg.NewCheckCommand(cfg.TelegramAdminIDs).Handle)
	platformtg.SetupCommands(bot)
}
