package deck

// Default returns a starter deck suited to the given GOOS.
func Default(goos string) *Deck {
	btn := func(icon, label, color string, a Action) *Button {
		return &Button{ID: NewID(), Icon: icon, Label: label, Color: color, Action: a}
	}
	media := func(k string) Action { return Action{Type: "media", Key: k} }
	hotkey := func(k string) Action { return Action{Type: "hotkey", Keys: k} }
	open := func(t string) Action { return Action{Type: "open", Target: t} }

	mod, shot := "ctrl", "win+shift+s"
	switch goos {
	case "darwin":
		mod, shot = "win", "win+shift+4" // "win" is the Command key on macOS
	case "linux":
		shot = "printscreen"
	}

	home := &Page{ID: "home", Name: "Ana sayfa", Buttons: []*Button{
		btn("⏯️", "Oynat / Duraklat", "#1f6feb", media("playpause")),
		btn("⏮️", "Önceki", "#2d333b", media("prev")),
		btn("⏭️", "Sonraki", "#2d333b", media("next")),
		btn("🔇", "Sessiz", "#9333ea", media("mute")),
		btn("🔉", "Ses −", "#2d333b", media("voldown")),
		btn("🔊", "Ses +", "#2d333b", media("volup")),
		btn("📋", "Kopyala", "#0e7490", hotkey(mod+"+c")),
		btn("📄", "Yapıştır", "#0e7490", hotkey(mod+"+v")),
		btn("🌐", "Tarayıcı", "#238636", open("https://www.google.com")),
		btn("📸", "Ekran görüntüsü", "#ca8a04", hotkey(shot)),
		btn("🔒", "Kilitle", "#dc2626", Action{Type: "lock"}),
		btn("📁", "Uygulamalar", "#4f46e5", Action{Type: "page", Page: "apps"}),
	}}

	apps := []*Button{btn("⬅️", "Geri", "#111827", Action{Type: "page", Page: "back"})}
	switch goos {
	case "windows":
		apps = append(apps,
			btn("🧮", "Hesap Makinesi", "#2d333b", open("calc")),
			btn("📝", "Not Defteri", "#2d333b", open("notepad")),
			btn("📂", "Dosya Gezgini", "#ca8a04", open("explorer")),
			btn("📊", "Görev Yöneticisi", "#2d333b", hotkey("ctrl+shift+esc")),
			btn("⚙️", "Ayarlar", "#2d333b", open("ms-settings:")),
			btn("🖥️", "Masaüstü", "#4f46e5", hotkey("win+d")),
			btn("🧩", "Makro örneği", "#db2777", Action{Type: "macro", Script: "tuş win+r\nbekle 400\nyaz notepad\ntuş enter\nbekle 1200\nyaz StreamDesk'ten merhaba! 👋"}),
		)
	case "darwin":
		apps = append(apps,
			btn("🧮", "Hesap Makinesi", "#2d333b", open("Calculator")),
			btn("📝", "TextEdit", "#2d333b", open("TextEdit")),
			btn("📂", "Finder", "#ca8a04", open("~")),
			btn("📊", "Etkinlik Monitörü", "#2d333b", open("Activity Monitor")),
			btn("⚙️", "Sistem Ayarları", "#2d333b", open("System Settings")),
		)
	default:
		apps = append(apps,
			btn("🧮", "Hesap Makinesi", "#2d333b", open("gnome-calculator")),
			btn("📂", "Ev klasörü", "#ca8a04", open("~")),
			btn("📊", "Sistem İzleyici", "#2d333b", open("gnome-system-monitor")),
		)
	}
	apps = append(apps, btn("👋", "Selam yaz", "#0e7490", Action{Type: "text", Text: "Merhaba! 👋"}))

	return &Deck{Rev: 1, Pages: []*Page{home, {ID: "apps", Name: "Uygulamalar", Buttons: apps}}}
}
