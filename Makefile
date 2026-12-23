APP     := dist/levi-dpi.app
VERSION := 0.3.0

# macOS uygulaması: tasarım dosyası iOS ile ortaktır.
MACBUILD := build/mac
MACMIN   := 12.0
MACSRC   := $(wildcard mac/App/*.swift) ios/LeviDPI/Design.swift
MACLIBS  := -lresolv -framework CoreFoundation -framework Security

# Anahtar Zinciri'nde Developer ID sertifikası varsa uygulama onunla
# imzalanır, yoksa yalnızca bu bilgisayara yeten geçici imza atılır.
IMZA      ?= $(shell security find-identity -v -p codesigning 2>/dev/null | sed -n 's/.*"\(Developer ID Application: .*\)".*/\1/p' | head -1)
CODESIGN   = codesign --force $(if $(IMZA),--options runtime --timestamp --sign "$(IMZA)",--sign -)
# Apple onayı için bir kez: xcrun notarytool store-credentials levi-dpi
NOTER     := levi-dpi

.PHONY: all test mac mac-zip mac-dmg windows clean icons

all: mac windows

test:
	go vet ./...
	go test -race ./...

# macOS: komut satırı + menü çubuğu uygulaması (Apple Silicon ve Intel)
mac:
	mkdir -p dist $(APP)/Contents/MacOS
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o dist/levi-dpi-arm64 ./cmd/levi-dpi
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=1 go build -trimpath -ldflags "-s -w" -o dist/levi-dpi-amd64 ./cmd/levi-dpi
	lipo -create -output dist/levi-dpi dist/levi-dpi-arm64 dist/levi-dpi-amd64
	rm dist/levi-dpi-arm64 dist/levi-dpi-amd64
	# Uygulama Swift'le yazılı (mac/App); Go çekirdeği içine kitaplık olarak
	# bağlanır. Xcode gerekmez, komut satırı araçları yeter.
	mkdir -p $(MACBUILD)/arm64 $(MACBUILD)/x86_64
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=1 CGO_CFLAGS=-mmacosx-version-min=$(MACMIN) go build -trimpath -ldflags "-s -w" -buildmode=c-archive -o $(MACBUILD)/arm64/libcore.a ./mac/bridge
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=1 CGO_CFLAGS=-mmacosx-version-min=$(MACMIN) go build -trimpath -ldflags "-s -w" -buildmode=c-archive -o $(MACBUILD)/x86_64/libcore.a ./mac/bridge
	swiftc -O -target arm64-apple-macos$(MACMIN) -import-objc-header $(MACBUILD)/arm64/libcore.h $(MACSRC) $(MACBUILD)/arm64/libcore.a $(MACLIBS) -o $(MACBUILD)/app-arm64
	swiftc -O -target x86_64-apple-macos$(MACMIN) -import-objc-header $(MACBUILD)/x86_64/libcore.h $(MACSRC) $(MACBUILD)/x86_64/libcore.a $(MACLIBS) -o $(MACBUILD)/app-x86_64
	lipo -create -output $(APP)/Contents/MacOS/levi-dpi $(MACBUILD)/app-arm64 $(MACBUILD)/app-x86_64
	sed 's/@VERSION@/$(VERSION)/' packaging/Info.plist > $(APP)/Contents/Info.plist
	mkdir -p $(APP)/Contents/Resources
	cp packaging/levi-dpi.icns $(APP)/Contents/Resources/levi-dpi.icns
	# Uygulama çökerse kalan proxy ayarını geri alan temizleyici
	GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o $(MACBUILD)/temizle-arm64 ./cmd/levi-dpi-temizle
	GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o $(MACBUILD)/temizle-amd64 ./cmd/levi-dpi-temizle
	lipo -create -output $(APP)/Contents/Resources/levi-dpi-temizle $(MACBUILD)/temizle-arm64 $(MACBUILD)/temizle-amd64
	$(CODESIGN) $(APP)/Contents/Resources/levi-dpi-temizle
	$(CODESIGN) $(APP)

# Mac yayın dosyası: uygulamayı zip'ler ve güncelleme anahtarıyla imzalar.
# Uygulama içinden güncelleme levi-dpi-mac.zip.sig olmadan yapılmaz; ikisi
# birlikte sürüme yüklenir. Anahtar: go run ./cmd/levi-dpi-imzala -uret
mac-zip: mac
	rm -f dist/levi-dpi-mac.zip dist/levi-dpi-mac.zip.sig
	# Developer ID ile imzalandıysa Apple'a taratılır ve onay uygulamaya eklenir;
	# onaylanmazsa stapler hata verir ve zip hazırlanmaz.
	if [ -n "$$(codesign -dvv $(APP) 2>&1 | grep '^Authority=Developer ID')" ]; then \
		ditto -c -k --keepParent $(APP) $(MACBUILD)/onay.zip && \
		xcrun notarytool submit $(MACBUILD)/onay.zip --keychain-profile $(NOTER) --wait && \
		xcrun stapler staple $(APP); \
	else echo "UYARI: Developer ID imzası yok, Mac'te ilk açılışta güvenlik uyarısı çıkar"; fi
	ditto -c -k --keepParent $(APP) dist/levi-dpi-mac.zip
	go run ./cmd/levi-dpi-imzala dist/levi-dpi-mac.zip

# İndirme dosyası: uygulama ve Uygulamalar kısayolu. Uygulama içinden güncelleme
# zip'i kullanmaya devam eder. İkisinin içindeki uygulama aynıdır.
DMG := dist/levi-dpi-mac.dmg
mac-dmg: mac-zip
	rm -rf $(MACBUILD)/dmg $(DMG)
	mkdir -p $(MACBUILD)/dmg
	ditto $(APP) $(MACBUILD)/dmg/levi-dpi.app
	ln -s /Applications $(MACBUILD)/dmg/Uygulamalar
	hdiutil create -quiet -volname levi-dpi -srcfolder $(MACBUILD)/dmg -fs HFS+ -format UDZO $(DMG)
	if [ -n "$(IMZA)" ]; then \
		codesign --force --timestamp --sign "$(IMZA)" $(DMG) && \
		xcrun notarytool submit $(DMG) --keychain-profile $(NOTER) --wait && \
		xcrun stapler staple $(DMG); \
	fi

# Kurulum programı yalnızca Windows'ta derlenir. Bu hedef, bulunulan commit
# için GitHub Actions'ın derlediğini indirip güncelleme anahtarıyla imzalar;
# Windows'ta da uygulama içinden güncelleme .sig dosyası olmadan yapılmaz.
.PHONY: windows-imza yayin
windows-imza:
	rm -f dist/levi-dpi-kur.exe dist/levi-dpi-kur.exe.sig dist/levi-dpi-cli.exe
	id=$$(gh run list --workflow test.yml --commit $$(git rev-parse HEAD) --status success --limit 1 --json databaseId --jq '.[].databaseId') && \
	if [ -z "$$id" ]; then echo "Bu commit için biten bir derleme yok"; exit 1; fi && \
	gh run download $$id --name levi-dpi-windows --dir dist
	go run ./cmd/levi-dpi-imzala dist/levi-dpi-kur.exe

# Bir sürümün bütün dosyaları. "Latest" işaretlenen sürümde hepsi olmalı:
# sitedeki düğmeler ve 0.2.9'a kadarki uygulamalar oraya bakıyor.
yayin: windows-imza mac-dmg android
	ls -l dist/levi-dpi-kur.exe dist/levi-dpi-kur.exe.sig dist/levi-dpi-cli.exe \
		$(DMG) dist/levi-dpi-mac.zip dist/levi-dpi-mac.zip.sig dist/levi-dpi.apk

# Windows: komut satırı + sistem tepsisi uygulaması (cgo gerekmez).
# İlk adım ikonu, sürüm bilgisini ve manifesti .syso dosyalarına yazar; VERSION
# değişince bu dosyalar da değişir, sürüm commit'ine eklenir.
windows:
	mkdir -p dist
	go run ./packaging/icon -windows $(VERSION)
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o dist/levi-dpi-cli.exe ./cmd/levi-dpi
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -H=windowsgui -X main.version=$(VERSION)" -o dist/levi-dpi.exe ./cmd/levi-dpi-tray

clean:
	rm -rf dist bin build

# İkonları yeniden üretir (packaging/icon/main.go değişince). Üretilen
# dosyalar repoda durur; normal derlemede bu adım gerekmez.
icons:
	go run ./packaging/icon

# Android: Go çekirdeğini AAR olarak derle, sonra APK'yı üret.
# gomobile gerekir: go install golang.org/x/mobile/cmd/gomobile@latest && gomobile init
# ANDROID_HOME geçerli bir SDK göstermiyorsa Homebrew'daki kullanılır.
ifeq ($(wildcard $(ANDROID_HOME)/platforms),)
ANDROID_HOME := /opt/homebrew/share/android-commandlinetools
endif
ANDROID_NDK_HOME := $(lastword $(sort $(wildcard $(ANDROID_HOME)/ndk/*)))
export ANDROID_HOME ANDROID_NDK_HOME
export PATH := $(PATH):$(shell go env GOPATH)/bin

.PHONY: android-lib android

android-lib:
	mkdir -p android/app/libs
	gomobile bind -target=android/arm64,android/arm,android/amd64 \
		-androidapi 26 -ldflags "-s -w" -o android/app/libs/levidpi.aar ./mobile

android: android-lib
	cd android && ./gradlew -q assembleRelease
	mkdir -p dist
	cp android/app/build/outputs/apk/release/app-release.apk dist/levi-dpi.apk

# iOS: Go çekirdeğini xcframework olarak derler. Tam Xcode gerekir (yalnızca
# komut satırı araçları yetmez). Sonra: cd ios && xcodegen && open LeviDPI.xcodeproj
.PHONY: ios-lib

ios-lib:
	mkdir -p ios/Frameworks
	gomobile bind -target=ios,iossimulator -iosversion 16.0 -ldflags "-s -w" \
		-o ios/Frameworks/Mobile.xcframework ./mobile
