package telegram

import "gopkg.in/telebot.v4"

const appStore = "Тыкните на кнопку App Store другие регионы, если ошибка, " +
	"то меняйте регион по гайду, нажав на кнопку App Store Россия. После смены " +
	"тыкните опять на кнопку App Store другие регионы, скачивание будет доступно"

const router = "Если ваш роутер на Keenetic OS или OpenWRT, то можно будет поставить " +
	"прям на роутер, но это не прям очень легко, нужно будет чуть-чуть повозиться"

const iosRuGuide = `📌 Инструкция по смене страны в AppStore:

Шаг 1. Перейдите в AppStore.
Шаг 2. Нажмите на Вашу аватарку.
Шаг 3. Далее нажмите на Ваше Имя (почту).
Шаг 4. Нажмите страна/регион.
Шаг 5. Спуститесь вниз и выберите страну.
Шаг 6. В открывшемся окне в способах оплаты поставьте "нет".
Шаг 7. Введите адрес и номер телефона той страны, на которую меняете.
Шаг 8. Нажмите ГОТОВО.

Страна аккаунта изменена 😊`

var iosRuGuideImages = []string{"1.jxl", "2.jxl"}

func (h *Handler) handleDownload(c telebot.Context) error {
	if err := c.Respond(); err != nil {
		return err
	}

	return c.Edit("Выберите платформу:", h.keys.DownloadApps(), telebot.ModeHTML)
}

func (h *Handler) handleIOS(c telebot.Context) error {
	if err := c.Respond(); err != nil {
		return err
	}

	return c.Edit(appStore, h.keys.IOS(), telebot.ModeHTML)
}

func (h *Handler) handleIOSRu(c telebot.Context) error {
	if err := c.Respond(); err != nil {
		return err
	}

	album, err := iosRuAlbum()
	if err != nil {
		return err
	}

	if err := c.SendAlbum(album); err != nil {
		return err
	}

	return c.Edit(iosRuGuide, h.keys.IOSRuGuide(), telebot.ModeHTML)
}

func iosRuAlbum() (telebot.Album, error) {
	album := make(telebot.Album, 0, len(iosRuGuideImages))
	for _, name := range iosRuGuideImages {
		path, err := assetPath(name)
		if err != nil {
			return nil, err
		}

		album = append(album, &telebot.Photo{File: telebot.FromDisk(path)})
	}

	return album, nil
}

func (h *Handler) handleAndroid(c telebot.Context) error {
	if err := c.Respond(); err != nil {
		return err
	}

	return c.Edit(
		"Happ удалил в российском google play, но можно скачать официальный APK от разработчков",
		h.keys.Android(),
		telebot.ModeHTML,
	)
}

func (h *Handler) handleLinux(c telebot.Context) error {
	if err := c.Respond(); err != nil {
		return err
	}

	return c.Edit("Выберите дистрибитив:", h.keys.Linux(), telebot.ModeHTML)
}

func (h *Handler) handleMacOS(c telebot.Context) error {
	if err := c.Respond(); err != nil {
		return err
	}

	return c.Edit("Выберите вариант установки", h.keys.Macos(), telebot.ModeHTML)
}

func (h *Handler) handleRouter(c telebot.Context) error {
	if err := c.Respond(); err != nil {
		return err
	}

	return c.Edit(router, h.keys.Router(), telebot.ModeHTML)
}

func (h *Handler) handleBackPlatforms(c telebot.Context) error {
	if err := c.Respond(); err != nil {
		return err
	}

	return c.Edit("Выберите платформу:", h.keys.DownloadApps(), telebot.ModeHTML)
}
