package main

import (
	"context"
	"database/sql"
	"log"
	"time"

	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	telegramhandler "github.com/VladMallory/ProxyMaster_v2/internal/payment/adapter/inbound/telegram"
	"github.com/VladMallory/ProxyMaster_v2/internal/payment/adapter/outbound/fake"
	"github.com/VladMallory/ProxyMaster_v2/internal/payment/adapter/outbound/platega"
	paymentdomain "github.com/VladMallory/ProxyMaster_v2/internal/payment/domain"
	paymentsvc "github.com/VladMallory/ProxyMaster_v2/internal/payment/service"
	platformtg "github.com/VladMallory/ProxyMaster_v2/internal/platform/telegram"
	subdomain "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/users/domain"
	userscase "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/users/service"
)

// paymentServiceFactory собирает провайдера оплат по конфигу.
var paymentServiceFactory = func(
	_ context.Context,
	cfg config.Config,
	_ *sql.DB,
) paymentsvc.PaymentService {
	return newDefaultPaymentService(cfg)
}

func setupPayment(
	ctx context.Context,
	cfg config.Config,
	db *sql.DB,
	subs userscase.UserUseCase,
	notifier *telegramhandler.Notifier,
	autopayButton telegramhandler.AutopayButton, // deadcode yookassa: временная кнопка отключения автоплатежа.
) (*paymentsvc.Service, platformtg.MenuContributor) {
	paymentService := paymentServiceFactory(ctx, cfg, db)

	tariffs := buildTariffs(cfg)

	paySvc := paymentsvc.NewPayment(paymentService, notifier, tariffs)
	// deadcode yookassa: при удалении вернуть NewHandler(paySvc, notifier, subs, cfg.PrintPeriod).
	handler := telegramhandler.NewHandler(paySvc, notifier, subs, autopayButton, cfg.PrintPeriod)
	// end deadcode

	return paySvc, telegramhandler.NewPaymentContributor(handler)
}

// buildTariffs собирает тарифы из PRICE_PER_MONTH и сроков в днях.
// Цена пропорциональна сроку: 30 дней стоят ровно PRICE_PER_MONTH.
func buildTariffs(cfg config.Config) []paymentdomain.Tariff {
	if cfg.PricePerMonth <= 0 {
		log.Fatalf("PRICE_PER_MONTH должен быть больше нуля")
	}

	days := []int{
		cfg.InitialPriceDays1,
		cfg.InitialPriceDays2,
		cfg.InitialPriceDays3,
		cfg.InitialPriceDays4,
	}

	tariffs := make([]paymentdomain.Tariff, 0, len(days))

	for _, d := range days {
		if d <= 0 {
			continue
		}

		tariffs = append(tariffs, paymentdomain.Tariff{
			Term:     subdomain.Days(d),
			PriceRub: priceForDays(cfg.PricePerMonth, d),
		})
	}

	if len(tariffs) == 0 {
		log.Fatalf("не задан ни один INITIAL_PRICE_DAYS1..4")
	}

	return tariffs
}

// priceForDays цена за срок без скидки: месяц это 30 дней.
func priceForDays(pricePerMonth, days int) int {
	return (pricePerMonth*days + 15) / 30
}

func newDefaultPaymentService(cfg config.Config) paymentsvc.PaymentService {
	switch cfg.PaymentProvider {
	case "platega":
		return platega.NewClient(
			cfg.PlategaMerchantID,
			cfg.PlategaSecret,
			cfg.PlategaReturnURL,
			cfg.PlategaReturnURL,
		)
	case "fake":
		return fake.NewClient(5 * time.Second)
	default:
		log.Fatalf(
			"Неизвестный провайдер %q: нужен platega или fake в .env",
			cfg.PaymentProvider,
		)
	}

	return nil
}
