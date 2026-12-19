package telegram

import (
	"fmt"
	"slices"

	"gopkg.in/telebot.v4"
)

const CheckCommand = "/check"

type CheckHandler struct {
	adminIDs []int64
}

func NewCheckCommand(adminIDs []int64) *CheckHandler {
	return &CheckHandler{adminIDs: adminIDs}
}

func (c *CheckHandler) Handle(ctx telebot.Context) error {
	from := ctx.Sender()
	if from == nil {
		return ctx.Send("Вы не администратор")
	}

	if slices.Contains(c.adminIDs, from.ID) {
		return ctx.Send(fmt.Sprintf("Вы администратор (ID: %d)", from.ID))
	}

	return ctx.Send("Вы не администратор")
}
