package telegram

import (
	"testing"

	platformtg "github.com/VladMallory/ProxyMaster_v2/internal/platform/telegram"
	userscase "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/users/service"
	"gopkg.in/telebot.v4"
)

func TestHandlersIOSRuRegistered(t *testing.T) {
	t.Parallel()

	contributor := NewSubscriptionContributor(NewHandler(userscase.UserUseCase{}, 0))

	if contributor.Handlers()["users_dl_ios_ru"] == nil {
		t.Fatal("обработчик users_dl_ios_ru не зарегистрирован")
	}
}

func TestRowsDownloadAndSupport(t *testing.T) {
	t.Parallel()

	contributor := NewSubscriptionContributor(nil)
	menu := &telebot.ReplyMarkup{}

	rows := contributor.Rows(menu, platformtg.MenuContent{SubURL: "https://sub.example.com/u"})

	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}

	if got := rows[0][0].Text; got != "📲 Скачать приложение" {
		t.Fatalf("download text = %q, want 📲 Скачать приложение", got)
	}
}
