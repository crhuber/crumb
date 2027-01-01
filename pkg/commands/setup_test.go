package commands

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/urfave/cli/v3"
	"golang.org/x/crypto/ssh"

	"crumb/pkg/config"
	"crumb/pkg/storage"
)

func writeSSHKeyPair(t *testing.T, path string) {
	t.Helper()
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	sshPub, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".pub", ssh.MarshalAuthorizedKey(sshPub), 0600); err != nil {
		t.Fatal(err)
	}
}

// setStdin answers successive prompts. Each prompt creates its own 4096-byte
// bufio.Reader, so every answer is padded to fill exactly one buffer.
func setStdin(t *testing.T, answers ...string) {
	t.Helper()
	var buf bytes.Buffer
	for _, a := range answers {
		fmt.Fprintf(&buf, "%-4095s\n", a)
	}
	path := filepath.Join(t.TempDir(), "stdin")
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdin
	os.Stdin = f
	t.Cleanup(func() { os.Stdin = orig; f.Close() })
}

func runCommand(action cli.ActionFunc, args ...string) error {
	cmd := &cli.Command{
		Name: "test",
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "profile", Value: "default"},
			&cli.StringFlag{Name: "server"},
			&cli.StringFlag{Name: "invite"},
			&cli.StringFlag{Name: "registration-token"},
			&cli.IntFlag{Name: "max-uses"},
			&cli.DurationFlag{Name: "ttl"},
		},
		Action: action,
	}
	return cmd.Run(context.Background(), append([]string{"test"}, args...))
}

func TestSetupGeneratesKeyAndNeverOverwritesVault(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	sshKey := filepath.Join(home, "id")
	writeSSHKeyPair(t, sshKey)

	setStdin(t, sshKey+".pub", sshKey)
	if err := runCommand(SetupCommand); err != nil {
		t.Fatalf("first setup failed: %v", err)
	}

	cfg, err := config.LoadConfig("default")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".config", "crumb", "crumb.key"); cfg.CrumbKeyPath != want {
		t.Fatalf("crumb_key_path = %q, want %q", cfg.CrumbKeyPath, want)
	}
	vault := cfg.Storage.Local.Path
	blob, err := storage.EncryptSecrets(storage.SecretStore{"/a": {Value: "1"}}, cfg.CrumbKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vault, blob, 0600); err != nil {
		t.Fatal(err)
	}

	setStdin(t, sshKey+".pub", sshKey)
	if err := runCommand(SetupCommand); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("second setup must refuse to replace the vault, got %v", err)
	}
	after, err := os.ReadFile(vault)
	if err != nil || !bytes.Equal(after, blob) {
		t.Fatalf("vault changed by refused setup (err %v)", err)
	}
}
