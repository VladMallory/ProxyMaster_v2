package telegram

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	userscase "github.com/VladMallory/ProxyMaster_v2/internal/subscriptions/users/service"
	"gopkg.in/telebot.v4"
)

const wantIOSRuGuide = `📌 Инструкция по смене страны в AppStore:

Шаг 1. Перейдите в AppStore.
Шаг 2. Нажмите на Вашу аватарку.
Шаг 3. Далее нажмите на Ваше Имя (почту).
Шаг 4. Нажмите страна/регион.
Шаг 5. Спуститесь вниз и выберите страну.
Шаг 6. В открывшемся окне в способах оплаты поставьте "нет".
Шаг 7. Введите адрес и номер телефона той страны, на которую меняете.
Шаг 8. Нажмите ГОТОВО.

Страна аккаунта изменена 😊`

type fakeGuideContext struct {
	telebot.Context
	responded bool
	album     telebot.Album
	editText  string
	editOpts  []any
}

func (c *fakeGuideContext) Respond(_ ...*telebot.CallbackResponse) error {
	c.responded = true

	return nil
}

func (c *fakeGuideContext) SendAlbum(a telebot.Album, _ ...any) error {
	c.album = a

	return nil
}

func (c *fakeGuideContext) Edit(what any, opts ...any) error {
	text, ok := what.(string)
	if !ok {
		return fmt.Errorf("Edit: неожиданный what %T", what)
	}

	c.editText = text
	c.editOpts = opts

	return nil
}

func TestHandleIOSRuSendsGuide(t *testing.T) {
	t.Parallel()

	ctx := &fakeGuideContext{}
	handler := NewHandler(userscase.UserUseCase{}, 0)

	if err := handler.handleIOSRu(ctx); err != nil {
		t.Fatalf("handleIOSRu: %v", err)
	}
	if !ctx.responded {
		t.Fatal("callback не подтверждён")
	}

	assertGuideAlbum(t, ctx.album)
	assertGuideMessage(t, ctx.editText, ctx.editOpts)
}

func assertGuideAlbum(t *testing.T, album telebot.Album) {
	t.Helper()

	if len(album) != 2 {
		t.Fatalf("в альбоме %d фото, ожидали 2", len(album))
	}

	for i, wantName := range []string{"1.jxl", "2.jxl"} {
		photo, ok := album[i].(*telebot.Photo)
		if !ok {
			t.Fatalf("элемент %d: тип %T, ожидали *telebot.Photo", i, album[i])
		}

		got := photo.FileLocal
		if filepath.Base(got) != wantName {
			t.Fatalf("фото %d: %q, ожидали %q", i, got, wantName)
		}
		if _, err := os.Stat(got); err != nil {
			t.Fatalf("фото %d не найдено на диске: %v", i, err)
		}
	}
}

func assertGuideMessage(t *testing.T, text string, opts []any) {
	t.Helper()

	if text != wantIOSRuGuide {
		t.Fatalf("текст гайда не совпал:\n%s", text)
	}

	if len(opts) != 2 {
		t.Fatalf("опций Edit %d, ожидали 2", len(opts))
	}
	if opts[1] != telebot.ModeHTML {
		t.Fatalf("режим разметки %v, ожидали ModeHTML", opts[1])
	}

	menu, ok := opts[0].(*telebot.ReplyMarkup)
	if !ok {
		t.Fatalf("клавиатура типа %T, ожидали *telebot.ReplyMarkup", opts[0])
	}
	if len(menu.InlineKeyboard) != 1 || len(menu.InlineKeyboard[0]) != 1 {
		t.Fatalf("клавиатура неожиданной формы: %+v", menu.InlineKeyboard)
	}
	if got := menu.InlineKeyboard[0][0].Unique; got != "users_dl_ios" {
		t.Fatalf("кнопка назад ведёт в %q, ожидали users_dl_ios", got)
	}
}
