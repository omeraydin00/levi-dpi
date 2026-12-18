<p align="center">
  <img src="docs/baslik.svg" alt="levi-dpi" width="100%">
</p>

Türkiye'de Discord gibi engelli sitelere ve uygulamalara girmek için yazdığım küçük bir araç. Tek düğmeyle açılıp kapanıyor, hesap ya da ayar istemiyor.

VPN değil. Trafiğin başka bir sunucuya gitmiyor, bağlantı doğrudan siteye kuruluyor; o yüzden hız düşmüyor.

## İndir

<p align="center">
  <a href="https://github.com/omeraydin00/levi-dpi/releases/latest/download/levi-dpi.apk"><img src="docs/indir-android.svg" alt="Android için indir" width="250"></a>
  &nbsp;
  <a href="https://github.com/omeraydin00/levi-dpi/releases/latest/download/levi-dpi.exe"><img src="docs/indir-windows.svg" alt="Windows için indir" width="250"></a>
  &nbsp;
  <a href="https://github.com/omeraydin00/levi-dpi/releases/latest/download/levi-dpi-mac.zip"><img src="docs/indir-mac.svg" alt="macOS için indir" width="250"></a>
</p>

iPhone için hazır uygulama yok, [aşağıda](#iphone) geçici bir yol var. Bütün dosyalar [sürümler sayfasında](https://github.com/omeraydin00/levi-dpi/releases/latest) da duruyor.

<p align="center">
  <img src="docs/android-kapali.png" alt="Android, kapalı" width="230">
  &nbsp;&nbsp;
  <img src="docs/android-acik.png" alt="Android, açık" width="230">
  &nbsp;&nbsp;
  <img src="docs/mac-panel.png" alt="macOS paneli" width="250">
</p>

## Kurulum

### Android

<p align="center">
  <img src="docs/kurulum-android.svg" alt="Android kurulum adımları" width="100%">
</p>

1. [levi-dpi.apk](https://github.com/omeraydin00/levi-dpi/releases/latest/download/levi-dpi.apk) dosyasını telefona indir ve indirilen dosyaya dokun.
2. Telefon "bu kaynaktan uygulama yüklenemez" derse Ayarlar'a girip izin ver, geri dön ve Yükle'ye bas. Play Protect "bilinmeyen geliştirici" diye sorarsa Yine de yükle de.
3. levi-dpi'yi aç, ortadaki düğmeye dokun. İlk seferde telefon bağlantı izni sorar, Tamam de.

Açıkken bildirim çubuğunda anahtar simgesi görünür. Kapatmak için aynı düğmeye bir daha dokun.

### Android'de Discord uygulaması

Discord Türkiye'de Play Store'dan indirilemiyor. levi-dpi bunu da hallediyor: kurulum dosyasını sen indiriyorsun, kurulumu uygulama yapıyor.

<p align="center">
  <img src="docs/discord-kart.png" alt="levi-dpi içindeki Discord kartı" width="420">
</p>

1. levi-dpi'de en alttaki Discord kartında **Önce indir**'e dokun. Açılan sayfadan Discord'un kurulum dosyasını indir. Birden fazla seçenek varsa kartta yazan işlemci türünü (çoğu telefonda arm64-v8a) seç.
2. levi-dpi'ye dön, **Sonra seç**'e dokun ve indirdiğin dosyayı göster. `.apkm`, `.xapk` ve `.apks` dosyaları olur.
3. Telefon kurulumu onaylamanı ister, Yükle de.

Dosya gerçekten Discord'un kendi imzasını taşımıyorsa levi-dpi kurmayı reddeder, yani başkasının kurcaladığı bir dosyayı yanlışlıkla kuramazsın.

### Windows

<p align="center">
  <img src="docs/kurulum-windows.svg" alt="Windows kurulum adımları" width="100%">
</p>

1. [levi-dpi.exe](https://github.com/omeraydin00/levi-dpi/releases/latest/download/levi-dpi.exe) dosyasını indir. Kurulum yok, dosyanın kendisi program.
2. Çift tıkla. "Windows kişisel bilgisayarınızı korudu" uyarısı çıkarsa Ek bilgi'ye, sonra Yine de çalıştır'a bas.
3. Saatin yanında levi-dpi ikonu belirir ve hemen çalışmaya başlar. Kapatmak için ikona sağ tıklayıp Çıkış de.

Windows sürümünü henüz gerçek bir bilgisayarda deneyemedim. Tarayıcıda çalışmasını bekliyorum; Discord'un masaüstü uygulaması sistem proxy ayarını okumuyorsa onda çalışmayabilir. Denersen sonucu [buraya](https://github.com/omeraydin00/levi-dpi/issues) yazarsan sevinirim.

### macOS

<p align="center">
  <img src="docs/kurulum-mac.svg" alt="macOS kurulum adımları" width="100%">
</p>

1. [levi-dpi-mac.zip](https://github.com/omeraydin00/levi-dpi/releases/latest/download/levi-dpi-mac.zip) dosyasını indir, çift tıklayıp aç ve çıkan levi-dpi'yi Uygulamalar klasörüne sürükle.
2. Uygulamayı aç. "Apple doğrulayamadı" uyarısı çıkarsa Bitti de, sonra Sistem Ayarları > Gizlilik ve Güvenlik'te en alta inip Yine de Aç'a bas. Bu yalnızca ilk açılışta gerekiyor.
3. Menü çubuğunda levi-dpi ikonu belirir ve hemen çalışmaya başlar. İkona tıklayınca açılan panelden kapatıp açabilirsin.

Uyarının nedeni, uygulamayı Apple'a ücretli geliştirici hesabıyla onaylatmamış olmam.

### iPhone

Apple bu tür uygulamalara yalnızca ücretli geliştirici hesabıyla izin verdiği için hazır bir iPhone uygulaması yok. Evde Mac'in ya da Windows bilgisayarın varsa şu yol var (henüz iPhone'da deneyemedim):

1. Bilgisayarda levi-dpi'yi aç ve "Aynı Wi-Fi'daki telefonlara da aç" seçeneğini işaretle. Altında bir adres belirir.
2. iPhone'da Ayarlar > Wi-Fi'da bağlı olduğun ağın yanındaki (i) simgesine dokun, en altta Proxy'yi Yapılandır > Otomatik'i seç ve o adresi yaz.

Yalnızca aynı Wi-Fi'dayken ve bilgisayar açıkken çalışır.

## Sık sorulanlar

**Güvenli mi?** Bütün kaynak kodu bu sayfada. Uygulamanın kendi sunucusu yok; hesap açtırmaz, veri toplamaz. Site adlarını çözmek için Cloudflare, Google ve Quad9'un herkese açık DNS hizmetlerini kullanır.

**İnternetim yavaşlar mı?** Hayır. Araya sunucu girmediği için hız aynı kalır. Engelli olmayan sitelere hiç dokunmaz.

**Hangi sağlayıcılarda çalışıyor?** Ben Türk Telekom hattında denedim. Diğerlerinde tutan yöntemi kendisi arayıp bulur; açılmayan bir site olursa [yaz](https://github.com/omeraydin00/levi-dpi/issues).

**Program kapanırsa internetim kesilir mi?** Hayır. Bilgisayarda proxy'ye ulaşılamazsa bağlantılar doğrudan kurulur.

## Nasıl çalışıyor

Sağlayıcı engeli iki yerden uyguluyor: DNS'te ve bağlantının ilk paketinde (TLS ClientHello) yazan site adında. levi-dpi adları sağlayıcının DNS'i yerine DoH ile çözüyor, ilk paketi de sağlayıcının tanıyamayacağı biçimde gönderiyor. Fikir [GoodbyeDPI](https://github.com/ValdikSS/GoodbyeDPI) ve [GoodbyeDPI-Turkey](https://github.com/cagritaskn/GoodbyeDPI-Turkey) ile aynı. Farkı, tek bir Go çekirdeğinin macOS, Windows, Android ve iOS'ta çalışması ve hangi yöntemin tutacağını kendisinin bulması.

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

iOS için `make ios-lib` sonrasında `ios/project.yml` içine takım kimliğini yaz, `cd ios && xcodegen` ile projeyi üret ve Xcode'da aç. Paket tüneli yetkisi yalnızca ücretli Apple Developer hesabında veriliyor.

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
