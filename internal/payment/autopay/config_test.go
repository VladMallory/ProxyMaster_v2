package autopay

import (
	"testing"

	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	"github.com/stretchr/testify/require"
)

func TestEnabled(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
		want  bool
	}{
		{name: "true", value: "true", want: true},
		{name: "в верхнем регистре", value: "TRUE", want: true},
		{name: "false", value: "false", want: false},
		{name: "пусто", value: "", want: false},
		{name: "другое значение", value: "yes", want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			appCfg := config.Config{YookassaAutopay: tt.value}
			require.Equal(t, tt.want, Enabled(appCfg))
		})
	}
}

func TestLoadConfig_Valid(t *testing.T) {
	t.Parallel()

	appCfg := config.Config{
		YookassaAutopay:   "true",
		DatabaseURL:       "postgres://db",
		YookassaShopID:    "shop",
		YookassaSecretKey: "secret",
		YookassaReturnURL: "https://return.example",
		RemnawaveBaseURL:  "https://panel.example",
		RemnawaveAPIKey:   "key=abc",
		RemnawaveToken:    "token",
		TelegramToken:     "tg-token",
		PricePerMonth:     100,
	}

	cfg, err := LoadConfig(appCfg)
	require.NoError(t, err)
	require.Equal(t, Config{
		Autopay:       true,
		DatabaseURL:   "postgres://db",
		ShopID:        "shop",
		SecretKey:     "secret",
		ReturnURL:     "https://return.example",
		PanelBaseURL:  "https://panel.example",
		PanelAPIKey:   "key=abc",
		PanelToken:    "token",
		TelegramToken: "tg-token",
		PricePerMonth: 100,
	}, cfg)
}

//nolint:paralleltest // таблица меняет копию конфига.
func TestLoadConfig_RejectsBadInput(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*config.Config)
	}{
		{
			name: "пустой DATABASE_URL",
			prepare: func(cfg *config.Config) {
				cfg.DatabaseURL = ""
			},
		},
		{
			name: "пустые ключи ЮKassa",
			prepare: func(cfg *config.Config) {
				cfg.YookassaShopID = ""
			},
		},
		{
			name: "пустой REMNA_TOKEN",
			prepare: func(cfg *config.Config) {
				cfg.RemnawaveToken = ""
			},
		},
		{
			name: "цена не положительная",
			prepare: func(cfg *config.Config) {
				cfg.PricePerMonth = 0
			},
		},
	}

	//nolint:paralleltest // таблица меняет копию конфига.
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			appCfg := validConfig()
			tt.prepare(&appCfg)

			_, err := LoadConfig(appCfg)
			require.Error(t, err)
		})
	}
}

func validConfig() config.Config {
	return config.Config{
		YookassaAutopay:   "true",
		DatabaseURL:       "postgres://db",
		YookassaShopID:    "shop",
		YookassaSecretKey: "secret",
		YookassaReturnURL: "https://return.example",
		RemnawaveBaseURL:  "https://panel.example",
		RemnawaveAPIKey:   "key=abc",
		RemnawaveToken:    "token",
		TelegramToken:     "tg-token",
		PricePerMonth:     100,
	}
}
