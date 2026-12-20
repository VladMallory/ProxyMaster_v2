package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/VladMallory/ProxyMaster_v2/internal/autoconnect"
	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	telegramhandler "github.com/VladMallory/ProxyMaster_v2/internal/payment/adapter/inbound/telegram"
	platform "github.com/VladMallory/ProxyMaster_v2/internal/platform/postgres"
	platformremnawave "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
	telegramdevice "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/device/adapter/inbound/telegram"
	supportbtn "github.com/VladMallory/ProxyMaster_v2/internal/support/adapter/inbound/telegram"
	zaplogger "github.com/VladMallory/ProxyMaster_v2/pkg/zap"
	"gopkg.in/telebot.v4"
)

type app struct {
	bot     *telebot.Bot
	db      *sql.DB
	web     *http.Server
	workers []func(context.Context)
}

func newApp(cfg config.Config) (app, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	db, err := platform.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return app{}, fmt.Errorf("открыть базу: %w", err)
	}

	if err = platform.Migrate(ctx, db); err != nil {
		_ = db.Close()

		return app{}, fmt.Errorf("миграции: %w", err)
	}

	bot, err := newBot(cfg)
	if err != nil {
		_ = db.Close()

		return app{}, fmt.Errorf("создать бота: %w", err)
	}

	logger := zaplogger.New(zaplogger.Config{LogLevel: cfg.LoggerLevel, Encoding: cfg.Encoding})
	panel := platformremnawave.New(cfg.RemnawaveBaseURL, cfg.RemnawaveToken, logger)

	distHandler, sender := newDistribution(cfg, bot, panel, logger)
	notifier := telegramhandler.NewNotifier(bot)
	usersUseCase := newUsersUseCase(cfg, bot, panel, logger)
	devices := newDeviceService(cfg, db, panel, logger)

	// deadcode yookassa: временная кнопка отключения автоплатежа.
	autopayContributor, autopayButton := newAutopayButton(ctx, cfg, db)
	// end deadcode yookassa

	paySvc, payContributor := setupPayment(ctx, cfg, db, usersUseCase, notifier, autopayButton)
	subContributor, userProvider := setupSubscriptions(cfg, usersUseCase)
	deviceHandler := telegramdevice.NewHandlerTelegram(
		devices,
		paySvc,
		notifier,
		cfg.ExtraDevicePriceRub,
	)
	autoConnect := autoconnect.New(cfg.AutoConnectSub, cfg.LinkSecret)
	registry := newRegistry(
		subContributor,
		autoConnect,
		deviceHandler,
		payContributor,
		autopayContributor,
		supportbtn.NewSupportBtn(cfg.TelegramSupport),
	)
	setupTelegram(bot, cfg, registry, userProvider, distHandler)

	return app{
		bot:     bot,
		db:      db,
		web:     newWebServer(cfg.WebAddr, autoConnect, cfg.ProviderName),
		workers: newWorkers(cfg, db, panel, sender, devices, logger),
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

// runWorkers запускает воркеры и возвращает функцию остановки:
// она отменяет их контекст и ждёт завершения всех.
func runWorkers(ctx context.Context, workers []func(context.Context)) func() {
	workerCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})

	go func() {
		defer close(done)

		var wg sync.WaitGroup
		for _, worker := range workers {
			wg.Go(func() { worker(workerCtx) })
		}
		wg.Wait()
	}()

	return func() {
		cancel()
		<-done
	}
}
