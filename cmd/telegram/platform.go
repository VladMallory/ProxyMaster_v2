package main

import (
	"net/http"
	"time"

	"github.com/VladMallory/ProxyMaster_v2/internal/autoconnect"
	autoconnecthapp "github.com/VladMallory/ProxyMaster_v2/internal/autoconnect/adapter/inbound/http/happ"
	autoconnectincy "github.com/VladMallory/ProxyMaster_v2/internal/autoconnect/adapter/inbound/http/incy"
	autoconnectcrypto "github.com/VladMallory/ProxyMaster_v2/internal/autoconnect/adapter/outbound/happcrypto"
	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	"github.com/VladMallory/ProxyMaster_v2/internal/platform/httpserver"
	"gopkg.in/telebot.v4"
)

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
