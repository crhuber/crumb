package commands

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/urfave/cli/v3"
	"gopkg.in/yaml.v3"

	"crumb/pkg/backend"
	"crumb/pkg/config"
	"crumb/pkg/crypto"
	"crumb/pkg/storage"
)

// SetupCommand handles the setup command for initializing profiles
func SetupCommand(_ context.Context, cmd *cli.Command) error {
	profile := getProfile(cmd)

	// Create ~/.config/crumb directory if it doesn't exist
	configDir := filepath.Clean(filepath.Join(os.Getenv("HOME"), ".config", "crumb"))
	if err := os.MkdirAll(configDir, 0700); err != nil {
		return fmt.Errorf("failed to create config directory: %w", err)
	}

	configPath := filepath.Clean(filepath.Join(configDir, "config.yaml"))

	// Prompt for SSH key paths
	var defaultPublicKey, defaultPrivateKey string
	if profile == "default" {
		defaultPublicKey = "~/.ssh/id_ed25519.pub"
		defaultPrivateKey = "~/.ssh/id_ed25519"
	} else {
		defaultPublicKey = fmt.Sprintf("~/.ssh/%s.pub", profile)
		defaultPrivateKey = fmt.Sprintf("~/.ssh/%s", profile)
	}

	publicKeyPath, err := config.PromptForInput(fmt.Sprintf("Enter path to SSH public key for sync login (e.g., %s): ", defaultPublicKey))
	if err != nil {
		return err
	}

	privateKeyPath, err := config.PromptForInput(fmt.Sprintf("Enter path to SSH private key for sync login (e.g., %s): ", defaultPrivateKey))
	if err != nil {
		return err
	}

	// Expand tilde in paths
	publicKeyPath = config.ExpandTilde(publicKeyPath)
	privateKeyPath = config.ExpandTilde(privateKeyPath)

	// Validate SSH keys
	if err := crypto.ValidateSSHKeys(publicKeyPath, privateKeyPath); err != nil {
		return fmt.Errorf("invalid or missing SSH key pair. Please generate an SSH key pair using `ssh-keygen -t rsa` or `ssh-keygen -t ed25519` first: %w", err)
	}

	var profileConfig config.ProfileConfig
	keyName, vaultName := "crumb.key", config.DefaultStorageFilename
	if profile != "default" {
		keyName = fmt.Sprintf("crumb-%s.key", profile)
		vaultName = fmt.Sprintf("vault-%s.age", profile)
	}
	profileConfig.CrumbKeyPath = filepath.Join(configDir, keyName)
	profileConfig.PublicKeyPath = publicKeyPath
	profileConfig.PrivateKeyPath = privateKeyPath

	var storagePath string
	if profile == "default" {
		storagePath = filepath.Join(configDir, vaultName)
	} else {
		defaultStorage := "~/.config/crumb/" + vaultName
		storagePath, err = config.PromptForInput(fmt.Sprintf("Enter storage file path (e.g., %s): ", defaultStorage))
		if err != nil {
			return err
		}
		if strings.TrimSpace(storagePath) == "" {
			storagePath = defaultStorage
		}
	}
	storagePath = config.ExpandTilde(storagePath)

	// Create storage directory if it doesn't exist
	storageDir := filepath.Clean(filepath.Dir(storagePath))
	if err := os.MkdirAll(storageDir, 0700); err != nil {
		return fmt.Errorf("failed to create storage directory: %w", err)
	}

	profileConfig.Storage.Local = &config.LocalStorageConfig{Path: storagePath}
	b := &backend.FileBackend{Path: storagePath}

	// Never replace an existing vault with an empty one
	exists, err := b.Exists()
	if err != nil {
		return fmt.Errorf("failed to check storage: %w", err)
	}
	if exists {
		return fmt.Errorf("vault %s already exists; move it aside first if you really want to start over", storagePath)
	}

	// Reuse a key copied from another machine, otherwise generate one
	if _, err := os.Stat(profileConfig.CrumbKeyPath); os.IsNotExist(err) {
		if err := crypto.GenerateKey(profileConfig.CrumbKeyPath); err != nil {
			return err
		}
		fmt.Printf("Generated crumb key: %s\nBack it up somewhere safe: without it your secrets cannot be recovered, and anyone who has it can read your vault.\n", profileConfig.CrumbKeyPath)
	} else {
		if _, err := crypto.LoadKey(profileConfig.CrumbKeyPath); err != nil {
			return err
		}
		fmt.Printf("Using existing crumb key: %s\n", profileConfig.CrumbKeyPath)
	}

	// Load existing config or create new one
	var cfg config.Config
	if _, err := os.Stat(configPath); err == nil {
		configData, err := os.ReadFile(configPath)
		if err == nil {
			yaml.Unmarshal(configData, &cfg)
		}
	}

	if cfg.Profiles == nil {
		cfg.Profiles = make(map[string]config.ProfileConfig)
	}

	cfg.Profiles[profile] = profileConfig

	// Save config
	if err := config.SaveConfig(&cfg); err != nil {
		return err
	}

	// Create empty encrypted storage
	if err := storage.CreateEmptyStorage(profileConfig.CrumbKeyPath, b); err != nil {
		return fmt.Errorf("failed to create secrets storage: %w", err)
	}

	fmt.Printf("Setup completed successfully for profile '%s'!\n", profile)
	fmt.Printf("Config file: %s\n", configPath)
	if profileConfig.Storage.Local != nil {
		fmt.Printf("Storage file: %s\n", profileConfig.Storage.Local.Path)
	}

	return nil
}

// resolveBackend is a helper that loads config and resolves the backend for a command.
func resolveBackend(cmd *cli.Command) (*config.ProfileConfig, backend.Backend, error) {
	profile := getProfile(cmd)
	cfg, err := config.LoadConfig(profile)
	if err != nil {
		return nil, nil, err
	}

	b, err := backend.ResolveBackend(cfg)
	if err != nil {
		return nil, nil, err
	}

	return cfg, b, nil
}

// ListCommand handles the list command
func ListCommand(_ context.Context, cmd *cli.Command) error {
	pathFilter := ""
	if cmd.Args().Len() > 0 {
		pathFilter = cmd.Args().Get(0)
	}

	cfg, b, err := resolveBackend(cmd)
	if err != nil {
		return err
	}

	secrets, err := storage.LoadSecrets(cfg.CrumbKeyPath, b)
	if err != nil {
		return err
	}

	if len(secrets) == 0 {
		fmt.Println("No secrets found")
		return nil
	}

	keys := storage.GetFilteredKeys(secrets, pathFilter)

	if len(keys) == 0 {
		if pathFilter != "" {
			fmt.Printf("No secrets found matching path: %s\n", pathFilter)
		} else {
			fmt.Println("No secrets found")
		}
		return nil
	}

	if cmd.Bool("long") {
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintf(w, "KEY\tUPDATED\tEXPIRES\n")
		for _, key := range keys {
			entry := secrets[key]
			updated := entry.Updated
			if updated == "" {
				updated = "(unknown)"
			}
			expires := entry.Expires
			if expires == "" {
				expires = "(none)"
			}
			fmt.Fprintf(w, "%s\t%s\t%s\n", key, updated, expires)
		}
		w.Flush()
	} else {
		for _, key := range keys {
			fmt.Println(key)
		}
	}

	return nil
}

// SetCommand handles the set command
func SetCommand(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() < 1 || cmd.Args().Len() > 2 {
		return fmt.Errorf("usage: crumb set <key-path> [value]")
	}

	keyPath := cmd.Args().Get(0)

	if err := config.ValidateKeyPath(keyPath); err != nil {
		return err
	}

	cfg, b, err := resolveBackend(cmd)
	if err != nil {
		return err
	}

	secrets, err := storage.LoadSecrets(cfg.CrumbKeyPath, b)
	if err != nil {
		return err
	}

	expires := cmd.String("expires")
	if expires != "" {
		parsed, parseErr := storage.ParseExpiryDate(expires)
		if parseErr != nil {
			return parseErr
		}
		expires = parsed
	}

	_, exists := storage.SecretExists(secrets, keyPath)

	if expires != "" && cmd.Args().Len() == 1 && exists {
		storage.SetSecretExpiry(secrets, keyPath, expires)
		if err := storage.SaveSecrets(secrets, cfg.CrumbKeyPath, b); err != nil {
			return err
		}
		fmt.Printf("Successfully updated expiry for key: %s\n", keyPath)
		return nil
	}

	if expires != "" && cmd.Args().Len() == 1 && !exists {
		return fmt.Errorf("key '%s' does not exist, provide a value to create it", keyPath)
	}

	if exists {
		fmt.Printf("Key '%s' already exists.\n", keyPath)
		if !crypto.ConfirmOverwrite("key") {
			fmt.Println("Operation cancelled.")
			return nil
		}
		os.Stdout.Sync()
	}

	var value string
	if cmd.Args().Len() == 2 {
		value = cmd.Args().Get(1)
	} else {
		value, err = config.PromptForSecret("Enter secret value: ")
		if err != nil {
			return err
		}
	}

	if strings.TrimSpace(value) == "" {
		return fmt.Errorf("secret value cannot be empty")
	}

	if expires != "" {
		storage.SetSecretWithExpires(secrets, keyPath, value, expires)
	} else {
		storage.SetSecret(secrets, keyPath, value)
	}

	if err := storage.SaveSecrets(secrets, cfg.CrumbKeyPath, b); err != nil {
		return err
	}

	fmt.Printf("Successfully set key: %s\n", keyPath)
	return nil
}

// GetCommand handles the get command
func GetCommand(_ context.Context, cmd *cli.Command) error {
	var keyPath string
	if cmd.Bool("interactive") {
		picked, err := pickSecretPath(cmd)
		if err != nil {
			return err
		}
		keyPath = picked
	} else {
		if cmd.Args().Len() != 1 {
			return fmt.Errorf("usage: crumb get <key-path>")
		}
		keyPath = cmd.Args().Get(0)
	}
	maskValue := cmd.Bool("mask")
	exportFormat := cmd.Bool("export")
	shell := cmd.String("shell")

	if err := config.ValidateKeyPath(keyPath); err != nil {
		return err
	}

	cfg, b, err := resolveBackend(cmd)
	if err != nil {
		return err
	}

	secrets, err := storage.LoadSecrets(cfg.CrumbKeyPath, b)
	if err != nil {
		return err
	}

	entry, exists := storage.SecretExists(secrets, keyPath)
	if !exists {
		fmt.Println("Key not found.")
		return nil
	}

	if exportFormat {
		varName := storage.ExtractVarName(keyPath)
		switch shell {
		case "bash":
			quotedValue := storage.ShellQuoteValue(entry.Value)
			fmt.Printf("export %s=%s\n", varName, quotedValue)
		case "fish":
			quotedValue := storage.ShellQuoteValue(entry.Value)
			fmt.Printf("set -x -g %s %s\n", varName, quotedValue)
		default:
			return fmt.Errorf("unsupported shell format: %s (supported: bash, fish)", shell)
		}
		return nil
	}

	if maskValue {
		fmt.Println("****")
	} else {
		fmt.Printf("%s\n", entry.Value)
	}

	return nil
}

// InfoCommand shows metadata for a secret without revealing the value.
func InfoCommand(_ context.Context, cmd *cli.Command) error {
	var keyPath string
	if cmd.Bool("interactive") {
		picked, err := pickSecretPath(cmd)
		if err != nil {
			return err
		}
		keyPath = picked
	} else {
		if cmd.Args().Len() != 1 {
			return fmt.Errorf("usage: crumb info <key-path>")
		}
		keyPath = cmd.Args().Get(0)
	}

	if err := config.ValidateKeyPath(keyPath); err != nil {
		return err
	}

	cfg, b, err := resolveBackend(cmd)
	if err != nil {
		return err
	}

	secrets, err := storage.LoadSecrets(cfg.CrumbKeyPath, b)
	if err != nil {
		return err
	}

	entry, exists := storage.SecretExists(secrets, keyPath)
	if !exists {
		fmt.Println("Key not found.")
		return nil
	}

	updated := entry.Updated
	if updated == "" {
		updated = "(unknown)"
	}
	expires := entry.Expires
	if expires == "" {
		expires = "(none)"
	}

	fmt.Printf("Key:     %s\n", keyPath)
	fmt.Printf("Updated: %s\n", updated)
	fmt.Printf("Expires: %s\n", expires)

	return nil
}

// InitCommand handles the init command
func InitCommand(_ context.Context, _ *cli.Command) error {
	configFileName := ".crumb.yaml"

	if _, err := os.Stat(configFileName); err == nil {
		if !crypto.ConfirmOverwrite(fmt.Sprintf("Config file %s", configFileName)) {
			fmt.Println("Operation cancelled.")
			return nil
		}
	}

	defaultConfig := config.CreateDefaultCrumbConfig()

	if err := config.SaveCrumbConfig(defaultConfig, configFileName); err != nil {
		return err
	}

	fmt.Printf("Successfully created %s\n", configFileName)
	return nil
}

// DeleteCommand handles the delete command
func DeleteCommand(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 1 {
		return fmt.Errorf("usage: crumb delete <key-path>")
	}

	keyPath := cmd.Args().Get(0)

	if err := config.ValidateKeyPath(keyPath); err != nil {
		return err
	}

	cfg, b, err := resolveBackend(cmd)
	if err != nil {
		return err
	}

	secrets, err := storage.LoadSecrets(cfg.CrumbKeyPath, b)
	if err != nil {
		return err
	}

	if _, exists := storage.SecretExists(secrets, keyPath); !exists {
		fmt.Println("Key not found.")
		return nil
	}

	fmt.Printf("Type the key path to confirm deletion: ")
	reader := bufio.NewReader(os.Stdin)
	confirmation, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("failed to read confirmation: %w", err)
	}

	confirmation = strings.TrimSpace(confirmation)
	if confirmation != keyPath {
		fmt.Println("Confirmation failed. Deletion cancelled.")
		return nil
	}

	if !storage.DeleteSecret(secrets, keyPath) {
		fmt.Println("Key not found.")
		return nil
	}

	if err := storage.SaveSecrets(secrets, cfg.CrumbKeyPath, b); err != nil {
		return err
	}

	fmt.Printf("Successfully deleted key: %s\n", keyPath)
	return nil
}

// MoveCommand handles the move command
func MoveCommand(_ context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 2 {
		return fmt.Errorf("usage: crumb move <old-key-path> <new-key-path>")
	}

	oldKeyPath := cmd.Args().Get(0)
	newKeyPath := cmd.Args().Get(1)

	if err := config.ValidateKeyPath(oldKeyPath); err != nil {
		return fmt.Errorf("invalid old key path: %w", err)
	}
	if err := config.ValidateKeyPath(newKeyPath); err != nil {
		return fmt.Errorf("invalid new key path: %w", err)
	}

	cfg, b, err := resolveBackend(cmd)
	if err != nil {
		return err
	}

	secrets, err := storage.LoadSecrets(cfg.CrumbKeyPath, b)
	if err != nil {
		return err
	}

	if err := storage.MoveSecret(secrets, oldKeyPath, newKeyPath); err != nil {
		return err
	}

	if err := storage.SaveSecrets(secrets, cfg.CrumbKeyPath, b); err != nil {
		return err
	}

	fmt.Printf("Successfully moved key from %s to %s\n", oldKeyPath, newKeyPath)
	return nil
}

// computeEnvDiff compares current environment with new variables and returns a formatted diff string
func computeEnvDiff(newVars map[string]string) string {
	var added []string
	var modified []string

	currentEnv := make(map[string]string)
	for _, envVar := range os.Environ() {
		parts := strings.SplitN(envVar, "=", 2)
		if len(parts) == 2 {
			currentEnv[parts[0]] = parts[1]
		}
	}

	for key, newValue := range newVars {
		if currentValue, exists := currentEnv[key]; exists {
			if currentValue != newValue {
				modified = append(modified, key)
			}
		} else {
			added = append(added, key)
		}
	}

	sort.Strings(added)
	sort.Strings(modified)

	var parts []string
	for _, key := range added {
		parts = append(parts, "+"+key)
	}
	for _, key := range modified {
		parts = append(parts, "~"+key)
	}

	return strings.Join(parts, " ")
}

// LoadCommand handles loading and exporting secrets from a .crumb.yaml project configuration
func LoadCommand(_ context.Context, cmd *cli.Command) error {
	shell := cmd.String("shell")
	if shell == "" {
		shell = "bash"
	}

	cfg, b, err := resolveBackend(cmd)
	if err != nil {
		return err
	}

	secrets, err := storage.LoadSecrets(cfg.CrumbKeyPath, b)
	if err != nil {
		return err
	}

	configFile := cmd.String("file")
	environmentName := cmd.String("env")

	crumbConfig, err := config.LoadCrumbConfig(configFile)
	if err != nil {
		return err
	}

	envConfig, exists := crumbConfig.Environments[environmentName]
	if !exists {
		return fmt.Errorf("environment '%s' not found in %s", environmentName, configFile)
	}

	envVars, err := buildLoadEnvVars(secrets, envConfig)
	if err != nil {
		return err
	}

	if envConfig.Path != "" {
		comment := fmt.Sprintf("# Exported from %s (environment: %s)", envConfig.Path, environmentName)
		switch shell {
		case "bash":
			fmt.Println(comment)
		case "fish":
			fmt.Println(comment)
		}
	}

	return finalizeExport(shell, envVars)
}

// buildLoadEnvVars resolves an environment's config into env vars.
// Order (later wins): path -> remap (path vars only) -> keys -> env (literals).
func buildLoadEnvVars(secrets storage.SecretStore, envConfig config.EnvironmentConfig) (map[string]string, error) {
	envVars := make(map[string]string)
	sanitize := func(name string) string {
		return strings.ToUpper(strings.ReplaceAll(name, "-", "_"))
	}

	if envConfig.Path != "" {
		pathPrefix := strings.TrimSuffix(envConfig.Path, "/")
		for secretPath, secretValue := range storage.GetSecretsForPath(secrets, pathPrefix) {
			keyName := strings.TrimPrefix(secretPath, pathPrefix)
			keyName = strings.TrimPrefix(keyName, "/")
			keyName = sanitize(strings.ReplaceAll(keyName, "/", "_"))

			if keyName != "" {
				envVars[keyName] = secretValue
			}
		}
	}

	for originalKey, newKey := range envConfig.Remap {
		sanitizedOriginalKey := sanitize(originalKey)
		if value, exists := envVars[sanitizedOriginalKey]; exists {
			delete(envVars, sanitizedOriginalKey)
			envVars[sanitize(newKey)] = value
		}
	}

	for name, secretPath := range envConfig.Keys {
		entry, exists := storage.SecretExists(secrets, secretPath)
		if !exists {
			return nil, fmt.Errorf("keys.%s: secret %s not found", name, secretPath)
		}
		envVars[sanitize(name)] = entry.Value
	}

	for name, value := range envConfig.Env {
		envVars[sanitize(name)] = value
	}

	return envVars, nil
}

// ExportCommand handles exporting secrets directly from a given path
func ExportCommand(_ context.Context, cmd *cli.Command) error {
	var path string
	if cmd.Bool("interactive") {
		picked, err := pickSecretPath(cmd)
		if err != nil {
			return err
		}
		path = picked
	} else {
		if cmd.Args().Len() != 1 {
			return fmt.Errorf("usage: crumb export <path>")
		}
		path = cmd.Args().Get(0)
	}

	shell := cmd.String("shell")
	if shell == "" {
		shell = "bash"
	}

	cfg, b, err := resolveBackend(cmd)
	if err != nil {
		return err
	}

	secrets, err := storage.LoadSecrets(cfg.CrumbKeyPath, b)
	if err != nil {
		return err
	}

	envVars := make(map[string]string)

	isPathPrefix := strings.HasSuffix(path, "/")

	if isPathPrefix {
		pathPrefix := strings.TrimSuffix(path, "/")

		comment := fmt.Sprintf("# Exported from %s", pathPrefix)
		switch shell {
		case "bash":
			fmt.Println(comment)
		case "fish":
			fmt.Println(comment)
		}

		pathSecrets := storage.GetSecretsForPath(secrets, pathPrefix)
		for secretPath, secretValue := range pathSecrets {
			keyName := storage.ConvertPathToEnvVar(secretPath, pathPrefix)
			if keyName != "" {
				envVars[keyName] = secretValue
			}
		}
	} else {
		if entry, exists := storage.SecretExists(secrets, path); exists {
			comment := fmt.Sprintf("# Exported from %s", path)
			switch shell {
			case "bash":
				fmt.Println(comment)
			case "fish":
				fmt.Println(comment)
			}

			keyName := storage.ExtractVarName(path)
			if keyName != "" {
				envVars[keyName] = entry.Value
			}
		}
	}

	return finalizeExport(shell, envVars)
}

// finalizeExport prints the diff diagnostic and shell export statements for the collected env vars
func finalizeExport(shell string, envVars map[string]string) error {
	if len(envVars) == 0 {
		return fmt.Errorf("no secrets found to export")
	}

	diffStatus := computeEnvDiff(envVars)
	if diffStatus != "" {
		fmt.Fprintf(os.Stderr, "crumb: export %s\n", diffStatus)
	}

	var keys []string
	for key := range envVars {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	for _, key := range keys {
		value := envVars[key]
		switch shell {
		case "bash":
			quotedValue := storage.ShellQuoteValue(value)
			fmt.Printf("export %s=%s\n", key, quotedValue)
		case "fish":
			quotedValue := storage.ShellQuoteValue(value)
			fmt.Printf("set -x -g %s %s\n", key, quotedValue)
		}
	}

	return nil
}

// ImportCommand handles importing secrets from a .env file
func ImportCommand(_ context.Context, cmd *cli.Command) error {
	filePath := cmd.String("file")
	basePath := cmd.String("path")

	if filePath == "" {
		return fmt.Errorf("--file flag is required")
	}
	if basePath == "" {
		return fmt.Errorf("--path flag is required")
	}

	if err := config.ValidateKeyPath(basePath); err != nil {
		return fmt.Errorf("invalid path: %w", err)
	}

	envVars, err := storage.ParseEnvFile(filePath)
	if err != nil {
		return err
	}

	if len(envVars) == 0 {
		fmt.Println("No environment variables found in the .env file")
		return nil
	}

	cfg, b, err := resolveBackend(cmd)
	if err != nil {
		return err
	}

	secrets, err := storage.LoadSecrets(cfg.CrumbKeyPath, b)
	if err != nil {
		return err
	}

	basePath = strings.TrimSuffix(basePath, "/")

	var conflicts []string
	var newKeys []string

	for envKey := range envVars {
		fullKeyPath := basePath + "/" + envKey

		if _, exists := storage.SecretExists(secrets, fullKeyPath); exists {
			conflicts = append(conflicts, fullKeyPath)
		} else {
			newKeys = append(newKeys, fullKeyPath)
		}
	}

	fmt.Printf("Found %d environment variables in %s\n", len(envVars), filePath)
	if len(newKeys) > 0 {
		fmt.Printf("New keys to import: %d\n", len(newKeys))
	}
	if len(conflicts) > 0 {
		fmt.Printf("Existing keys that will be updated: %d\n", len(conflicts))
		for _, key := range conflicts {
			fmt.Printf("  - %s\n", key)
		}
	}

	if len(conflicts) > 0 {
		fmt.Print("Continue with import? This will overwrite existing keys. (y/n): ")
		reader := bufio.NewReader(os.Stdin)
		response, err := reader.ReadString('\n')
		if err != nil {
			return fmt.Errorf("failed to read input: %w", err)
		}
		response = strings.TrimSpace(strings.ToLower(response))
		if response != "y" && response != "yes" {
			fmt.Println("Import cancelled.")
			return nil
		}
	}

	importedCount := 0
	for envKey, envValue := range envVars {
		fullKeyPath := basePath + "/" + envKey
		storage.SetSecret(secrets, fullKeyPath, envValue)
		importedCount++
	}

	if err := storage.SaveSecrets(secrets, cfg.CrumbKeyPath, b); err != nil {
		return err
	}

	fmt.Printf("Successfully imported %d secrets from %s to %s\n", importedCount, filePath, basePath)
	return nil
}

// Helper functions

func getProfile(cmd *cli.Command) string {
	return cmd.String("profile")
}
