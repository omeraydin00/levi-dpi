# Teknik notlar

## Nasıl çalışıyor

Sağlayıcı engeli iki yerden uyguluyor: DNS'te ve bağlantının ilk paketinde (TLS ClientHello) yazan site adında. levi-dpi adları sağlayıcının DNS'i yerine DoH ile çözüyor, ilk paketi de sağlayıcının tanıyamayacağı biçimde gönderiyor. Fikir [GoodbyeDPI](https://github.com/ValdikSS/GoodbyeDPI) ve [GoodbyeDPI-Turkey](https://github.com/cagritaskn/GoodbyeDPI-Turkey) ile aynı. Farkı, tek bir Go çekirdeğinin macOS, Windows ve Android'de çalışması ve hangi yöntemin tutacağını kendisinin bulması.

Her bağlantı önce olduğu gibi denenir. Sunucudan tek bayt gelmeden kesilirse (RST ya da zaman aşımı) aynı ClientHello sıradaki yöntemle yeniden gönderilir; uygulama bu denemeleri görmez. Tutan yöntem o site için hatırlanır. Engel bağlantıyı çoğu zaman sessizce yuttuğu için düz deneme 3 saniye bekletir; Türkiye'de engelli olduğu bilinen sitelerde (Discord, Roblox, Wattpad, Pastebin) düz bağlantı bu yüzden en sona bırakılır ve program açıldıktan sonraki ilk bağlantı beklemez.

DoH sunucuları (1.1.1.1, 8.8.8.8, 9.9.9.9) yanıt vermezse, ör. bunları engelleyen okul ya da iş yeri ağlarında, 1,5 saniye sonra sistemin DNS'i de sorulur ve ilk yanıt kullanılır. Sağlayıcının engel sayfası adresleri bu yanıttan atılır. DoH yanıtsız kalmışsa sonraki bir dakika sistem DNS'i baştan sorulur.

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

Mac'te PAC'ı okumayan programlar (Discord'un kurucusu gibi) için HTTP ve HTTPS proxy de aynı adrese çevrilir. Bu ayarın PAC'taki gibi doğrudan bağlantıya düşmesi olmadığından uygulama çöker ya da zorla kapatılırsa internet gider. Bunu önlemek için uygulama ilk açılışta küçük bir temizleyiciyi (`cmd/levi-dpi-temizle`) kullanıcı LaunchAgent'ı olarak kurar. Temizleyici oturum açılışında ve her 15 saniyede bir bakar: kayıtlı eski ayar varsa ve uygulama kapanmışsa ayarı geri alır. Uygulamanın açık olduğunu porttan değil, açıkken tuttuğu bir dosya kilidinden (`oturum-kilidi`) anlar; uykuda donmuş bir uygulama da kilidi tutar, kilit ancak süreç kapanınca kalkar. Ayar yine de dışarıdan geri alınırsa açık olan uygulama bunu fark edip ayarı baştan yapar. Uygulama silinmişse kendini de kaldırır. levi-dpi açıkken her 10 saniyede bir ağ ayarları dosyasının değişip değişmediğine, değiştiyse (ve beş dakikada bir) ağ servislerine de bakılır: sonradan eklenen bir bağlantıya (USB ile internet paylaşan iPhone, takılan Ethernet adaptörü) aynı ayar yapılır, eski hali kayda eklenir. Ayar elle ya da başka bir programca değiştirilmişse yeniden yazılır. Açılırken bu bilgisayarı gösteren ama arkasında çalışan program olmayan proxy ayarları (eski bir programdan kalmış SOCKS gibi) ölü sayılır: kapatılır ve kapanışta geri yazılmaz. DNS için de aynısı yapılır: bir servisin DNS sunucularının hepsi bu bilgisayarı gösteriyor ve hiçbiri cevap vermiyorsa (gecit gibi araçlardan kalan 127.0.0.1) ayar otomatiğe çevrilir. levi-dpi adları kendisi çözdüğü için bu ayar ona dokunmaz, ama diğer programlarda internet yokmuş gibi görünür. Windows'ta DNS ayarı yönetici izni istediği için bu düzeltme yok.

Bazı Mac'ler ağ ayarını değiştirmek için yönetici izni ister: Gizlilik ve Güvenlik'te sistem ayarları için parola istenmesi seçilmişse ya da kullanıcı yönetici değilse `networksetup` 14 ile çıkar. O zaman panelde İzin ver düğmesi görünür; bir kez parola girilince temizleyici, imzası doğrulanarak `/Library/PrivilegedHelperTools/app.levidpi.yardimci` olarak kopyalanır ve root olarak çalışan bir LaunchDaemon olur (`desktop/helper.go`). Uygulama ona yalnızca o kullanıcının açabildiği bir soketten bağlanıp portunu söyler; yardımcı sadece 127.0.0.1'i gösteren bir proxy yazar, eski ayarı da kendisi okuyup saklar. Ayar bağlantı açık kaldığı sürece durur: uygulama kapanınca ya da çökünce bağlantı kopar ve eskisi geri yüklenir. Uygulama silinirse yardımcı da kendini kaldırır. İzin istemeyen Mac'lerde hiç kurulmaz.

GoodbyeDPI, zapret, SpoofDPI, ByeDPI ya da gecit çalışıyorsa Mac panelinde ve Windows menüsünde tek satırlık bir uyarı çıkar; aynı anda çalışınca siteler açılmayabilir. Mac'te bu araçların arka plan servis dosyaları ve pf ayarındaki izleri de aranır (zapret 443 portunu pf kuralıyla kendi programına çevirir, program yoksa bağlantılar kopar). Hiçbir dosya silinmez, yalnızca söylenir.

Mac'te açılışta başlatma bir kullanıcı LaunchAgent'ıdır (`open … --args --arka-plan`). Zip İndirilenler'de açılıp oradan çalıştırılırsa macOS uygulamayı geçici bir yoldan çalıştırır (App Translocation); kayıtlara bu yol değil uygulamanın asıl yeri yazılır ve uygulama kendini Uygulamalar klasörüne taşımayı önerir. Başka bir yerdeki kopya zaten açıksa yeni açılan kopya onun panelini gösterip kapanır. Windows'ta ise en yüksek yetkiyle çalışan bir zamanlanmış görevdir; bu sayede her açılışta yönetici onayı sorulmaz. Görevi kurulum programı sorarak kurar, sonradan ikonun menüsünden de değişir. Program yönetici yetkisiyle başladığı için görev yalnızca Program Files'taki kopyaya kurulur; masaüstündeki bir exe'yi herhangi bir program değiştirip yönetici olabilirdi. Görev pilde de çalışacak biçimde kurulur. Üç uygulama da altı saatte bir GitHub'a bakar ve içinde kendi dosyası olan en yeni sürümü önerir. Android'de yeni sürüm varsa indirme sayfası gösterilir. Android'in sürüm numarası da Makefile'daki `VERSION`'dan gelir.

Mac'te paneldeki "güncelle" düğmesi yeni sürümü uygulamanın içinden kurar (`update/install_darwin.go`). `levi-dpi-mac.zip` ve imzası `levi-dpi-mac.zip.sig` indirilir. İmza, uygulamaya gömülü ed25519 açık anahtarıyla doğrulanır; tutmazsa hiçbir şey kurulmaz. Zip uygulamanın yanındaki gizli bir klasöre açılır, paket kimliği ve sürümü kontrol edilir. Uygulama kapanınca bir betik eskisini yedeğe alır, yenisini yerine koyup açar. Yeni sürüm 60 saniye içinde açıldığını bildirmezse süreci kapatılır, eskisi geri konur ve o sürüm bir daha önerilmez. Siteden indirilen `levi-dpi-mac.dmg` aynı uygulamayı içerir, `make mac-dmg` ile hazırlanır. Güncelleme dosyası `make mac-zip` ile hazırlanır; bu komut uygulamayı Developer ID ile imzalar, Apple'a taratır (notarization), onayı uygulamaya ekler ve zip'i imzalar. Gizli anahtar yalnızca yayını yapan bilgisayarda durur (`~/.config/levi-dpi-imza/`), repoya girmez.

Windows'ta menüdeki "Yeni sürüm var" satırı güncellemeyi kurar (`update/install_windows.go`). `levi-dpi-kur.exe` aynı anahtarla doğrulanır, sürümüne bakılır ve sessizce çalıştırılır; kurulum programı açık levi-dpi'yi kapatır, dosyaları değiştirir ve yenisini açar. İndirilen dosya yönetici yetkisiyle çalıştığı için yalnızca yöneticinin yazabildiği `C:\Program Files\levi-dpi\guncelleme` klasöründe durur ve sonra silinir. Kurulum yarıda kalırsa eldeki sürüm geri açılır, menüden indirme sayfasına gidilir. Program yönetici olarak ya da Program Files'tan çalışmıyorsa baştan indirme sayfası açılır. Mac'tekinin aksine, kurulan yeni sürüm açılmazsa eskisine dönülmez. Kurulum programını GitHub Actions derler, `make windows-imza` indirip imzalar.

Windows'ta Discord penceresi sistem proxy'sini kullanıyor, ama güncelleyicisi doğrudan bağlanıyor. Proxy'ye uymayan bu tür bağlantılar için yönetici izniyle bir de derin kip açılır (`divert/`). [WinDivert](https://github.com/basil00/WinDivert) ile sağlayıcının DNS yanıtları izlenir; engel sayfası dönen adlar DoH ile yeniden çözülür ve yanıtta yalnızca IPv4 adresleri bırakılır. Bu adreslere, bağlantısı RST ile kesilen ya da yanıtsız kalan adreslere giden 443 bağlantıları, WinDivert'in streamdump örneğindeki gibi yansıtılarak aynı motora verilir. Motorun kendi bağlantıları TTL 117 ile işaretlenir, filtreler onları yakalamaz. Diğer trafiğe dokunulmaz.

Bazı hatlarda sağlayıcı RST yollamaz, ClientHello'yu sessizce yutar. Aynı ClientHello üçüncü kez gönderilirse (yaklaşık 0,6 saniye) site engelli sayılır, adın bütün IPv4 adresleri yönlendirmeye alınır ve takılan bağlantı uygulamaya RST verilerek kapatılır; uygulama yeniden bağlandığında motordan geçer. Motor, engelli olduğu bilinen sitede düz bağlantıyı en son dener.

Windows sürümü bir kurulum programıyla gelir (`packaging/windows/levi-dpi.iss`, Inno Setup). Programı ve WinDivert dosyalarını `C:\Program Files\levi-dpi` altına koyar; exe kendi içinden sürücü çıkarmaz. Açık bir levi-dpi varsa zorla kapatmaz, kapanmasını ister, çünkü program kapanırken proxy ayarını geri alır. Windows ayarlarından kaldırılınca proxy ayarı geri alınır; açılış görevi, güvenlik duvarı izni, sürücü ve kayıtlar silinir. Aynı sürücüyü kendi klasöründen kullanan başka bir araca dokunulmaz.

### Komut satırı

```
levi-dpi              # proxy + sistem ayarı, Ctrl-C ile kapanır
levi-dpi proxy        # yalnızca proxy, sistem ayarına dokunmaz
levi-dpi kapat        # yarıda kalmış bir çalıştırmanın ayarını geri alır
```

Sistem proxy ayarını okumayan bir uygulama varsa ona proxy'yi elle göster. Chromium tabanlı uygulamalarda `--proxy-server=http://127.0.0.1:1923` bayrağı yeterli.

## Durum

| Platform | Durum |
|---|---|
| macOS | Türk Telekom hattında denendi: tarayıcıda Discord'a giriş ve sesli sohbet çalışıyor |
| Android | Emülatörde (Android 15) ve bir Samsung telefonda denendi: Discord'a giriş ve uygulama içinden Discord kurulumu çalışıyor, sesli sohbet henüz denenmedi |
| Windows | Windows 11'de denendi: Discord uygulaması derin kiple sıfırdan ve bilgisayar yeniden başlatıldıktan sonra açılıyor |

Bilinen eksikler:

- macOS'ta yalnızca proxy kipi var. Sistem proxy'sini yok sayan uygulamalar kapsam dışında kalır.
- Windows'ta derin kip yalnızca IPv4 bağlantılarını çeviriyor. Kaspersky ve ESET WinDivert sürücüsünü engelleyebilir.
- Telefonda QUIC (UDP 443) geri çevrilir ki uygulamalar TCP'ye dönsün; diğer UDP trafiği değiştirilmeden geçer.

## Derleme

Go 1.26+ gerekir.

```
make test       # birim testleri
make mac        # dist/levi-dpi ve dist/levi-dpi.app
make windows    # dist/levi-dpi-cli.exe ve dist/levi-dpi.exe (kurulum programı hariç)
make android    # dist/levi-dpi.apk (Android SDK, NDK ve gomobile gerekir)
```

Windows kurulum programı yalnızca Windows'ta derlenir. Inno Setup 6.6+ gerekir (`winget install JRSoftware.InnoSetup`):

```
powershell -ExecutionPolicy Bypass -File packaging\windows\derle.ps1    # dist\levi-dpi-kur.exe
```

Her gönderimde GitHub Actions da derler. Yayın Mac'te hazırlanır: `make yayin`, Windows dosyalarını o commit'in derlemesinden alıp imzalar, Mac ve Android dosyalarını derler.

## Dizinler

- `core/` yöntemler, DoH çözücü, bağlantı motoru, HTTP/SOCKS5 proxy
- `tunnel/` TUN arayüzünden gelen paketleri motora veren katman (telefon için)
- `mobile/` Kotlin ve Swift'e açılan arayüz
- `desktop/`, `sysproxy/` masaüstünde proxy oturumu ve sistem ayarı
- `divert/` Windows derin kipi (WinDivert)
- `cmd/levi-dpi`, `cmd/levi-dpi-tray` komut satırı ve Windows tepsi uygulaması
- `mac/` macOS menü çubuğu uygulaması (Swift arayüz + Go çekirdeğine köprü)
- `packaging/` ikon üretici, Mac paket bilgisi ve Windows kurulum programı
- `android/` Android uygulaması
- `ios/` iPhone uygulaması için başlangıç, henüz bitmedi
