package telegram

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"gopkg.in/telebot.v4"
)

func TestReferralInviter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		payload string
		want    int64
	}{
		{name: "обычная ссылка", payload: "ref_123456", want: 123456},
		{name: "пустой payload", payload: "", want: 0},
		{name: "чужой префикс", payload: "promo_123", want: 0},
		{name: "голый id без префикса", payload: "123456", want: 0},
		{name: "нет id", payload: "ref_", want: 0},
		{name: "не число", payload: "ref_abc", want: 0},
		{name: "ноль", payload: "ref_0", want: 0},
		{name: "отрицательный", payload: "ref_-5", want: 0},
		{name: "переполнение int64", payload: "ref_9223372036854775808", want: 0},
		{name: "с мусором после id", payload: "ref_12abc", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			msg := &telebot.Message{Payload: tt.payload}
			require.Equal(t, tt.want, referralInviter(msg))
		})
	}

	t.Run("nil сообщение", func(t *testing.T) {
		t.Parallel()
		require.Equal(t, int64(0), referralInviter(nil))
	})
}

func TestDisplayName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		user *telebot.User
		want string
	}{
		{
			name: "имя и фамилия",
			user: &telebot.User{FirstName: "Иван", LastName: "Петров"},
			want: "Иван Петров",
		},
		{
			name: "только имя",
			user: &telebot.User{FirstName: "Иван"},
			want: "Иван",
		},
		{
			name: "пустое имя — берём username",
			user: &telebot.User{Username: "friend"},
			want: "friend",
		},
		{
			name: "совсем пусто",
			user: &telebot.User{},
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tt.want, displayName(tt.user))
		})
	}
}

type registrarCall struct {
	inviteeID    int64
	inviterID    int64
	username     string
	name         string
	registeredAt time.Time
}

type fakeRegistrar struct {
	calls []registrarCall
	err   error
}

func (f *fakeRegistrar) RegisterInvite(
	_ context.Context,
	inviteeID, inviterID int64,
	inviteeUsername, inviteeName string,
	registeredAt time.Time,
) error {
	f.calls = append(f.calls, registrarCall{
		inviteeID:    inviteeID,
		inviterID:    inviterID,
		username:     inviteeUsername,
		name:         inviteeName,
		registeredAt: registeredAt,
	})

	return f.err
}

func TestAttachReferral(t *testing.T) {
	t.Parallel()

	startedAt := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	user := &telebot.User{
		ID:        200,
		Username:  "friend",
		FirstName: "Иван",
		LastName:  "Петров",
	}

	t.Run("новый пользователь с валидным пригласившим привязывается", func(t *testing.T) {
		t.Parallel()
		registrar := &fakeRegistrar{}
		h := NewStartHandler(nil, nil, nil, registrar, 0, 0)

		h.attachReferral(context.Background(), user, 100, startedAt)

		require.Equal(t, []registrarCall{{
			inviteeID:    200,
			inviterID:    100,
			username:     "friend",
			name:         "Иван Петров",
			registeredAt: startedAt,
		}}, registrar.calls)
	})

	t.Run("без пригласившего не привязываем", func(t *testing.T) {
		t.Parallel()
		registrar := &fakeRegistrar{}
		h := NewStartHandler(nil, nil, nil, registrar, 0, 0)

		h.attachReferral(context.Background(), user, 0, startedAt)

		require.Empty(t, registrar.calls)
	})

	t.Run("nil пользователь не паникует", func(t *testing.T) {
		t.Parallel()
		registrar := &fakeRegistrar{}
		h := NewStartHandler(nil, nil, nil, registrar, 0, 0)

		h.attachReferral(context.Background(), nil, 100, startedAt)

		require.Empty(t, registrar.calls)
	})

	t.Run("ошибка рефералки не роняет /start", func(t *testing.T) {
		t.Parallel()
		registrar := &fakeRegistrar{err: context.DeadlineExceeded}
		h := NewStartHandler(nil, nil, nil, registrar, 0, 0)

		require.NotPanics(t, func() {
			h.attachReferral(context.Background(), user, 100, startedAt)
		})
		require.Len(t, registrar.calls, 1)
	})
}
