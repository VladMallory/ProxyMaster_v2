package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"time"

	"github.com/VladMallory/ProxyMaster_v2/internal/autoconnect"
	autoconnecthapp "github.com/VladMallory/ProxyMaster_v2/internal/autoconnect/adapter/inbound/http/happ"
	autoconnectincy "github.com/VladMallory/ProxyMaster_v2/internal/autoconnect/adapter/inbound/http/incy"
	autoconnectcrypto "github.com/VladMallory/ProxyMaster_v2/internal/autoconnect/adapter/outbound/happcrypto"
	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	"github.com/VladMallory/ProxyMaster_v2/internal/platform/httpserver"
	platform "github.com/VladMallory/ProxyMaster_v2/internal/platform/postgres"
	platformremnawave "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
	zaplogger "github.com/VladMallory/ProxyMaster_v2/pkg/zap"
	"go.uber.org/zap"
	"gopkg.in/telebot.v4"
)

func newLogger(cfg config.Config) *zap.Logger {
	return zaplogger.New(zaplogger.Config{LogLevel: cfg.LoggerLevel, Encoding: cfg.Encoding})
}

func openDB(ctx context.Context, cfg config.Config) (*sql.DB, error) {
	db, err := platform.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("открыть базу: %w", err)
	}

	if err = platform.Migrate(ctx, db); err != nil {
		_ = db.Close()

		return nil, fmt.Errorf("миграции: %w", err)
	}

	return db, nil
}

func newRemnawavePanel(cfg config.Config, logger *zap.Logger) *platformremnawave.Client {
	return platformremnawave.New(cfg.RemnawaveBaseURL, cfg.RemnawaveToken, logger)
}

// newWebServer порт для автоимпорта подписок.
func newWebServer(addr string, links *autoconnect.Service, providerName string) *http.Server {
	if addr == "" || !links.CheckEnabled() {
		return nil
	}

	happCrypto := autoconnectcrypto.NewClient("https://crypto.happ.su/api-v2.php")

	mux := http.NewServeMux()
	autoconnecthapp.NewHandler(links, happCrypto).Register(mux, "/happ")
	autoconnectincy.NewHandler(links, providerName).Register(mux, "/incy")

	return httpserver.New(addr, mux)
}

func newBot(cfg config.Config) (*telebot.Bot, error) {
	return telebot.NewBot(telebot.Settings{
		Token:  cfg.TelegramToken,
		Poller: &telebot.LongPoller{Timeout: 10 * time.Second},
	})
}
