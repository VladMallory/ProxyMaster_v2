package keyboard

import (
	"gopkg.in/telebot.v4"
)

type Keyboard struct{}

func New() *Keyboard {
	return &Keyboard{}
}

// DownloadApps клавиатура выбора платформы.
func (k *Keyboard) DownloadApps() *telebot.ReplyMarkup {
	menu := &telebot.ReplyMarkup{}

	btnIOS := menu.Data("🍎 iOS", "users_dl_ios")
	btnAndroid := menu.Data(
		"🤖 Android",
		"users_dl_android",
	)
	btnLinux := menu.Data("🐧 Linux", "users_dl_linux")
	btnWindows := menu.URL(
		"🪟 Windows",
		"https://github.com/Happ-proxy/happ-desktop/releases/latest/download/setup-Happ.x64.exe",
	)
	btnMacOS := menu.Data("💻 macOS", "users_dl_macos")
	btnRouter := menu.Data("📡 Роутер", "users_dl_router")
	btnBack := menu.Data("🏠 Главное меню", "users_back")

	menu.Inline(
		menu.Row(btnIOS, btnAndroid),
		menu.Row(btnLinux, btnWindows, btnMacOS),
		menu.Row(btnRouter),
		menu.Row(btnBack),
	)

	return menu
}

// IOS подменю выбора App Store.
func (k *Keyboard) IOS() *telebot.ReplyMarkup {
	menu := &telebot.ReplyMarkup{}

	btnRu := menu.Data(
		"🇷🇺 App Store Россия",
		"users_dl_ios_ru",
	)
	btnOther := menu.URL(
		"🌍 App Store другие регионы",
		"https://apps.apple.com/us/app/happ-proxy-utility/id6504287215",
	)
	btnBack := menu.Data("← Назад", "users_back_platforms")

	menu.Inline(
		menu.Row(btnRu),
		menu.Row(btnOther),
		menu.Row(btnBack),
	)

	return menu
}

// IOSRuGuide клавиатура под гайдом смены страны для российского App Store.
func (k *Keyboard) IOSRuGuide() *telebot.ReplyMarkup {
	menu := &telebot.ReplyMarkup{}

	btnBack := menu.Data("← Назад", "users_dl_ios")

	menu.Inline(
		menu.Row(btnBack),
	)

	return menu
}

func (k *Keyboard) Android() *telebot.ReplyMarkup {
	menu := &telebot.ReplyMarkup{}

	btnDirectDownload := menu.URL(
		"📦 Скачать напрямую",
		"https://github.com/Happ-proxy/happ-android/releases/latest/download/Happ.apk",
	)
	btnBack := menu.Data("← Назад", "users_back_platforms")

	menu.Inline(
		menu.Row(btnDirectDownload),
		menu.Row(btnBack),
	)

	return menu
}

func (k *Keyboard) Linux() *telebot.ReplyMarkup {
	menu := &telebot.ReplyMarkup{}

	btnDebian := menu.URL(
		"🍃 Ubuntu/Debian/Mint",
		"https://github.com/Happ-proxy/happ-desktop/releases/latest/download/Happ.linux.x64.deb",
	)
	btnFedora := menu.URL(
		"🧊 Fedora",
		"https://github.com/Happ-proxy/happ-desktop/releases/latest/download/Happ.linux.x64.rpm",
	)
	btnArch := menu.URL(
		"🌀 Arch",
		"https://github.com/Happ-proxy/happ-desktop/releases/latest/download/Happ.linux.x64.pkg.tar.zst",
	)

	btnBack := menu.Data("← Назад", "users_back_platforms")

	menu.Inline(
		menu.Row(btnDebian, btnFedora),
		menu.Row(btnArch),
		menu.Row(btnBack),
	)

	return menu
}

func (k *Keyboard) Macos() *telebot.ReplyMarkup {
	menu := &telebot.ReplyMarkup{}
	btnRu := menu.URL(
		"🇷🇺 App Store Россия",
		"https://apps.apple.com/ru/app/happ-proxy-utility-plus/id6788279553",
	)
	btnOther := menu.URL(
		"🌍 App Store другие регионы",
		"https://apps.apple.com/us/app/happ-proxy-utility/id6504287215",
	)
	btnDirectDownload := menu.URL(
		"📦 Скачать DMG",
		"https://github.com/Happ-proxy/happ-desktop/releases/latest/download/Happ.macOS.universal.dmg",
	)

	btnBack := menu.Data("← Назад", "users_back_platforms")

	menu.Inline(
		menu.Row(btnRu, btnOther),
		menu.Row(btnDirectDownload),
		menu.Row(btnBack),
	)

	return menu
}

func (k *Keyboard) Router() *telebot.ReplyMarkup {
	menu := k.Back()

	return menu
}

// Back одна кнопка возврата в главное меню.
func (k *Keyboard) Back() *telebot.ReplyMarkup {
	menu := &telebot.ReplyMarkup{}

	btnBack := menu.Data("🏠 Главное меню", "users_back")

	menu.Inline(
		menu.Row(btnBack),
	)

	return menu
}
