// levi-dpi-imzala, sürüm dosyalarını güncelleme anahtarıyla imzalar. Mac ve
// Windows uygulamaları yalnızca bu imzayı taşıyan güncellemeyi kurar.
//
//	go run ./cmd/levi-dpi-imzala -uret              anahtarı bir kez üretir
//	go run ./cmd/levi-dpi-imzala dosya [dosya...]   dosya.sig yazar
//
// Gizli anahtar ~/.config/levi-dpi-imza/guncelleme-anahtari dosyasında durur;
// repoya girmez. Kaybolursa yeni sürümler uygulama içinden kurulamaz.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"levi-dpi/update"
)

func keyPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		log.Fatal(err)
	}
	return filepath.Join(home, ".config", "levi-dpi-imza", "guncelleme-anahtari")
}

func main() {
	gen := flag.Bool("uret", false, "yeni anahtar üret ve açık kısmını yaz")
	flag.Parse()
	p := keyPath()
	if *gen {
		if _, err := os.Stat(p); err == nil {
			log.Fatalf("anahtar zaten var: %s", p)
		}
		pub, priv, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			log.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			log.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(base64.StdEncoding.EncodeToString(priv)+"\n"), 0o600); err != nil {
			log.Fatal(err)
		}
		fmt.Println(base64.StdEncoding.EncodeToString(pub))
		return
	}
	key, err := os.ReadFile(p)
	if err != nil {
		log.Fatalf("anahtar okunamadı (%s): %v", p, err)
	}
	if flag.NArg() == 0 {
		log.Fatal("imzalanacak dosyayı ver")
	}
	for _, name := range flag.Args() {
		data, err := os.ReadFile(name)
		if err != nil {
			log.Fatal(err)
		}
		sig, err := update.Sign(string(key), data)
		if err != nil {
			log.Fatal(err)
		}
		if !update.Verify(data, sig) {
			log.Fatalf("%s: imza uygulamadaki açık anahtarla uyuşmuyor", name)
		}
		if err := os.WriteFile(name+".sig", []byte(sig+"\n"), 0o644); err != nil {
			log.Fatal(err)
		}
		fmt.Println(name + ".sig")
	}
}
