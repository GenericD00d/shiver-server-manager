package signing

import (
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
)

// Vectors made by minisign itself, from the minisign-verify crate's tests:
// the key RWQf6LRC… signing the four bytes "test".
const testKey = "RWQf6LRCGA9i53mlYecO4IzT51TGPpvWucNSCh1CBM0QTaLn73Y7GFO3"

const legacySig = `untrusted comment: signature from minisign secret key
RWQf6LRCGA9i59SLOFxz6NxvASXDJeRtuZykwQepbDEGt87ig1BNpWaVWuNrm73YiIiJbq71Wi+dP9eKL8OC351vwIasSSbXxwA=
trusted comment: timestamp:1555779966	file:test
QtKMXWyYcwdpZAlPF7tE2ENJkRd1ujvKjlj1m9RtHTBnZPa5WKU5uWRs5GoP5M/VqE81QFuMKI5k/SfNQUaOAA==
`

const prehashedSig = `untrusted comment: signature from minisign secret key
RUQf6LRCGA9i559r3g7V1qNyJDApGip8MfqcadIgT9CuhV3EMhHoN1mGTkUidF/z7SrlQgXdy8ofjb7bNJJylDOocrCo8KLzZwo=
trusted comment: timestamp:1556193335	file:test
y/rUw2y8/hOUYjZU71eHp/Wo1KZ40fGy2VJEDl34XMJM+TX48Ss/17u3IvIfbVR1FkZZSNCisQbuQY+bHwhEBg==
`

func TestMinisignSignaturesVerify(t *testing.T) {
	for name, sig := range map[string]string{
		"legacy":    legacySig,
		"prehashed": prehashedSig,
		"tauri":     base64.StdEncoding.EncodeToString([]byte(prehashedSig)),
		"crlf":      strings.ReplaceAll(prehashedSig, "\n", "\r\n"),
	} {
		if err := Verify(testKey, []byte("test"), []byte(sig)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestChangedDataOrSignatureIsRefused(t *testing.T) {
	if Verify(testKey, []byte("Test"), []byte(prehashedSig)) == nil {
		t.Error("changed data verified")
	}
	// the trusted comment is signed too
	tampered := strings.Replace(prehashedSig, "file:test", "file:evil", 1)
	if Verify(testKey, []byte("test"), []byte(tampered)) == nil {
		t.Error("a changed trusted comment verified")
	}
	for name, sig := range map[string]string{"empty": "", "garbage": "untrusted comment: x\nnope\n"} {
		if Verify(testKey, []byte("test"), []byte(sig)) == nil {
			t.Errorf("%s verified", name)
		}
	}
}

func TestAnotherKeysSignatureIsRefused(t *testing.T) {
	err := Check([]byte("test"), []byte(prehashedSig))
	if err == nil || !strings.Contains(err.Error(), "E7620F1842B4E81F") {
		t.Fatalf("want a refusal naming the other key, got %v", err)
	}
}

func TestThePinnedKeyIsShiversUpdaterKey(t *testing.T) {
	pk, err := base64.StdEncoding.DecodeString(PublicKey)
	if err != nil || len(pk) != 42 {
		t.Fatalf("bad key: %v", err)
	}
	if id := strings.ToUpper(hex.EncodeToString(reverse(pk[2:10]))); id != "1F229AF049A15B10" {
		t.Fatalf("key id %s", id)
	}
}
