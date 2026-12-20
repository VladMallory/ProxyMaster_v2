package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	"github.com/VladMallory/ProxyMaster_v2/internal/hostmanager"
	hostpostgres "github.com/VladMallory/ProxyMaster_v2/internal/hostmanager/adapter/outbound/postgres"
	hostremnawave "github.com/VladMallory/ProxyMaster_v2/internal/hostmanager/adapter/outbound/remnawave"
	platform "github.com/VladMallory/ProxyMaster_v2/internal/platform/postgres"
	platformremnawave "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
	zaplogger "github.com/VladMallory/ProxyMaster_v2/pkg/zap"
	"go.uber.org/zap"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg := config.LoadHostManager()
	logger := zaplogger.New(zaplogger.Config{LogLevel: cfg.LoggerLevel, Encoding: cfg.Encoding})

	startCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	db, err := platform.Open(startCtx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("открыть базу: %w", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			logger.Error("закрыть базу", zap.Error(err))
		}
	}()

	if err := platform.Migrate(startCtx, db); err != nil {
		return fmt.Errorf("миграции: %w", err)
	}

	client := platformremnawave.New(cfg.RemnawaveBaseURL, cfg.RemnawaveToken, logger)
	panel := hostremnawave.NewPanel(client, cfg.RemnawaveAPIKey)
	store := hostpostgres.NewStore(db)
	hostmanager.NewService(panel, store, logger).Run(ctx)

	return nil
}
