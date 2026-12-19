package autopay

import (
	"errors"
	"strings"

	"github.com/VladMallory/ProxyMaster_v2/internal/config"
)

type Config struct {
	Autopay       bool
	DatabaseURL   string
	ShopID        string
	SecretKey     string
	ReturnURL     string
	PanelBaseURL  string
	PanelAPIKey   string
	PanelToken    string
	TelegramToken string
	PricePerMonth int
}

func Enabled(appCfg config.Config) bool {
	return strings.EqualFold(appCfg.YookassaAutopay, "true")
}

func LoadConfig(appCfg config.Config) (Config, error) {
	cfg := Config{
		Autopay:       Enabled(appCfg),
		DatabaseURL:   appCfg.DatabaseURL,
		ShopID:        appCfg.YookassaShopID,
		SecretKey:     appCfg.YookassaSecretKey,
		ReturnURL:     appCfg.YookassaReturnURL,
		PanelBaseURL:  appCfg.RemnawaveBaseURL,
		PanelAPIKey:   appCfg.RemnawaveAPIKey,
		PanelToken:    appCfg.RemnawaveToken,
		TelegramToken: appCfg.TelegramToken,
		PricePerMonth: appCfg.PricePerMonth,
	}

	switch {
	case cfg.DatabaseURL == "":
		return Config{}, errors.New("DATABASE_URL пустой")
	case cfg.ShopID == "" || cfg.SecretKey == "":
		return Config{}, errors.New("YOUKASSA_SHOP_ID или YOUKASSA_SECRET_KEY пустые")
	case cfg.PanelToken == "":
		return Config{}, errors.New("REMNA_TOKEN пустой")
	case cfg.PricePerMonth <= 0:
		return Config{}, errors.New("PRICE_PER_MONTH должен быть больше нуля")
	}

	return cfg, nil
}
