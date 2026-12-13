// Package signing checks that a release's checksum file was signed with the
// Shiver family's minisign key, so a release published by anyone else (a
// stolen GitHub token, a taken-over account) is refused even though its
// checksums match its own files.
//
// Every Shiver release signs its checksum file with the same key: the one
// Shiver's desktop updater has always checked (RELEASING.md, Keys). The
// signature is a minisign file next to the checksums, named <sums>.minisig.
package signing

import (
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/blake2b"
)

// PublicKey is the family key: the `pubkey` in Shiver's
// desktop/src-tauri/tauri.conf.json, key id 1F229AF049A15B10.
const PublicKey = "RWQQW6FJ8JoiH9OCzoylrzR48Teh+rcwG584ewgR/vhCwlb80ViRxFAB"

// SigName is the asset that signs the checksum file sums.
func SigName(sums string) string { return sums + ".minisig" }

// Key is the key Check verifies with: PublicKey, except in tests, which have
// no way to sign with it.
var Key = PublicKey

// MaxSig caps a signature file download; one is about 300 bytes.
const MaxSig = 4 << 10

// Check verifies sig over sums with the family key.
func Check(sums, sig []byte) error { return Verify(Key, sums, sig) }

var errBad = errors.New("the release's signature doesn't verify against the Shiver key")

// Verify checks a minisign signature file sig over data with key (a minisign
// public key line). Both legacy ("Ed") and prehashed ("ED") signatures are
// accepted, and the trusted comment must verify too. A file `tauri signer
// sign` wrote, which is the minisign file in base64, is read as well.
func Verify(key string, data, sig []byte) error {
	pk, err := base64.StdEncoding.DecodeString(strings.TrimSpace(key))
	if err != nil || len(pk) != 42 || string(pk[:2]) != "Ed" {
		return errors.New("the Shiver public key is malformed")
	}

	text := strings.TrimSpace(string(sig))
	if !strings.HasPrefix(text, "untrusted comment:") {
		if decoded, err := base64.StdEncoding.DecodeString(text); err == nil {
			text = strings.TrimSpace(string(decoded))
		}
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	if len(lines) != 4 || !strings.HasPrefix(lines[0], "untrusted comment:") {
		return errors.New("the release's signature file is malformed")
	}
	trusted, ok := strings.CutPrefix(lines[2], "trusted comment: ")
	if !ok {
		return errors.New("the release's signature file is malformed")
	}
	s, err1 := base64.StdEncoding.DecodeString(lines[1])
	global, err2 := base64.StdEncoding.DecodeString(lines[3])
	if err1 != nil || err2 != nil || len(s) != 74 || len(global) != ed25519.SignatureSize {
		return errors.New("the release's signature file is malformed")
	}
	if !bytes.Equal(s[2:10], pk[2:10]) {
		return fmt.Errorf("the release was signed with key %X, not the Shiver key", reverse(s[2:10]))
	}

	msg := data
	switch string(s[:2]) {
	case "ED":
		h := blake2b.Sum512(data)
		msg = h[:]
	case "Ed":
	default:
		return errors.New("the release's signature uses an unknown algorithm")
	}
	key32 := ed25519.PublicKey(pk[10:])
	if !ed25519.Verify(key32, msg, s[10:]) {
		return errBad
	}
	if !ed25519.Verify(key32, append(append([]byte{}, s[10:]...), trusted...), global) {
		return errBad
	}
	return nil
}

// reverse gives a key id as minisign prints it (little-endian bytes).
func reverse(b []byte) []byte {
	out := make([]byte, len(b))
	for i := range b {
		out[i] = b[len(b)-1-i]
	}
	return out
}
