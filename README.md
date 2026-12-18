<p align="center">
  <img src="docs/baslik.svg" alt="levi-dpi: Discord ve engelli siteleri açar" width="100%">
</p>

<p align="center">
  Türkiye'de Discord gibi engelli sitelere ve uygulamalara girmek için yazdığım küçük bir araç.<br>
  Tek düğmeyle açılıp kapanıyor, hesap ya da ayar istemiyor.
</p>

<p align="center">
  <img src="docs/ozellikler.svg" alt="Tek düğme, VPN değil, hesap yok" width="100%">
</p>

## İndir

<p align="center">
  <a href="https://github.com/omeraydin00/levi-dpi/releases/latest/download/levi-dpi.apk"><img src="docs/indir-android.svg" alt="Android için indir" width="32%"></a>
  <a href="https://github.com/omeraydin00/levi-dpi/releases/latest/download/levi-dpi.exe"><img src="docs/indir-windows.svg" alt="Windows için indir" width="32%"></a>
  <a href="https://github.com/omeraydin00/levi-dpi/releases/latest/download/levi-dpi-mac.zip"><img src="docs/indir-mac.svg" alt="macOS için indir" width="32%"></a>
</p>

<p align="center">
  Bütün dosyalar <a href="https://github.com/omeraydin00/levi-dpi/releases/latest">sürümler sayfasında</a> da duruyor.
</p>

<p align="center">
  <img src="docs/ekran-telefon.webp" alt="Android'de kapalı ve açık durum" width="100%">
</p>

<p align="center">
  <img src="docs/ekran-mac.webp" alt="macOS'ta menü çubuğundan açılan panel" width="100%">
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
  <img src="docs/discord-kart.png" alt="levi-dpi içindeki Discord kartı" width="440">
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

Windows sürümünü henüz gerçek bir bilgisayarda deneyemedim. Tarayıcıda çalışmasını bekliyorum, Discord'un masaüstü uygulamasında çalışmayabilir. Denersen sonucu [buraya](https://github.com/omeraydin00/levi-dpi/issues) yazarsan sevinirim.

### macOS

<p align="center">
  <img src="docs/kurulum-mac.svg" alt="macOS kurulum adımları" width="100%">
</p>

1. [levi-dpi-mac.zip](https://github.com/omeraydin00/levi-dpi/releases/latest/download/levi-dpi-mac.zip) dosyasını indir, çift tıklayıp aç ve çıkan levi-dpi'yi Uygulamalar klasörüne sürükle.
2. Uygulamayı aç. "Apple doğrulayamadı" uyarısı çıkarsa Bitti de, sonra Sistem Ayarları > Gizlilik ve Güvenlik'te en alta inip Yine de Aç'a bas. Bu yalnızca ilk açılışta gerekiyor.
3. Menü çubuğunda levi-dpi ikonu belirir ve hemen çalışmaya başlar. İkona tıklayınca açılan panelden kapatıp açabilirsin.

Uyarının nedeni, uygulamayı Apple'a ücretli geliştirici hesabıyla onaylatmamış olmam.

## Sık sorulanlar

<details>
<summary><b>Güvenli mi?</b></summary>
<br>
Bütün kaynak kodu bu sayfada. Uygulamanın kendi sunucusu yok; hesap açtırmaz, veri toplamaz. Site adlarını çözmek için Cloudflare, Google ve Quad9'un herkese açık DNS hizmetlerini kullanır.
</details>

<details>
<summary><b>VPN'den farkı ne?</b></summary>
<br>
VPN bütün trafiğini başka bir ülkedeki sunucudan geçirir. levi-dpi'de trafiğin hiçbir yere uğramaz, bağlantı doğrudan siteye kurulur; değişen tek şey bağlantının ilk paketinin gönderiliş biçimi. O yüzden hız düşmez, konumun da değişmez.
</details>

<details>
<summary><b>İnternetim yavaşlar mı?</b></summary>
<br>
Hayır. Araya sunucu girmediği için hız aynı kalır. Engelli olmayan sitelere hiç dokunmaz.
</details>

<details>
<summary><b>Hangi sağlayıcılarda çalışıyor?</b></summary>
<br>
Ben Türk Telekom hattında denedim. Diğerlerinde tutan yöntemi kendisi arayıp bulur; açılmayan bir site olursa <a href="https://github.com/omeraydin00/levi-dpi/issues">yaz</a>.
</details>

<details>
<summary><b>Program kapanırsa internetim kesilir mi?</b></summary>
<br>
Hayır. Program kapanınca internetin eskisi gibi çalışmaya devam eder.
</details>

## Geliştiriciler için

Nasıl çalıştığı, komut satırı ve derleme adımları [teknik notlarda](docs/TEKNIK.md).

## Lisans

MIT
