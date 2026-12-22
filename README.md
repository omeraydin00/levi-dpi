<p align="center">
  <img src="docs/baslik.svg" alt="levi-dpi: Discord'u ve engelli siteleri tek düğmeyle aç. Ücretsiz, VPN değil, hesap istemez." width="100%">
</p>

<p align="center">
  Türkiye'de Discord gibi engelli sitelere ve uygulamalara girmek için yazdığım küçük bir araç.
</p>

<p align="center">
  <a href="https://omeraydin00.github.io/levi-dpi/#android"><img src="docs/indir-android.svg" alt="Android için indir ve kur" width="32%"></a>
  <a href="https://omeraydin00.github.io/levi-dpi/#windows"><img src="docs/indir-windows.svg" alt="Windows için indir ve kur" width="32%"></a>
  <a href="https://omeraydin00.github.io/levi-dpi/#mac"><img src="docs/indir-mac.svg" alt="Mac için indir ve kur" width="32%"></a>
</p>

Hangisini indireceğinden emin değilsen [levi-dpi sitesi](https://omeraydin00.github.io/levi-dpi/) cihazını tanır, kurulum adımlarını da gösterir.

Mac sürümü geliştirici sertifikamla imzalı ve Apple'ın zararlı yazılım taramasından geçti (notarization); ilk açılışta Gizlilik ve Güvenlik ayarlarına girmek gerekmiyor.

## Neler yapıyor

<p align="center">
  <img src="docs/ozellikler.svg" alt="Tek düğme, VPN değil, hesap yok, yöntemini kendisi bulur, ayarlarını geri verir, güncel kalır" width="100%">
</p>

| | Mac | Windows | Android |
|---|:---:|:---:|:---:|
| Engelli siteleri açar | ✓ | ✓ | ✓ |
| Açılan siteleri gösterir | ✓ | sayısını | ✓ |
| Yeni sürümü haber verir | ✓ | ✓ | ✓ |
| Kendini uygulamanın içinden günceller | ✓ |  |  |
| Bilgisayar açılınca kendiliğinden başlar | ✓ | ✓ |  |
| Discord'un bilgisayardaki güncelleyicisini de açar |  | ✓ |  |
| Discord uygulamasını telefona kurar, imzasını kontrol eder |  |  | ✓ |
| Başka bir engel açma programı çalışıyorsa uyarır | ✓ | ✓ |  |
| Sonradan takılan ağ bağlantısını da ayarlar | ✓ |  |  |
| Eski programlardan kalmış bozuk proxy ve DNS ayarını düzeltir | ✓ |  |  |

## Engeli nasıl geçiyor

<p align="center">
  <img src="docs/nasil.svg" alt="levi-dpi kapalıyken discord.com yazan paket sağlayıcıda takılıyor, açıkken ikiye bölünüp Discord'a ulaşıyor" width="100%">
</p>

Sağlayıcı, bağlantının ilk paketinde yazan site adını okuyup bağlantıyı kesiyor. levi-dpi bu adı ortasından bölerek gönderiyor; engel adı tanıyamıyor, site ise parçaları birleştirip normal açılıyor. Her sağlayıcıda aynı yöntem tutmadığı için altı yöntemi sırayla deniyor ve tutanı hatırlıyor.

Ayrıntılar, komut satırı ve derleme adımları [teknik notlarda](docs/TEKNIK.md).

## Nasıl görünüyor

<p align="center">
  <img src="docs/ekran-telefon.webp" alt="Android'de kapalı ve açık durum" width="100%">
</p>

<p align="center">
  <img src="docs/ekran-mac.webp" alt="macOS'ta menü çubuğundan açılan panel" width="49%">
  <img src="docs/ekran-windows.webp" alt="Windows'ta saatin yanındaki ikon ve sağ tık menüsü" width="49%">
</p>

## In English

levi-dpi opens Discord, Roblox and other sites blocked in Turkey with one button. It is not a VPN: it splits the site name in the first packet so the provider's DPI filter can't read it. It runs on macOS, Windows and Android, and works out which method your provider lets through. The Mac build is signed and notarized. The idea comes from [GoodbyeDPI](https://github.com/ValdikSS/GoodbyeDPI). [Download](https://github.com/omeraydin00/levi-dpi/releases/latest); the app itself is in Turkish.

## Lisans

MIT. Windows sürümünün içindeki [WinDivert](https://github.com/basil00/WinDivert) sürücüsü kendi lisansıyla (LGPLv3) gelir.
