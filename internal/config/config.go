package config

import (
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net/url"
	"strconv"
	"strings"

	"github.com/caarlos0/env"
	"github.com/joho/godotenv"
)

// Config env проекта.
type Config struct {
	// === REMNAWAVE ===
	RemnaPanel string `env:"REMNA_PANEL,required"`

	RemnawaveBaseURL   string
	RemnawaveAPIKey    string
	RemnawaveToken     string `env:"REMNA_TOKEN,required"`
	RemnawaveSquadUUID string `env:"REMNA_SQUAD_UUID,required"`

	// === TELEGRAM ===
	TelegramToken    string `env:"TELEGRAM_TOKEN,required"`
	TelegramSupport  string `env:"TELEGRAM_SUPPORT,required"`
	TelegramAdminID  string `env:"TELEGRAM_ADMIN_ID"`
	TelegramAdminIDs []int64

	// === PAYMENT ===
	PaymentProvider string `env:"PAYMENT_PROVIDER,required"`
	// PLATEGA
	PlategaMerchantID string `env:"PLATEGA_MERCHANT_ID"`
	PlategaSecret     string `env:"PLATEGA_API_KEY"`
	PlategaReturnURL  string `env:"PLATEGA_RETURN_URL"`
	// YOOKASSA AUTOPAY
	YookassaAutopay   string `env:"YOOKASSA_AUTOPAY"    envDefault:"false"`
	YookassaShopID    string `env:"YOUKASSA_SHOP_ID"`
	YookassaSecretKey string `env:"YOUKASSA_SECRET_KEY"`
	YookassaReturnURL string `env:"YOUKASSA_RETURN_URL"`

	DatabaseURL string `env:"DATABASE_URL" envDefault:"postgres://app:change_me@localhost:5432/app?sslmode=disable"`

	// === SETTINGS ===
	PricePerMonth       int    `env:"PRICE_PER_MONTH"`
	InitialPriceDays1   int    `env:"INITIAL_PRICE_DAYS1"`
	InitialPriceDays2   int    `env:"INITIAL_PRICE_DAYS2"`
	InitialPriceDays3   int    `env:"INITIAL_PRICE_DAYS3"`
	InitialPriceDays4   int    `env:"INITIAL_PRICE_DAYS4"`
	DeviceLimit         int    `env:"DEVICE_LIMIT"`
	TrafficLimit        int64  `env:"TRAFFIC_LIMIT"`
	MaxDeviceLimit      int    `env:"MAX_DEVICE_LIMIT"    envDefault:"5"`
	ExtraDevicePriceRub int    `env:"EXTRA_DEVICE_PRICE"  envDefault:"50"`
	ResetTrafficPrice   string `env:"RESET_TRAFFIC_PRICE"`
	TrialDays           int    `env:"TRIAL_DAYS"          envDefault:"30"`
	// ReferralCheckMegabyte порог активации реферала: сколько мегабайт
	// должен намотать приглашённый, чтобы награды были начислены.
	//nolint:misspell // имя env задано пользователем
	ReferralCheckMegabyte int64 `env:"REFERAL_CHECK_MEGABYTE" envDefault:"1024"`
	// ReferralBonusInvitedDays сколько дней получает пригласивший.
	//nolint:misspell // имя env задано пользователем
	ReferralBonusInvitedDays int `env:"REFERAL_BONUS_INVITED" envDefault:"90"`
	// ReferralBonusGuestDays сколько дней получает приглашённый.
	//nolint:misspell // имя env задано пользователем
	ReferralBonusGuestDays int `env:"REFERAL_BONUS_GUEST" envDefault:"30"`
	// PrintPeriod как показывать срок в тарифах: days или months.
	PrintPeriod string `env:"PRINT_PERIOD" envDefault:"months"`

	ProviderName string `env:"PROVIDER_NAME"`

	// === AUTOCONNECT ===
	WebAddr        string `env:"WEB_ADDR"         envDefault:":8081"`
	AutoConnectSub string `env:"AUTO_CONNECT_SUB"`
	LinkSecret     string `env:"LINK_SECRET"`

	LoggerLevel string `env:"LOGGER_LEVEL" envDefault:"info"`
	Encoding    string `env:"ENCODING"     envDefault:"console"`
}

// HostManagerConfig env отдельного сервиса hostManager.
type HostManagerConfig struct {
	RemnaPanel       string `env:"REMNA_PANEL,required"`
	RemnawaveBaseURL string
	RemnawaveAPIKey  string
	RemnawaveToken   string `env:"REMNA_TOKEN,required"`

	DatabaseURL string `env:"DATABASE_URL" envDefault:"postgres://app:change_me@localhost:5432/app?sslmode=disable"`

	LoggerLevel string `env:"LOGGER_LEVEL" envDefault:"info"`
	Encoding    string `env:"ENCODING"     envDefault:"console"`
}

// DatabaseConfig env для служебных команд, которым нужна только база.
type DatabaseConfig struct {
	DatabaseURL string `env:"DATABASE_URL" envDefault:"postgres://app:change_me@localhost:5432/app?sslmode=disable"`
}

// LoadDatabaseURL загружает только адрес базы, чтобы миграции можно было
// запускать отдельно от бота, без остальных обязательных переменных.
func LoadDatabaseURL() string {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Fatalln(err)
	}

	var cfg DatabaseConfig
	if err := env.Parse(&cfg); err != nil {
		log.Fatalln(err)
	}

	return cfg.DatabaseURL
}

// LoadHostManager загружает только настройки, нужные сервису управления хостами.
func LoadHostManager() HostManagerConfig {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Fatalln(err)
	}

	var cfg HostManagerConfig
	if err := env.Parse(&cfg); err != nil {
		log.Fatalln(err)
	}

	baseURL, apiKey := parseRemna(cfg.RemnaPanel)

	cfg.RemnawaveBaseURL = baseURL
	cfg.RemnawaveAPIKey = apiKey

	return cfg
}

func Load() Config {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Fatalln(err)
	}

	var cfg Config
	if err := env.Parse(&cfg); err != nil {
		log.Fatalln(err)
	}

	// remnawave
	baseURL, apiKey := parseRemna(cfg.RemnaPanel)

	cfg.RemnawaveBaseURL = baseURL
	cfg.RemnawaveAPIKey = apiKey

	// admin telegram
	adminIDs, err := parseAdminIDs(cfg.TelegramAdminID)
	if err != nil {
		log.Fatalln(err)
	}

	cfg.TelegramAdminIDs = adminIDs

	return cfg
}

func parseRemna(raw string) (baseURL, secretToken string) {
	u, err := url.Parse(raw)
	if err != nil {
		log.Fatalln(err)
	}

	if u.Scheme == "" || u.Host == "" {
		log.Fatalln("Scheme и Host не указаны")
	}

	if u.RawQuery == "" {
		log.Fatalln("ссылка не указана")
	}

	base := url.URL{Scheme: u.Scheme, Host: u.Host}

	return base.String(), u.RawQuery
}

func parseAdminIDs(raw string) ([]int64, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}

	// разделяет строку по запятым
	parts := strings.Split(raw, ",")
	// каждая строка
	result := make([]int64, 0, len(parts))

	for _, part := range parts {
		part = strings.TrimSpace(part)

		if part == "" {
			continue
		}

		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("TELEGRAM_ADMIN_ID: неверный ID %q", part)
		}

		result = append(result, id)
	}

	return result, nil
}
