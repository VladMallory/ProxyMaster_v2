package main

import (
	"context"
	"database/sql"
	"sync"

	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	disttelegram "github.com/VladMallory/ProxyMaster_v2/internal/distribution/adapter/outbound/telegram"
	"github.com/VladMallory/ProxyMaster_v2/internal/nodemonitor"
	platformremnawave "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
	"github.com/VladMallory/ProxyMaster_v2/internal/referral"
	"github.com/VladMallory/ProxyMaster_v2/internal/subnotification"
	"github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/device"
	"go.uber.org/zap"
)

func newWorkers(
	cfg config.Config,
	db *sql.DB,
	panel *platformremnawave.Client,
	sender *disttelegram.Sender,
	devices *device.Service,
	referrals *referral.Service,
	logger *zap.Logger,
) []func(context.Context) {
	return []func(context.Context){
		func(ctx context.Context) {
			devices.RunExpiryWorker(ctx, device.DefaultExpiryInterval)
		},
		func(ctx context.Context) {
			referrals.RunWorker(ctx, referral.DefaultWorkerInterval)
		},
		func(ctx context.Context) {
			subnotification.Run(ctx, db, panel, cfg.RemnawaveAPIKey, sender)
		},
		func(ctx context.Context) {
			nodemonitor.Run(ctx, panel, cfg.RemnawaveAPIKey, sender, cfg.TelegramAdminIDs, logger)
		},
	}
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
