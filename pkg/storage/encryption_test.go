package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"

	"crumb/pkg/backend"
	"crumb/pkg/crypto"
)

func TestEncryptionRoundTrip(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "crumb.key")
	if err := crypto.GenerateKey(keyPath); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(keyPath); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("key file must be 0600, got %v (err %v)", info.Mode().Perm(), err)
	}
	if err := crypto.GenerateKey(keyPath); err == nil {
		t.Fatal("GenerateKey must not overwrite an existing key")
	}

	b := &backend.FileBackend{Path: filepath.Join(dir, "vault.age")}
	if err := SaveSecrets(SecretStore{"/a/b": {Value: "hunter2"}}, keyPath, b); err != nil {
		t.Fatal(err)
	}
	blob, err := b.Read()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(blob), "-> mlkem768x25519 ") {
		t.Fatal("vault is not encrypted to a post-quantum recipient")
	}

	got, err := LoadSecrets(keyPath, b)
	if err != nil || got["/a/b"].Value != "hunter2" {
		t.Fatalf("round trip failed: %v (err %v)", got, err)
	}

	otherKey := filepath.Join(dir, "other.key")
	if err := crypto.GenerateKey(otherKey); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSecrets(otherKey, b); err == nil {
		t.Fatal("a different key must not decrypt the vault")
	}
}

func TestLoadKeyRejectsUnusableKeys(t *testing.T) {
	if _, err := crypto.LoadKey(""); err == nil || !strings.Contains(err.Error(), "crumb_key_path") {
		t.Fatalf("an unset path must point at crumb_key_path, got %v", err)
	}

	classic, err := age.GenerateX25519Identity() //nolint:staticcheck // deliberately a legacy key, to check it is rejected
	if err != nil {
		t.Fatal(err)
	}
	legacy := filepath.Join(t.TempDir(), "legacy.key")
	if err := os.WriteFile(legacy, []byte(classic.String()+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := crypto.LoadKey(legacy); err == nil || !strings.Contains(err.Error(), "not a post-quantum") {
		t.Fatalf("a classic age key must be rejected as non-post-quantum, got %v", err)
	}
}
