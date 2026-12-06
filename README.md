# StreamDesk

Telefonunu bilgisayarın için dokunmatik bir kısayol paneline çevirir (Stream Deck benzeri). Telefonda butona basarsın, bilgisayarda kısayol tuşu, medya tuşu, uygulama açma, komut ya da makro çalışır.

**Kesit Cloud** ürünüdür. Bilgisayarda tek bir dosya çalışır; telefona uygulama kurmak gerekmez, telefonun tarayıcısı yeterlidir. İnternet ya da bulut kullanılmaz, her şey yerel ağda kalır.

## Özellikler

- **QR ile eşleştirme:** Bilgisayarda çıkan QR kodu telefonun kamerasıyla okutman yeterli. İstersen 6 haneli PIN'i elle de girebilirsin.
- **Eylemler:** kısayol tuşu, medya tuşları, Türkçe karakterli metin yazma, uygulama / dosya / klasör / web sitesi açma, komut çalıştırma, çok adımlı makro, sayfalar (klasör gibi), ekran kilitleme.
- **Düzenleme:** Telefondan ya da bilgisayarın tarayıcısından yapılır. Değişiklik bağlı tüm cihazlara anında yansır. Bilgisayarda kısayolu klavyeden basarak kaydedebilirsin.
- **Birden çok cihaz:** telefon, tablet, eski bir telefon… Her biri ayrı eşleşir, istediğini kaldırırsın.
- **Telefonda:** basınca titreşim, başarı/hata geri bildirimi, tam ekran, ekranı açık tutma, dikey/yatay için ayrı sütun sayısı.
- **Yedek:** Düzeni JSON olarak dışa/içe aktarabilirsin.

## Hızlı başlangıç (Windows)

1. `StreamDesk.exe`'yi indir ve çift tıkla.
   - "Windows kişisel bilgisayarınızı korudu" uyarısı çıkarsa **Ek bilgi → Yine de çalıştır**. Uyarı, dosya dijital olarak imzalanmadığı için çıkar.
2. Windows Güvenlik Duvarı sorarsa **Özel ağlar** için izin ver.
3. Açılan pencerede (ve ilk açılışta tarayıcıda) bir QR kod görünür. Telefonun kamerasıyla okut. Telefon ve bilgisayar **aynı Wi‑Fi ağında** olmalı.
4. Telefonda butonlara bas. ✎ ile düzenleme moduna geçersin. Boş hücredeki **+** yeni buton ekler.

Uygulama gibi kullanmak için:

- **Android:** Chrome menüsü → *Ana ekrana ekle*. Tam ekran için üstteki ⛶ düğmesine bas.
- **iPhone:** Safari → Paylaş → *Ana Ekrana Ekle*.

Siyah konsol penceresi açık kaldıkça StreamDesk çalışır. Pencereyi kapatınca durur. Exe'ye ikinci kez çift tıklarsan yeni bir kopya açılmaz, düzenleyici açılır.

## Eylem türleri

| Tür | Ne yapar | Örnek |
|---|---|---|
| Kısayol tuşu | Tuş kombinasyonuna basar | `ctrl+shift+m`, `alt+tab`, `win+d`, `f5` |
| Medya tuşu | Oynat/duraklat, sonraki, önceki, durdur, ses +/−, sessiz | — |
| Metin yaz | Metni yazar (Türkçe karakterler ve emoji dahil), istersen sonunda Enter'a basar | `Merhaba! 👋` |
| Aç | Uygulama, dosya, klasör, web sitesi ya da `ms-settings:` gibi adresleri açar | `notepad`, `C:\Oyunlar\oyun.exe`, `https://…`, `%USERPROFILE%\Downloads` |
| Komut | Komutu gizli pencerede çalıştırır, çıktısını ya da hatasını telefonda gösterir | `shutdown /s /t 0` |
| Sayfaya git | Başka bir sayfaya geçer, geri döner ya da ana sayfaya gider | — |
| Makro | Birden çok adımı sırayla yapar | aşağıya bak |
| Ekranı kilitle | Bilgisayarı kilitler | — |

Tehlikeli butonlarda (bilgisayarı kapatmak gibi) **Basınca onay iste** kutusunu işaretleyebilirsin.

### Makro söz dizimi

Her satıra bir komut yazılır. `#` ile başlayan satırlar açıklamadır.

```
tuş win+r
bekle 400
yaz notepad
tuş enter
bekle 1200
yaz StreamDesk'ten merhaba!
```

| Komut | İngilizcesi | Anlamı |
|---|---|---|
| `tuş ctrl+c` | `key` | Kısayol tuşuna basar |
| `yaz metin` | `type` | Metni yazar |
| `bekle 500` | `wait` | Milisaniye bekler (en fazla 60000) |
| `aç notepad` | `open` | Uygulama/dosya/site açar |
| `medya next` | `media` | `playpause`, `next`, `prev`, `stop`, `volup`, `voldown`, `mute` |
| `komut …` | `run` | Komut çalıştırır |
| `kilitle` | `lock` | Ekranı kilitler |

### Tuş adları

`ctrl`, `shift`, `alt`, `win` (macOS'ta Command), `a`–`z`, `0`–`9`, `f1`–`f24`, `enter`, `esc`, `tab`, `space`, `backspace`, `delete`, `insert`, `home`, `end`, `pageup`, `pagedown`, `up`, `down`, `left`, `right`, `printscreen`, `pause`, `capslock`, `numlock`, `scrolllock`, `menu`, `num0`–`num9`, `numadd`, `numsub`, `nummul`, `numdiv`, `numdec`, `minus`, `equal`, `plus`, `comma`, `period`, `slash`, `backslash`, `semicolon`, `quote`, `bracketleft`, `bracketright`, `backquote` ve `ş`, `ğ` gibi tek karakterler. `cmd`, `control`, `escape`, `return`, `del` gibi takma adlar da çalışır.

## Komut satırı seçenekleri

```
StreamDesk.exe -port 8765          # dinlenecek port (varsayılan 8765)
StreamDesk.exe -config yol.json    # ayar dosyası
StreamDesk.exe -no-browser         # açılışta tarayıcıyı açma
StreamDesk.exe -dry-run            # eylemleri uygulama, yalnızca ekrana yaz (deneme)
StreamDesk.exe -version
```

Ayarlar ve düzen şu dosyada tutulur:

- Windows: `%AppData%\StreamDesk\config.json`
- macOS: `~/Library/Application Support/StreamDesk/config.json`
- Linux: `~/.config/StreamDesk/config.json`

## Güvenlik

- Telefon yalnızca PIN ile (QR'ın içinde de PIN vardır) eşleşir. Her cihaz kendi gizli anahtarını alır. Ayar dosyasında anahtarın yalnızca özeti (SHA‑256) saklanır.
- 5 hatalı PIN denemesinden sonra PIN değişir ve eşleştirme 30 saniye durur.
- Bilgisayardaki **Ayarlar → Eşleşmiş cihazlar** listesinden bir cihazı kaldırdığında o cihaz anında bağlantıyı kaybeder. **Yeni PIN** ile eski QR kodu geçersiz olur.
- Bilgisayarın kendi tarayıcısı (localhost) PIN istemez. Başka sitelerin bu adrese istek atması engellenir (Host/Origin denetimi, DNS rebinding koruması).
- Bağlantı yerel ağda şifresiz HTTP'dir. Güvenmediğin ağlarda (kafe, okul) kullanma.

## Sorun giderme

- **Telefon bağlanmıyor:** Aynı Wi‑Fi'da mısın? Misafir ağları cihazları birbirinden yalıtır. Güvenlik duvarında *Özel ağ* izni var mı? Wi‑Fi'nin ağ profili "Ortak" ise "Özel" yap ya da güvenlik duvarında izin ver. VPN açıksa kapatmayı dene. Bilgisayarda birden çok ağ bağdaştırıcısı varsa **Ayarlar**'da listelenen diğer adresleri dene.
- **Bazı uygulamalarda tuşlar çalışmıyor:** Yönetici olarak çalışan uygulamalar (Görev Yöneticisi, bazı oyunlar ve başlatıcılar) normal programlardan gelen tuşları kabul etmez. StreamDesk'i *Yönetici olarak çalıştır*.
- **Ctrl+Alt+Del** Windows güvenliği gereği gönderilemez.
- **Ekran kararıyor:** Ayarlar → *Ekranı açık tut*. İşe yaramazsa telefonun ekran zaman aşımını uzat ya da Android'de *Şarj olurken uyanık kal*'ı aç.
- **Port kullanımda:** `StreamDesk.exe -port 8766` ile başka bir portta aç.

### USB ile bağlanma (Android, Wi‑Fi gerekmez)

Telefonda USB hata ayıklama açıkken bilgisayarda `adb reverse tcp:8765 tcp:8765` çalıştır, sonra telefonda `http://localhost:8765` adresini aç. Bu yol PIN istemez ve ekranı açık tutma özelliği kesin çalışır.

### macOS ve Linux

- **macOS:** *Sistem Ayarları → Gizlilik ve Güvenlik → Erişilebilirlik* altında StreamDesk'i çalıştıran uygulamaya (Terminal) izin ver. İndirdiğin dosya açılmazsa: `xattr -d com.apple.quarantine streamdesk-macos-arm64`.
- **Linux:** Tuşlar için `xdotool` (X11) ya da `wtype` (Wayland) kur. Medya için varsa `playerctl` ve `pactl` kullanılır.

## Kaynaktan derleme

Go 1.24 ya da üstü gerekir.

```
go test ./...
go build -o streamdesk .
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o StreamDesk.exe .
```

GitHub Actions (`.github/workflows/build.yml`) her push'ta testleri Linux, Windows ve macOS'ta çalıştırır. Windows, Linux ve macOS dosyalarını *Artifacts* olarak yükler.

### Yapı

```
main.go              başlatma, konsol QR'ı
internal/deck        düzen ve cihaz modeli, ayar dosyası
internal/actions     eylem çalıştırıcı, kısayol ve makro ayrıştırıcı
internal/input       işletim sistemine özel tuş/medya/aç/komut sürücüleri
internal/server      HTTP + WebSocket, eşleştirme ve güvenlik
web/                 telefon ve düzenleyici arayüzü (derleme adımı yok)
```

Yol haritası ve fikirler için: [docs/kesit-cloud-plan.md](docs/kesit-cloud-plan.md)
