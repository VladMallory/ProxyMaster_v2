package referraltelegram

import (
	"net/url"
	"testing"

	platformtg "github.com/VladMallory/ProxyMaster_v2/internal/platform/telegram"
	"github.com/VladMallory/ProxyMaster_v2/internal/referral"
	"github.com/stretchr/testify/require"
	"gopkg.in/telebot.v4"
)

func TestInviteLink(t *testing.T) {
	t.Parallel()

	t.Run("персональная ссылка с telegram id", func(t *testing.T) {
		t.Parallel()
		bot := &telebot.Bot{Me: &telebot.User{Username: "mybot"}}
		h := NewHandler(bot, nil)

		require.Equal(t, "https://t.me/mybot?start=ref_42", h.inviteLink(42))
	})

	t.Run("имя бота ещё не получено", func(t *testing.T) {
		t.Parallel()
		h := NewHandler(&telebot.Bot{}, nil)
		require.Empty(t, h.inviteLink(42))
	})

	t.Run("nil бот", func(t *testing.T) {
		t.Parallel()
		h := NewHandler(nil, nil)
		require.Empty(t, h.inviteLink(42))
	})
}

func TestInviteText(t *testing.T) {
	t.Parallel()

	got := inviteText("https://t.me/mybot?start=ref_42", "1 ГБ", 45, 15)

	require.Contains(t, got, "https://t.me/mybot?start=ref_42")
	require.Contains(t, got, "1 ГБ")
	require.Contains(t, got, "Вам — +45 дн. подписки, другу — +15 дн.")
}

func TestShareURL(t *testing.T) {
	t.Parallel()

	link := "https://t.me/mybot?start=ref_42"
	got := shareURL(link, "1 ГБ")

	parsed, err := url.Parse(got)
	require.NoError(t, err)
	require.Equal(t, "https", parsed.Scheme)
	require.Equal(t, "t.me", parsed.Host)
	require.Equal(t, "/share/url", parsed.Path)
	require.Equal(t, link, parsed.Query().Get("url"))
	require.Contains(t, parsed.Query().Get("text"), "1 ГБ")
}

//nolint:funlen
func TestInviteesText(t *testing.T) {
	t.Parallel()

	t.Run("пустой список показывает счётчики и заглушку", func(t *testing.T) {
		t.Parallel()
		got := inviteesText(nil, referral.Stats{})

		require.Contains(t, got, "👥 Приглашено: 0")
		require.Contains(t, got, "✅ Активировано: 0")
		require.Contains(t, got, "🎁 Начислено: 0 дн.")
		require.Contains(t, got, "Пока никого не пригласили.")
	})

	t.Run("статусы и экранирование имени", func(t *testing.T) {
		t.Parallel()

		views := []referral.InviteeView{
			{
				InviteeID: 1,
				Name:      "Анна",
				Username:  "anna",
				Status:    referral.StatusPending,
			},
			{
				InviteeID:    2,
				Name:         "Борис",
				Status:       referral.StatusActivated,
				RewardStatus: referral.RewardApplied,
			},
			{
				InviteeID:    3,
				Name:         "Вера",
				Status:       referral.StatusActivated,
				RewardStatus: referral.RewardPending,
			},
			{
				InviteeID:    4,
				Name:         "Глеб",
				Status:       referral.StatusActivated,
				RewardStatus: referral.RewardFailed,
			},
			{
				InviteeID: 5,
				Name:      "Дина",
				Status:    referral.StatusActivated,
			},
			{
				InviteeID: 6,
				Name:      "Егор",
				Status:    referral.StatusExpired,
			},
			{
				InviteeID: 7,
				Name:      "<b>Жора</b>",
				Status:    referral.StatusPending,
			},
			{
				InviteeID: 555,
				Status:    referral.StatusPending,
			},
		}

		got := inviteesText(views, referral.Stats{Total: 8, Activated: 4, Days: 180})

		require.Contains(t, got, "👥 Приглашено: 8")
		require.Contains(t, got, "✅ Активировано: 4")
		require.Contains(t, got, "🎁 Начислено: 180 дн.")
		require.Contains(t, got, "Анна (@anna) — ⏳ ждём трафик")
		require.Contains(t, got, "Борис — ✅ бонус начислен")
		require.Contains(t, got, "Вера — ⏳ начисляем бонус")
		require.Contains(t, got, "Глеб — ⚠️ ошибка начисления")
		require.Contains(t, got, "Дина — ✅ активирован")
		require.Contains(t, got, "Егор — ⌛ не активировался")
		require.Contains(t, got, "&lt;b&gt;Жора&lt;/b&gt; — ⏳ ждём трафик")
		require.Contains(t, got, "ID 555 — ⏳ ждём трафик")
		require.NotContains(t, got, "<b>Жора</b>")
	})
}

func TestContributorRows(t *testing.T) {
	t.Parallel()

	c := NewContributor(nil)
	menu := &telebot.ReplyMarkup{}

	got := c.Rows(menu, platformtg.MenuContent{})

	require.Len(t, got, 1)
	require.Len(t, got[0], 1)
	require.Equal(t, "🎁 Пригласить друга", got[0][0].Text)
	require.Equal(t, "ref_menu", got[0][0].Unique)
}

func TestContributorHandlers(t *testing.T) {
	t.Parallel()

	h := NewContributor(nil).Handlers()

	require.Len(t, h, 2)
	require.Contains(t, h, "ref_menu")
	require.Contains(t, h, "ref_list")
}
