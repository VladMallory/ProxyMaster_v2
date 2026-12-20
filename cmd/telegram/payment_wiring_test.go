package main

import (
	"testing"

	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	paymentdomain "github.com/VladMallory/ProxyMaster_v2/internal/payment/domain"
	subdomain "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/users/domain"
	"github.com/stretchr/testify/require"
)

func TestBuildTariffsSkipsEmptyDays(t *testing.T) {
	t.Parallel()

	cfg := config.Config{
		PricePerMonth:     300,
		InitialPriceDays1: 30,
		InitialPriceDays2: 0,
		InitialPriceDays3: 90,
		InitialPriceDays4: 180,
	}

	want := []paymentdomain.Tariff{
		{Term: subdomain.Days(30), PriceRub: 300},
		{Term: subdomain.Days(90), PriceRub: 900},
		{Term: subdomain.Days(180), PriceRub: 1800},
	}

	require.Equal(t, want, buildTariffs(cfg))
}
