package main

import (
	"database/sql"

	"github.com/VladMallory/ProxyMaster_v2/internal/config"
	platformremnawave "github.com/VladMallory/ProxyMaster_v2/internal/platform/remnawave"
	"github.com/VladMallory/ProxyMaster_v2/internal/referral"
	referralpostgres "github.com/VladMallory/ProxyMaster_v2/internal/referral/adapter/outbound/postgres"
	referralremnawave "github.com/VladMallory/ProxyMaster_v2/internal/referral/adapter/outbound/remnawave"
	"go.uber.org/zap"
)

// newReferralService собирает рефералку.
// Postgres хранит привязки и награды,
// Remnawave срок подписки и трафик.
func newReferralService(
	cfg config.Config,
	db *sql.DB,
	panel *platformremnawave.Client,
	logger *zap.Logger,
) *referral.Service {
	repo := referralpostgres.NewRepository(db)
	panelClient := referralremnawave.NewPanel(panel, cfg.RemnawaveAPIKey)

	return referral.NewService(
		repo,
		panelClient,
		cfg.ReferralCheckMegabyte,
		cfg.ReferralBonusGuestDays,
		cfg.ReferralBonusInvitedDays,
		logger,
	)
}
