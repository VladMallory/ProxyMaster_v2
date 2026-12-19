// deadcode yookassa: тесты временной интеграции автоплатежа.
// Удалить вместе с autopay_wiring.go и internal/payment/autopay/.

package main

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	paymentsvc "github.com/VladMallory/ProxyMaster_v2/internal/payment/service"
)

type stubPaymentService struct {
	id string
}

func (s *stubPaymentService) CreateInvoice(
	context.Context,
	string,
	int,
) (string, string, error) {
	return s.id, "", nil
}

func (s *stubPaymentService) CheckStatus(context.Context, string) (bool, error) {
	return false, nil
}

func fallbackFunc(svc *stubPaymentService) func() paymentsvc.PaymentService {
	return func() paymentsvc.PaymentService { return svc }
}

func TestWithAutopay_DisabledReturnsFallback(t *testing.T) {
	t.Parallel()

	appCfg := config.Config{YookassaAutopay: "false"}
	fallback := &stubPaymentService{id: "fallback"}

	require.Same(
		t,
		fallback,
		withAutopay(context.Background(), appCfg, nil, fallbackFunc(fallback)),
	)
}

func TestWithAutopay_BrokenConfigReturnsFallback(t *testing.T) {
	t.Parallel()

	appCfg := config.Config{
		YookassaAutopay:   "true",
		DatabaseURL:       "",
		YookassaShopID:    "shop",
		YookassaSecretKey: "secret",
		RemnawaveBaseURL:  "https://panel.example",
		RemnawaveAPIKey:   "key=abc",
		RemnawaveToken:    "token",
		PricePerMonth:     100,
	}
	fallback := &stubPaymentService{id: "fallback"}

	require.Same(
		t,
		fallback,
		withAutopay(context.Background(), appCfg, nil, fallbackFunc(fallback)),
	)
}
