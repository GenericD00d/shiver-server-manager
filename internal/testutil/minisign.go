package testutil

import (
	"crypto/ed25519"
	"encoding/base64"
	"testing"

	"github.com/GenericD00d/shiver-server-manager/internal/signing"
	"golang.org/x/crypto/blake2b"
)

// a fixed test key, so failures reproduce; never the family key
var (
	testPriv = ed25519.NewKeyFromSeed(make([]byte, ed25519.SeedSize))
	testID   = []byte{1, 2, 3, 4, 5, 6, 7, 8}
)

// UseTestSigningKey makes signing.Check trust the test key for this test.
func UseTestSigningKey(t *testing.T) {
	t.Helper()
	old := signing.Key
	pk := append(append([]byte("Ed"), testID...), testPriv.Public().(ed25519.PublicKey)...)
	signing.Key = base64.StdEncoding.EncodeToString(pk)
	t.Cleanup(func() { signing.Key = old })
}

// Minisign signs data with the test key, as `minisign -S` does (prehashed).
func Minisign(data []byte) string {
	h := blake2b.Sum512(data)
	sig := append(append([]byte("ED"), testID...), ed25519.Sign(testPriv, h[:])...)
	trusted := "timestamp:0\tfile:test"
	global := ed25519.Sign(testPriv, append(append([]byte{}, sig[10:]...), trusted...))
	return "untrusted comment: test key\n" + base64.StdEncoding.EncodeToString(sig) +
		"\ntrusted comment: " + trusted + "\n" + base64.StdEncoding.EncodeToString(global) + "\n"
}
