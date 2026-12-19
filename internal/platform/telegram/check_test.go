package telegram

import (
	"fmt"
	"testing"

	"gopkg.in/telebot.v4"
)

type fakeCheckContext struct {
	telebot.Context
	from *telebot.User
	sent []string
}

func (c *fakeCheckContext) Sender() *telebot.User {
	return c.from
}

func (c *fakeCheckContext) Send(what any, opts ...any) error {
	text, ok := what.(string)
	if !ok || len(opts) != 0 {
		return fmt.Errorf("неожиданные аргументы Send: what=%T opts=%v", what, opts)
	}
	c.sent = append(c.sent, text)

	return nil
}

type checkCase struct {
	name     string
	adminIDs []int64
	from     *telebot.User
	want     string
}

func checkTestCases() []checkCase {
	cases := []checkCase{
		{
			name:     "админ из списка",
			adminIDs: []int64{10, 20, 30},
			from:     &telebot.User{ID: 20},
			want:     "Вы администратор (ID: 20)",
		},
		{
			name:     "последний админ из списка",
			adminIDs: []int64{10, 20, 30},
			from:     &telebot.User{ID: 30},
			want:     "Вы администратор (ID: 30)",
		},
		{
			name:     "чужой ID",
			adminIDs: []int64{10, 20, 30},
			from:     &telebot.User{ID: 40},
			want:     "Вы не администратор",
		},
		{
			name:     "пустой список админов",
			adminIDs: nil,
			from:     &telebot.User{ID: 10},
			want:     "Вы не администратор",
		},
		{
			name:     "повтор в списке админов не дублирует ответ",
			adminIDs: []int64{10, 10},
			from:     &telebot.User{ID: 10},
			want:     "Вы администратор (ID: 10)",
		},
		{
			name:     "нет отправителя",
			adminIDs: []int64{10},
			from:     nil,
			want:     "Вы не администратор",
		},
	}

	return cases
}

func TestCheckHandler(t *testing.T) {
	t.Parallel()

	for _, tc := range checkTestCases() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ctx := &fakeCheckContext{from: tc.from}
			handler := NewCheckCommand(tc.adminIDs)

			if err := handler.Handle(ctx); err != nil {
				t.Fatalf("неожиданная ошибка: %v", err)
			}
			if len(ctx.sent) != 1 || ctx.sent[0] != tc.want {
				t.Fatalf("ответы %q, ожидали один ответ %q", ctx.sent, tc.want)
			}
		})
	}
}
