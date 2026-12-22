package update

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"strings"
)

var errBadKey = errors.New("anahtar okunamadı")

// publicKey, sürümleri imzalayan anahtarın açık kısmıdır. Gizli kısmı
// yalnızca sürümü yayınlayanın bilgisayarında durur
// (go run ./cmd/levi-dpi-imzala). Mac ve Windows uygulamaları yalnızca bu
// anahtarla imzalanmış güncellemeyi kurar.
var publicKey = "0fPklGnsXnmimX/wXXNx00DBgg4f8eHbdc115BK0Y7k="

// Verify, data'nın imzasını (base64) açık anahtarla doğrular.
func Verify(data []byte, sig string) bool {
	return verifyWith(publicKey, data, sig)
}

func verifyWith(pub string, data []byte, sig string) bool {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(pub))
	if err != nil || len(key) != ed25519.PublicKeySize {
		return false
	}
	s, err := base64.StdEncoding.DecodeString(strings.TrimSpace(sig))
	if err != nil || len(s) != ed25519.SignatureSize {
		return false
	}
	return ed25519.Verify(ed25519.PublicKey(key), data, s)
}

// Sign, data'yı gizli anahtarla (base64) imzalar ve imzayı base64 döner.
func Sign(priv string, data []byte) (string, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(priv))
	if err != nil {
		return "", err
	}
	if len(key) != ed25519.PrivateKeySize {
		return "", errBadKey
	}
	return base64.StdEncoding.EncodeToString(ed25519.Sign(ed25519.PrivateKey(key), data)), nil
}
