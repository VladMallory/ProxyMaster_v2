// deadcode yookassa: весь файл, временная интеграция автоплатежа через ЮKassa.
// Удаляется целиком вместе с internal/payment/autopay/.

package main

import (
	"context"
	"database/sql"
	"log"

	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	telegramhandler "github.com/VladMallory/ProxyMaster_v2/internal/payment/adapter/inbound/telegram"
	"github.com/VladMallory/ProxyMaster_v2/internal/payment/autopay"
	paymentsvc "github.com/VladMallory/ProxyMaster_v2/internal/payment/service"
)

func init() {
	paymentServiceFactory = func(
		_ context.Context,
		cfg config.Config,
		db *sql.DB,
	) paymentsvc.PaymentService {
		return withAutopay(cfg, db, func() paymentsvc.PaymentService {
			return newDefaultPaymentService(cfg)
		})
	}
}

func withAutopay(
	appCfg config.Config,
	db *sql.DB,
	fallback func() paymentsvc.PaymentService,
) paymentsvc.PaymentService {
	if !autopay.Enabled(appCfg) {
		return fallback()
	}

	cfg, err := autopay.LoadConfig(appCfg)
	if err != nil {
		log.Printf("автоплатёж выключен: %v", err)

		return fallback()
	}

	return autopay.NewRouter(cfg, db)
}

// newAutopayButton кнопка отключения автоплатежа для меню и экрана тарифов.
func newAutopayButton(
	appCfg config.Config,
	db *sql.DB,
) (*autopay.Contributor, telegramhandler.AutopayButton) {
	if !autopay.Enabled(appCfg) {
		return nil, nil
	}

	c := autopay.NewContributor(db)

	return c, c
}
