# Teknik notlar

## Nasıl çalışıyor

Sağlayıcı engeli iki yerden uyguluyor: DNS'te ve bağlantının ilk paketinde (TLS ClientHello) yazan site adında. levi-dpi adları sağlayıcının DNS'i yerine DoH ile çözüyor, ilk paketi de sağlayıcının tanıyamayacağı biçimde gönderiyor. Fikir [GoodbyeDPI](https://github.com/ValdikSS/GoodbyeDPI) ve [GoodbyeDPI-Turkey](https://github.com/cagritaskn/GoodbyeDPI-Turkey) ile aynı. Farkı, tek bir Go çekirdeğinin macOS, Windows ve Android'de çalışması ve hangi yöntemin tutacağını kendisinin bulması.

Her bağlantı önce olduğu gibi denenir. Sunucudan tek bayt gelmeden kesilirse (RST ya da zaman aşımı) aynı ClientHello sıradaki yöntemle yeniden gönderilir; uygulama bu denemeleri görmez. Tutan yöntem o site için hatırlanır.

| Yöntem | Ne yapar |
|---|---|
| `kayit` | ClientHello'yu sunucu adının ortasından iki TLS kaydına ayırır |
| `bol` | ClientHello'yu TCP'de ilk baytta ve adın ortasında böler |
| `kayit-bol` | İkisini birlikte uygular |
| `acil` | Adın ortasına TCP acil (OOB) baytı koyar |
| `ters` | Parçaları TTL=1 ile ters sırada ulaştırır |
| `kayit-ters` | Kayıt ayırma ve ters sıra birlikte |

Türk Telekom'da (Aralık 2026) `kayit` ve `acil` tutuyor, düz `bol` tutmuyor. Kendi hattında hangisinin işe yaradığını görmek için:

```
levi-dpi test discord.com
```

Masaüstünde `127.0.0.1:1923` üzerinde bir proxy açılır ve sistemin otomatik proxy (PAC) ayarı ona çevrilir; kapatınca eski ayar geri gelir. Telefonda yerel bir VPN arayüzü kurulur, paketler telefonun içinde işlenir.

Windows'ta Discord istemcisi sistem proxy'sine uymadığı için yönetici izniyle bir de derin kip açılır (`divert/`). [WinDivert](https://github.com/basil00/WinDivert) ile sağlayıcının DNS yanıtları izlenir; engel sayfası dönen adlar DoH ile yeniden çözülür ve yanıtta yalnızca IPv4 adresleri bırakılır. Bu adreslere ya da bağlantısı RST ile kesilen adreslere giden 443 bağlantıları, WinDivert'in streamdump örneğindeki gibi yansıtılarak aynı motora verilir. Motorun kendi bağlantıları TTL 117 ile işaretlenir, filtreler onları yakalamaz. Diğer trafiğe dokunulmaz.

### Komut satırı

```
levi-dpi              # proxy + sistem ayarı, Ctrl-C ile kapanır
levi-dpi proxy        # yalnızca proxy, sistem ayarına dokunmaz
levi-dpi kapat        # yarıda kalmış bir çalıştırmanın ayarını geri alır
levi-dpi -ag          # aynı Wi-Fi'daki cihazlara da açar
```

Sistem proxy ayarını okumayan bir uygulama varsa ona proxy'yi elle göster. Chromium tabanlı uygulamalarda `--proxy-server=http://127.0.0.1:1923` bayrağı yeterli.

## Durum

| Platform | Durum |
|---|---|
| macOS | Türk Telekom hattında denendi: tarayıcıda Discord'a giriş ve sesli sohbet çalışıyor |
| Android | Emülatörde (Android 15) ve bir Samsung telefonda denendi: Discord'a giriş ve uygulama içinden Discord kurulumu çalışıyor, sesli sohbet henüz denenmedi |
| Windows | Tepsi uygulaması gerçek bir bilgisayarda açıldı, Discord uygulaması için derin kip henüz denenmedi |

Bilinen eksikler:

- macOS'ta yalnızca proxy kipi var. Sistem proxy'sini yok sayan uygulamalar kapsam dışında kalır.
- Windows'ta derin kip yalnızca IPv4 bağlantılarını çeviriyor. Kaspersky ve ESET WinDivert sürücüsünü engelleyebilir.
- Telefonda QUIC (UDP 443) geri çevrilir ki uygulamalar TCP'ye dönsün; diğer UDP trafiği değiştirilmeden geçer.

## Derleme

Go 1.26+ gerekir.

```
make test       # birim testleri
make mac        # dist/levi-dpi ve dist/levi-dpi.app
make windows    # dist/levi-dpi-cli.exe ve dist/levi-dpi.exe
make android    # dist/levi-dpi.apk (Android SDK, NDK ve gomobile gerekir)
```

## Dizinler

- `core/` yöntemler, DoH çözücü, bağlantı motoru, HTTP/SOCKS5 proxy
- `tunnel/` TUN arayüzünden gelen paketleri motora veren katman (telefon için)
- `mobile/` Kotlin ve Swift'e açılan arayüz
- `desktop/`, `sysproxy/` masaüstünde proxy oturumu ve sistem ayarı
- `divert/` Windows derin kipi (WinDivert)
- `cmd/levi-dpi`, `cmd/levi-dpi-tray` komut satırı ve Windows tepsi uygulaması
- `mac/` macOS menü çubuğu uygulaması (Swift arayüz + Go çekirdeğine köprü)
- `android/` Android uygulaması
- `ios/` iPhone uygulaması için başlangıç, henüz bitmedi
