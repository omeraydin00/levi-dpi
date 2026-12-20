package update

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"testing"
)

func testKeys(t *testing.T) (pub, priv string) {
	t.Helper()
	p, k, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(p), base64.StdEncoding.EncodeToString(k)
}

func TestSignVerify(t *testing.T) {
	pub, priv := testKeys(t)
	data := []byte("levi-dpi-mac.zip içeriği")
	sig, err := Sign(priv, data)
	if err != nil {
		t.Fatal(err)
	}
	if !verifyWith(pub, data, sig) {
		t.Fatal("doğru imza reddedildi")
	}
	if verifyWith(pub, append(data, '!'), sig) {
		t.Fatal("değiştirilmiş dosya kabul edildi")
	}
	other, _ := testKeys(t)
	if verifyWith(other, data, sig) {
		t.Fatal("başka anahtarın imzası kabul edildi")
	}
	if verifyWith(pub, data, "bozuk") {
		t.Fatal("bozuk imza kabul edildi")
	}
}

func TestEmbeddedKey(t *testing.T) {
	b, err := base64.StdEncoding.DecodeString(publicKey)
	if err != nil || len(b) != ed25519.PublicKeySize {
		t.Fatalf("uygulamadaki açık anahtar geçersiz: %q", publicKey)
	}
}
