# levi-dpi

Sağlayıcının SNI ve DNS üzerinden uyguladığı engelleri aşan küçük bir araç. Discord gibi engelli siteler ve uygulamalar için yazdım. VPN değil: trafik başka bir sunucuya gitmez, her bağlantı doğrudan hedefe açılır. Değişen tek şey, bağlantının ilk paketinin (TLS ClientHello) sağlayıcının tanıyamayacağı biçimde gönderilmesi ve adların sağlayıcının DNS'i yerine DoH ile çözülmesi.

Fikir [GoodbyeDPI](https://github.com/ValdikSS/GoodbyeDPI) ve [GoodbyeDPI-Turkey](https://github.com/cagritaskn/GoodbyeDPI-Turkey) ile aynı. Farkı, tek bir Go çekirdeğinin macOS, Windows, Android ve iOS'ta çalışması ve hangi yöntemin tutacağını kendisinin bulması.

## Nasıl çalışıyor

Her bağlantı önce olduğu gibi denenir. Sunucudan tek bayt gelmeden kesilirse (RST ya da zaman aşımı) aynı ClientHello sıradaki yöntemle yeniden gönderilir; uygulama bu denemeleri görmez. Tutan yöntem o site için hatırlanır, engelli olmayan sitelere hiç dokunulmaz.

| Yöntem | Ne yapar |
|---|---|
| `kayit` | ClientHello'yu sunucu adının ortasından iki TLS kaydına ayırır |
| `bol` | ClientHello'yu TCP'de ilk baytta ve adın ortasında böler |
| `kayit-bol` | İkisini birlikte uygular |
| `acil` | Adın ortasına TCP acil (OOB) baytı koyar |
| `ters` | Parçaları TTL=1 ile ters sırada ulaştırır |
| `kayit-ters` | Kayıt ayırma ve ters sıra birlikte |

Hangisinin senin hattında işe yaradığını görmek için:

```
levi-dpi test discord.com
```

Türk Telekom'da (Aralık 2026) `kayit` ve `acil` tutuyor, düz `bol` tutmuyor.

## Kullanım

### macOS ve Windows

Menü çubuğundaki (Windows'ta sistem tepsisindeki) uygulamayı aç; açık olduğu sürece çalışır. Arka planda `127.0.0.1:1923` üzerinde bir proxy başlatır ve sistemin otomatik proxy (PAC) ayarını ona çevirir. Kapatınca eski ayar geri gelir. Program beklenmedik biçimde kapansa da internet kesilmez, çünkü PAC proxy'ye ulaşamazsa doğrudan bağlanır.

Komut satırından:

```
levi-dpi              # proxy + sistem ayarı, Ctrl-C ile kapanır
levi-dpi proxy        # yalnızca proxy, sistem ayarına dokunmaz
levi-dpi kapat        # yarıda kalmış bir çalıştırmanın ayarını geri alır
levi-dpi -ag          # aynı Wi-Fi'daki cihazlara da açar
```

Sistem proxy ayarını okumayan bir uygulama varsa ona proxy'yi elle göster. Chromium tabanlı uygulamalarda `--proxy-server=http://127.0.0.1:1923` bayrağı yeterli.

### Android

`make android` ile çıkan `dist/levi-dpi.apk` dosyasını kur, uygulamayı aç, ortadaki düğmeye dokun.

Discord Türkiye'de Play Store'da olmadığı için uygulamada bir Discord kartı var: elle indirilen paket dosyasını (`.apkm`, `.xapk`, `.apks`) seçince telefona uyan parçaları kurar. Parçalar olduğu gibi kurulur; önce ana APK'nın imzası Discord'un `assetlinks.json`'da yayımladığı parmak iziyle karşılaştırılır, tutmuyorsa dosya reddedilir. Yerel bir VPN arayüzü kurar; hızlı ayarlar paneline kutucuk olarak da eklenebilir.

### iOS

Paket tüneli yetkisi yalnızca ücretli Apple Developer hesabında verildiği için uygulamanın kendi hesabınla derlenmesi gerekiyor (bkz. Derleme). Hesap yoksa geçici yol: bilgisayarda `levi-dpi -ag` çalıştır, telefonda Wi-Fi > Proxy'yi Yapılandır > Otomatik'e ekranda yazan adresi gir. Yalnızca aynı Wi-Fi'da çalışır.

## Durum

| Platform | Durum |
|---|---|
| macOS | Türk Telekom hattında denendi: tarayıcıda Discord'a giriş ve sesli sohbet çalışıyor |
| Android | Emülatörde (Android 15) ve bir Samsung telefonda denendi: Discord'a giriş ve uygulama içinden Discord kurulumu çalışıyor, sesli sohbet henüz denenmedi |
| Windows | Derleniyor, henüz gerçek makinede denenmedi |
| iOS | Kaynak yazıldı, henüz derlenmedi ve denenmedi |

Bilinen eksikler:

- Masaüstünde proxy kipi var, tünel kipi yok. Sistem proxy'sini yok sayan uygulamalar (Windows'taki Discord istemcisi böyle olabilir) kapsam dışında kalır.
- Telefonlarda QUIC (UDP 443) geri çevrilir ki uygulamalar TCP'ye dönsün; diğer UDP trafiği değiştirilmeden geçer.
- Yalnızca IPv6 veren mobil hatlarda iOS denenmedi.

## Derleme

Go 1.26+ gerekir.

```
make test       # birim testleri
make mac        # dist/levi-dpi ve dist/levi-dpi.app
make windows    # dist/levi-dpi-cli.exe ve dist/levi-dpi.exe
make android    # dist/levi-dpi.apk (Android SDK, NDK ve gomobile gerekir)
make ios-lib    # ios/Frameworks/Mobile.xcframework (tam Xcode gerekir)
```

iOS için `make ios-lib` sonrasında `ios/project.yml` içine takım kimliğini yaz, `cd ios && xcodegen` ile projeyi üret ve Xcode'da aç.

## Dizinler

- `core/` yöntemler, DoH çözücü, bağlantı motoru, HTTP/SOCKS5 proxy
- `tunnel/` TUN arayüzünden gelen paketleri motora veren katman (telefonlar için)
- `mobile/` Kotlin ve Swift'e açılan arayüz
- `desktop/`, `sysproxy/` masaüstünde proxy oturumu ve sistem ayarı
- `cmd/levi-dpi`, `cmd/levi-dpi-tray` komut satırı ve Windows tepsi uygulaması
- `mac/` macOS menü çubuğu uygulaması (Swift arayüz + Go çekirdeğine köprü)
- `android/`, `ios/` telefon uygulamaları

## Lisans

MIT
