package telegram

import (
	"context"
	"html"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/VladMallory/ProxyMaster_v2/internal/platform/traceid"
	"gopkg.in/telebot.v4"
)

type UserProvider interface {
	GetOrCreateSub(
		ctx context.Context,
		username string,
		telegramUsername string,
		trialDays int,
		trafficLimit int64,
	) (UserView, bool, error)
}

// ReferralRegistrar записывает, кто привёл нового пользователя.
// registeredAt — момент до похода в панель, чтобы цель бонуса приглашённого
// не оказалась на миллисекунды позже его триала.
type ReferralRegistrar interface {
	RegisterInvite(
		ctx context.Context,
		inviteeID, inviterID int64,
		inviteeUsername, inviteeName string,
		registeredAt time.Time,
	) error
}

type UserView struct {
	Name     string
	URL      string
	Device   int
	ExpireAt time.Time
}

type StartHandler struct {
	bot          *telebot.Bot
	registry     *Registry
	users        UserProvider
	referrals    ReferralRegistrar
	trialDays    int
	trafficLimit int64
}

func NewStartHandler(
	bot *telebot.Bot,
	registry *Registry,
	users UserProvider,
	referrals ReferralRegistrar,
	trialDays int,
	trafficLimit int64,
) *StartHandler {
	return &StartHandler{
		bot:          bot,
		registry:     registry,
		users:        users,
		referrals:    referrals,
		trialDays:    trialDays,
		trafficLimit: trafficLimit,
	}
}

// HandleStart обработчик /start: получает подписку, рендерит шаблон, отдаёт меню из Registry.
func (h *StartHandler) HandleStart(c telebot.Context) error {
	ctx := traceid.New(context.Background())
	ctx = traceid.WithUsername(ctx, strconv.FormatInt(c.Sender().ID, 10))

	text, menu, err := h.buildStart(ctx, c, referralInviter(c.Message()))
	if err != nil {
		return c.Send(err.Error())
	}

	return c.Send(text, menu, telebot.ModeHTML)
}

// buildStart общая логика для HandleStart и HandleBack.
func (h *StartHandler) buildStart(
	ctx context.Context,
	c telebot.Context,
	inviterID int64,
) (string, *telebot.ReplyMarkup, error) {
	user := c.Sender()
	startedAt := time.Now()

	u, created, err := h.users.GetOrCreateSub(
		ctx,
		strconv.FormatInt(user.ID, 10),
		user.Username,
		h.trialDays,
		h.trafficLimit,
	)
	if err != nil {
		return "", nil, err
	}

	// Привязываем только тех, кого панель только что создала: старый
	// пользователь, кликнувший чужую ссылку, рефералом не становится.
	if created {
		h.attachReferral(ctx, user, inviterID, startedAt)
	}

	text, err := renderStart(startViewModel{
		Name:       html.EscapeString(user.FirstName),
		ExpireDate: formatExpireDate(u.ExpireAt),
		Device:     u.Device,
	})
	if err != nil {
		return "", nil, err
	}

	// собираем меню из всех вкладчиков URL динамический через MenuContent
	menu := h.registry.BuildStartMenu(MenuContent{SubURL: u.URL})

	return text, menu, nil
}

// HandleBack редактирует текущее сообщение обратно в главное меню.
func (h *StartHandler) HandleBack(c telebot.Context) error {
	if err := c.Respond(); err != nil {
		return err
	}

	text, menu, err := h.buildStart(context.Background(), c, 0)
	if err != nil {
		return err
	}

	return c.Edit(text, menu, telebot.ModeHTML)
}

// attachReferral привязывает нового пользователя к пригласившему. Ошибка
// рефералки не должна ломать /start: пользователь уже создан в панели.
func (h *StartHandler) attachReferral(
	ctx context.Context,
	user *telebot.User,
	inviterID int64,
	registeredAt time.Time,
) {
	if user == nil || inviterID <= 0 || h.referrals == nil {
		return
	}

	if err := h.referrals.RegisterInvite(
		ctx,
		user.ID,
		inviterID,
		user.Username,
		displayName(user),
		registeredAt,
	); err != nil {
		log.Printf("рефералка: привязать %d к %d: %v", user.ID, inviterID, err)
	}
}

func displayName(user *telebot.User) string {
	name := strings.TrimSpace(user.FirstName + " " + user.LastName)
	if name == "" {
		return user.Username
	}

	return name
}

const referralPrefix = "ref_"

// referralInviter достаёт telegram id пригласившего из payload /start.
// Пустой или битый payload значит «пришёл без ссылки».
func referralInviter(msg *telebot.Message) int64 {
	if msg == nil {
		return 0
	}

	raw, ok := strings.CutPrefix(msg.Payload, referralPrefix)
	if !ok {
		return 0
	}

	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return 0
	}

	return id
}

// RenderMainMenuForTimeout строит меню где нету telebot.Context.
// TODO: переделать под универсальное меню чтобы не дублировать.

// func (h *StartHandler) RenderMainMenuForTimeout(
// 	ctx context.Context,
// 	userID string,
// ) (string, *telebot.ReplyMarkup, error) {
// 	u, err := h.users.GetOrCreateSub(ctx, userID, h.trialDays)
// 	if err != nil {
// 		return "", nil, err
// 	}
//
// 	text, err := renderStart(startViewModel{
// 		Name:       html.EscapeString(u.Name),
// 		ExpireDate: formatExpireDate(u.ExpireAt),
// 		Device:     u.Device,
// 	})
// 	if err != nil {
// 		return "", nil, err
// 	}
//
// 	menu := h.registry.BuildStartMenu(MenuContent{SubURL: u.URL})
//
// 	return text, menu, nil
// }
