package remnawave

import (
	"context"

	"gopkg.in/telebot.v4"
)

type AdminNotifier struct {
	bot      *telebot.Bot
	adminIDs []int64
}

func NewAdminNotifier(bot *telebot.Bot, adminID []int64) *AdminNotifier {
	return &AdminNotifier{bot: bot, adminIDs: adminID}
}

func (n *AdminNotifier) Notify(ctx context.Context, err error, meta ErrorMeta) {
	_ = ctx

	if err == nil {
		return
	}

	text := "🚨 " + meta.Op + ": " + err.Error() + "\n username: " + meta.Username

	for _, adminID := range n.adminIDs {
		_, _ = n.bot.Send(&telebot.Chat{ID: adminID}, text)
	}
}
