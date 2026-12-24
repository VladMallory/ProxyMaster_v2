package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/VladMallory/ProxyMaster_v2/internal/autoconnect"
	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	telegramhandler "github.com/VladMallory/ProxyMaster_v2/internal/payment/adapter/inbound/telegram"
	referraltelegram "github.com/VladMallory/ProxyMaster_v2/internal/referral/adapter/inbound/telegram"
	supportbtn "github.com/VladMallory/ProxyMaster_v2/internal/support/adapter/inbound/telegram"
	"gopkg.in/telebot.v4"
)

type app struct {
	bot     *telebot.Bot
	db      *sql.DB
	web     *http.Server
	workers []func(context.Context)
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	application, err := newApp(config.Load())
	if err != nil {
		log.Println("Запуск приложения: ", err)

		return err
	}

	defer func() {
		if err := application.db.Close(); err != nil {
			log.Println("закрытие базы: ", err)
		}
	}()

	application.run(ctx)

	return nil
}

func newApp(cfg config.Config) (app, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	db, err := openDB(ctx, cfg)
	if err != nil {
		return app{}, err
	}

	bot, err := newBot(cfg)
	if err != nil {
		_ = db.Close()

		return app{}, fmt.Errorf("создать бота: %w", err)
	}

	logger := newLogger(cfg)
	panel := newRemnawavePanel(cfg, logger)

	distHandler, sender := newDistribution(cfg, bot, panel, logger)
	notifier := telegramhandler.NewNotifier(bot)
	usersUseCase := newUsersUseCase(cfg, bot, panel, logger)
	devices := newDeviceService(cfg, db, panel, logger)
	referrals := newReferralService(cfg, db, panel, logger)
	referralContributor := referraltelegram.NewContributor(
		referraltelegram.NewHandler(bot, referrals),
	)

	// deadcode yookassa: временная кнопка отключения автоплатежа.
	autopayContributor, autopayButton := newAutopayButton(ctx, cfg, db)
	// end deadcode yookassa

	paySvc, payContributor := setupPayment(
		ctx, cfg, db, usersUseCase, notifier, autopayButton,
	)
	subContributor, userProvider := setupSubscriptions(cfg, usersUseCase)
	deviceHandler := newDeviceHandler(cfg, devices, paySvc, notifier)
	autoConnect := autoconnect.New(cfg.AutoConnectSub, cfg.LinkSecret)
	registry := newRegistry(
		subContributor,
		referralContributor,
		autoConnect,
		deviceHandler,
		payContributor,
		autopayContributor,
		supportbtn.NewSupportBtn(cfg.TelegramSupport),
	)
	setupTelegram(bot, cfg, registry, userProvider, referrals, distHandler)

	return app{
		bot:     bot,
		db:      db,
		web:     newWebServer(cfg.WebAddr, autoConnect, cfg.ProviderName),
		workers: newWorkers(cfg, db, panel, sender, devices, referrals, logger),
	}, nil
}

func (a app) run(ctx context.Context) {
	stopWorkers := runWorkers(ctx, a.workers)
	defer stopWorkers()

	go a.bot.Start()

	if a.web != nil {
		go func() {
			if err := a.web.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("web: %v", err)
			}
		}()
	}

	<-ctx.Done()

	if a.web != nil {
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		err := a.web.Shutdown(shutdownCtx)
		cancel()

		if err != nil {
			log.Printf("web shutdown: %v", err)
		}
	}

	a.bot.Stop()
}
