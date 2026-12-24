package referraltelegram

import (
	platformtg "github.com/VladMallory/ProxyMaster_v2/internal/platform/telegram"
	"gopkg.in/telebot.v4"
)

// Contributor добавляет кнопку рефералки в главное меню.
type Contributor struct {
	handler *Handler
}

func NewContributor(handler *Handler) *Contributor {
	return &Contributor{handler: handler}
}

func (c *Contributor) Order() int { return 20 }

func (c *Contributor) Rows(
	menu *telebot.ReplyMarkup,
	_ platformtg.MenuContent,
) [][]telebot.Btn {
	btnInvite := menu.Data("🎁 Пригласить друга", "ref_menu")

	return [][]telebot.Btn{{btnInvite}}
}

func (c *Contributor) Handlers() map[string]telebot.HandlerFunc {
	return map[string]telebot.HandlerFunc{
		"ref_menu": c.handler.handleMenu,
		"ref_list": c.handler.handleList,
	}
}
