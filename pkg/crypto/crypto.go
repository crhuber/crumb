package crypto

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"filippo.io/age"
	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/unix"
)

// ValidateSSHKeys validates the SSH key pair used to authenticate with a
// crumbd server. SSH keys are not used for encryption.
func ValidateSSHKeys(publicKeyPath, privateKeyPath string) error {
	// Check if files exist
	if _, err := os.Stat(publicKeyPath); os.IsNotExist(err) {
		return fmt.Errorf("public key file not found: %s", publicKeyPath)
	}

	if _, err := os.Stat(privateKeyPath); os.IsNotExist(err) {
		return fmt.Errorf("private key file not found: %s", privateKeyPath)
	}

	// Read public key
	publicKeyData, err := os.ReadFile(publicKeyPath)
	if err != nil {
		return fmt.Errorf("failed to read public key: %w", err)
	}

	// Validate public key format (ssh-rsa or ssh-ed25519)
	publicKeyStr := strings.TrimSpace(string(publicKeyData))
	if !strings.HasPrefix(publicKeyStr, "ssh-rsa ") && !strings.HasPrefix(publicKeyStr, "ssh-ed25519 ") {
		return fmt.Errorf("public key must be of type ssh-rsa or ssh-ed25519")
	}

	if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(publicKeyStr)); err != nil {
		return fmt.Errorf("failed to parse public key: %w", err)
	}

	// Read private key
	privateKeyData, err := os.ReadFile(privateKeyPath)
	if err != nil {
		return fmt.Errorf("failed to read private key: %w", err)
	}

	// A passphrase-protected key is fine: sync prompts for it at login
	var passphraseErr *ssh.PassphraseMissingError
	if _, err := ssh.ParsePrivateKey(privateKeyData); err != nil && !errors.As(err, &passphraseErr) {
		return fmt.Errorf("failed to parse private key: %w", err)
	}

	return nil
}

// EncryptData encrypts the given data using age encryption with the provided recipients
func EncryptData(data string, recipients []age.Recipient) ([]byte, error) {
	var buf strings.Builder
	w, err := age.Encrypt(&buf, recipients...)
	if err != nil {
		return nil, fmt.Errorf("failed to create encryptor: %w", err)
	}

	if _, err := io.WriteString(w, data); err != nil {
		return nil, fmt.Errorf("failed to write data to encryptor: %w", err)
	}

	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("failed to close encryptor: %w", err)
	}

	return []byte(buf.String()), nil
}

// DecryptData decrypts the given encrypted data using the provided identity
func DecryptData(encryptedData []byte, identity age.Identity) (string, error) {
	r, err := age.Decrypt(strings.NewReader(string(encryptedData)), identity)
	if err != nil {
		return "", fmt.Errorf("failed to decrypt data: %w", err)
	}

	decryptedData, err := io.ReadAll(r)
	if err != nil {
		return "", fmt.Errorf("failed to read decrypted data: %w", err)
	}

	return string(decryptedData), nil
}

// LoadKey reads the crumb key: a native post-quantum age identity
// (AGE-SECRET-KEY-PQ-1...), in the file format written by age-keygen.
func LoadKey(keyPath string) (*age.HybridIdentity, error) {
	if keyPath == "" {
		return nil, fmt.Errorf("crumb_key_path is not set for this profile; secrets are no longer encrypted with SSH keys, see \"Migrating from SSH-encrypted vaults\" in the README")
	}

	data, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read crumb key: %w", err)
	}

	identities, err := age.ParseIdentities(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("failed to parse crumb key %s: %w", keyPath, err)
	}
	if len(identities) != 1 {
		return nil, fmt.Errorf("crumb key %s must contain exactly one key, found %d", keyPath, len(identities))
	}
	identity, ok := identities[0].(*age.HybridIdentity)
	if !ok {
		return nil, fmt.Errorf("crumb key %s is not a post-quantum age key (AGE-SECRET-KEY-PQ-1...)", keyPath)
	}
	return identity, nil
}

// GenerateKey creates a new crumb key file. It never overwrites an existing
// file, since losing a key makes everything encrypted to it unrecoverable.
func GenerateKey(keyPath string) error {
	identity, err := age.GenerateHybridIdentity()
	if err != nil {
		return fmt.Errorf("failed to generate crumb key: %w", err)
	}

	file, err := os.OpenFile(keyPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return fmt.Errorf("failed to create crumb key: %w", err)
	}
	defer file.Close()

	if _, err := fmt.Fprintf(file, "# crumb PRIVATE key: do not share or commit\n%s\n", identity); err != nil {
		return fmt.Errorf("failed to write crumb key: %w", err)
	}
	if err := file.Sync(); err != nil {
		return fmt.Errorf("failed to write crumb key: %w", err)
	}
	return nil
}

// WriteFileWithLock writes data to a file with exclusive locking to prevent concurrent access
func WriteFileWithLock(filePath string, data []byte, perm os.FileMode) error {
	file, err := os.OpenFile(filePath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	// Apply file lock
	fd := int(file.Fd()) //nolint:gosec // file descriptors are small integers, no overflow risk
	if err := unix.Flock(fd, unix.LOCK_EX); err != nil {
		return fmt.Errorf("failed to lock file: %w", err)
	}
	defer unix.Flock(fd, unix.LOCK_UN)

	_, err = file.Write(data)
	if err != nil {
		return fmt.Errorf("failed to write data: %w", err)
	}

	return nil
}

// ReadFileWithLock reads data from a file with shared locking
func ReadFileWithLock(filePath string) ([]byte, error) {
	file, err := os.OpenFile(filePath, os.O_RDONLY, 0)
	if err != nil {
		return nil, fmt.Errorf("failed to open file: %w", err)
	}
	defer file.Close()

	// Apply file lock
	fd := int(file.Fd()) //nolint:gosec // file descriptors are small integers, no overflow risk
	if err := unix.Flock(fd, unix.LOCK_SH); err != nil {
		return nil, fmt.Errorf("failed to lock file: %w", err)
	}
	defer unix.Flock(fd, unix.LOCK_UN)

	data, err := io.ReadAll(file)
	if err != nil {
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	return data, nil
}

// ConfirmOverwrite prompts the user for confirmation before overwriting something
func ConfirmOverwrite(item string) bool {
	fmt.Printf("%s already exists. Overwrite? (y/n): ", item)

	// Read a single line of input
	reader := bufio.NewReader(os.Stdin)
	response, err := reader.ReadString('\n')
	if err != nil {
		return false
	}

	// Clean up the response and check
	response = strings.TrimSpace(strings.ToLower(response))
	return response == "y" || response == "yes"
}
