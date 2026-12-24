package referraltelegram

import (
	"context"
	"fmt"
	"html"
	"net/url"
	"strconv"
	"strings"

	"github.com/VladMallory/ProxyMaster_v2/internal/referral"
	"gopkg.in/telebot.v4"
)

type useCase interface {
	ThresholdLabel() string
	InviteeDays() int
	InviterDays() int
	List(ctx context.Context, inviterID int64, limit int) ([]referral.InviteeView, error)
	Stats(ctx context.Context, inviterID int64) (referral.Stats, error)
}

// Handler экран «Пригласить друга» и список приглашённых.
type Handler struct {
	bot     *telebot.Bot
	useCase useCase
}

func NewHandler(bot *telebot.Bot, useCase useCase) *Handler {
	return &Handler{bot: bot, useCase: useCase}
}

func (h *Handler) handleMenu(c telebot.Context) error {
	if err := c.Respond(); err != nil {
		return err
	}

	link := h.inviteLink(c.Sender().ID)
	if link == "" {
		return c.Edit("Не удалось получить ссылку, попробуйте позже.", backMenu())
	}

	menu := &telebot.ReplyMarkup{}
	btnShare := menu.URL("📤 Поделиться", shareURL(link, h.useCase.ThresholdLabel()))
	btnList := menu.Data("📋 Список приглашённых", "ref_list")
	btnBack := menu.Data("🏠 В главное меню", "users_back")

	menu.Inline(
		menu.Row(btnShare),
		menu.Row(btnList),
		menu.Row(btnBack),
	)

	text := inviteText(
		link,
		h.useCase.ThresholdLabel(),
		h.useCase.InviterDays(),
		h.useCase.InviteeDays(),
	)

	return c.Edit(text, menu, telebot.ModeHTML)
}

func inviteText(link, threshold string, inviterDays, inviteeDays int) string {
	return fmt.Sprintf(
		"🎁 Пригласите друга\n\nВаша ссылка:\n%s\n\n"+
			"Чтобы начислить бонусы, приглашённый должен намотать %s трафика.\n"+
			"Вам +%d дн. подписки, другу +%d дн.",
		html.EscapeString(link),
		html.EscapeString(threshold),
		inviterDays,
		inviteeDays,
	)
}

func (h *Handler) handleList(c telebot.Context) error {
	if err := c.Respond(); err != nil {
		return err
	}

	ctx := context.Background()
	inviterID := c.Sender().ID

	views, err := h.useCase.List(ctx, inviterID, 20)
	if err != nil {
		return c.Edit("Не удалось получить список приглашённых.", backMenu())
	}

	stats, err := h.useCase.Stats(ctx, inviterID)
	if err != nil {
		return c.Edit("Не удалось получить список приглашённых.", backMenu())
	}

	menu := &telebot.ReplyMarkup{}
	btnBack := menu.Data("⬅️ Назад", "ref_menu")
	btnHome := menu.Data("🏠 В главное меню", "users_back")
	menu.Inline(menu.Row(btnBack, btnHome))

	return c.Edit(inviteesText(views, stats), menu, telebot.ModeHTML)
}

func (h *Handler) inviteLink(userID int64) string {
	if h.bot == nil || h.bot.Me == nil || h.bot.Me.Username == "" {
		return ""
	}

	return fmt.Sprintf("https://t.me/%s?start=ref_%d", h.bot.Me.Username, userID)
}

func shareURL(link, threshold string) string {
	_ = threshold

	return "https://t.me/share/url?url=" + url.QueryEscape(link)
}

func backMenu() *telebot.ReplyMarkup {
	menu := &telebot.ReplyMarkup{}
	btnBack := menu.Data("🏠 В главное меню", "users_back")
	menu.Inline(menu.Row(btnBack))

	return menu
}

func inviteesText(views []referral.InviteeView, stats referral.Stats) string {
	var text strings.Builder

	fmt.Fprintf(
		&text,
		"👥 Приглашено: %d\n✅ Активировано: %d\n🎁 Начислено: %d дн.",
		stats.Total,
		stats.Activated,
		stats.Days,
	)

	if len(views) == 0 {
		text.WriteString("\n\nПока никого не пригласили.")

		return text.String()
	}

	text.WriteString("\n\n")

	for _, view := range views {
		name := view.Name
		if name == "" {
			name = "ID " + strconv.FormatInt(view.InviteeID, 10)
		}
		if view.Username != "" {
			name += " (@" + view.Username + ")"
		}

		fmt.Fprintf(
			&text,
			"%s — %s\n",
			html.EscapeString(name),
			inviteeStatus(view),
		)
	}

	return strings.TrimRight(text.String(), "\n")
}

func inviteeStatus(view referral.InviteeView) string {
	switch view.Status {
	case referral.StatusPending:
		return "⏳ ждём трафик"
	case referral.StatusActivated:
		switch view.RewardStatus {
		case referral.RewardApplied:
			return "✅ бонус начислен"
		case referral.RewardPending:
			return "⏳ начисляем бонус"
		case referral.RewardFailed:
			return "⚠️ ошибка начисления"
		default:
			return "✅ активирован"
		}
	case referral.StatusExpired:
		return "⌛ не активировался"
	default:
		return "—"
	}
}
