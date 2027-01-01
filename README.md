<p align="center">
  <img src="assets/hero.svg" alt="crumb: encrypted secrets, held quietly" width="100%">
</p>

# Crumb - Secret Management Tool

`crumb` is a command line tool designed to securely store, manage, and export API keys and secrets for developers. It uses post-quantum `age` encryption, storing secrets in a local encrypted file that can be synced across machines via a self-hosted `crumbd` server.

`crumb` is inspired by tools such as:

- [Hashicorp Vault](https://www.hashicorp.com/en/products/vault)
- [Teller](https://github.com/tellerops/teller)
- [Gopass](https://github.com/gopasspw/gopass)
- [Sops](https://github.com/getsops/sops)
- [Direnv](https://direnv.net/)
- [SecretSpec](https://devenv.sh/blog/2025/07/21/announcing-secretspec-declarative-secrets-management/)
- [Fnox](https://github.com/jdx/fnox)
- [Scrt](https://scrt.run/)
- [Chezmoi](https://www.chezmoi.io/user-guide/password-managers/)

but, designed for the non-enterprise developer without access to a cloud Secrets Manager, raft storage, etc. Crumb was born out of the need to be able to load secrets without leaving ecrets unencrypted on disk.

## How it works
crumb keeps all your secrets inside a single file encrypted with a post-quantum [age](https://age-encryption.org) key, `crumb.key`.

When getting on your secrets, crumb loads the file into memory, decrypts the payload, creates, retrieves or updates secrets, and, if necessary, encrypts the changes back to the store. Each secret is referenced by a path.

## Quick Start

```bash
# 1. Install crumb
kelp add crhuber/crumb --install

# 2. Initialize your secret store (generates your crumb.key)
crumb setup

# 3. Store a secret
crumb set /myapp/api_key
# Enter secret value: [hidden]

# 4. Retrieve it
crumb get /myapp/api_key

# 5. Export secrets as environment variables
eval "$(crumb export /myapp)"

# 6. List keys
crumb ls
```

## Features

- **Post-Quantum Encryption**: Your secrets file is encrypted with a native `age` key
- **Multi-machine Sync**: Sync encrypted secrets between machines via a self-hosted `crumbd` server (`crumb sync`)
- **Bulk Export**: Exports multiple secrets from an entire path like `/myapp/dev/`
- **Multi-Profile Support**: Manage separate secret stores for work, personal, or different projects
- **.env Import**: Import multiple secrets from `.env` files
- **Interactive Selection**: Fuzzy finder for picking secrets with `-i` flag on `get`, `info`, and `export`
- **Shell Integration**: Automatic secret loading with shell hooks (bash, zsh, fish)

## Installation

1. Download and add binary to $PATH from https://github.com/crhuber/crumb/releases

OR

2. Use [kelp](https://github.com/crhuber/kelp)

```bash
kelp add crhuber/crumb --install
```

## Usage

### Setup Command

The `setup` command initializes the secure storage backend for a specific profile.

```bash
crumb setup [--profile <profile-name>]
```

#### Prerequisites

Setup asks for an SSH key pair, which is only used to log in to a `crumbd` sync server. If you don't have them, create them with:

```bash
# For Ed25519 keys (recommended)
ssh-keygen -t ed25519 -C "your_email@example.com"
```

#### Your crumb key

Setup generates the key that encrypts your vault at `~/.config/crumb/crumb.key` (`crumb-<profile>.key` for other profiles). If that file already exists, for example because you copied it from another machine, setup uses it instead.

- **Back it up**, for example in a password manager. If you lose every copy, your secrets can't be recovered.
- **Keep it private.** It has no passphrase, so anyone with this file and a copy of your vault can read every secret. Pushing `~/.config` to a dotfiles repo would leak both together, and pasting the key into a chat leaves it in the message history.

#### Example Setup Sessions

**Default setup:**
```bash
$ crumb setup
```

**Setup with non default profile**
```bash
$ crumb --profile work setup
```


### Set Command

The `set` command adds or updates a secret key-value pair. The value is entered securely on a new line and is not echoed to the terminal or stored in shell history.

```bash
crumb set <key-path> [value] [--expires <RFC3339>]
```


#### Example Usage

```bash
# Add a new secret
$ crumb set /myapp/api_key
Enter secret value: [secret not shown]
Successfully set key: /myapp/api_key

# Set with an expiry date
$ crumb set /myapp/api_key sk_live_abc123 --expires 2026-12-31

# Update an existing secret (with confirmation)
$ crumb set /myapp/api_key
Key '/myapp/api_key' already exists.
key already exists. Overwrite? (y/n): y
Enter secret value: [secret not shown]
Successfully set key: /myapp/api_key
```


### List Command

The `ls` command lists all stored secret keys, optionally filtered by path.

```bash
crumb ls [path] [--long]
```


#### Example Usage

```bash
# List all secrets
$ crumb ls
/myapp/dev/api_key

# Filter by path prefix
$ crumb ls /myapp
/myapp/api_key
/myapp/secret

# Show metadata (updated, expires) in table format
$ crumb ls -l
KEY                    UPDATED               EXPIRES
/myapp/api_key         2026-05-01T10:30:00Z  (none)
/myapp/secret          2026-05-01T10:30:00Z  2026-12-31T00:00:00Z
```


### Get Command

The `get` command retrieves a secret by its key path.

```bash
crumb get <key-path> [--mask] [--export] [--shell=bash|fish] [-i]
```


#### Example Usage

```bash
# Interactively pick a secret with fuzzy finder
$ crumb get -i

# Get a secret
$ crumb get /myapp/api_key
secret123

# Get a secret masked
$ crumb get /myapp/api_key --mask
****

# Export a secret for bash sourcing
$ crumb get /myapp/api_key --export
export API_KEY=secret123

# Export a secret for fish shell
$ crumb get /myapp/api_key --export --shell fish
set -x API_KEY secret123

# Source the export directly in bash
$ eval "$(crumb get /myapp/api_key --export)"
$ echo $API_KEY
secret123
```

#### Variable Name Conversion

When using the `--export` flag, the key path is automatically converted to a valid environment variable name:

- Leading slash (`/`) is removed
- Remaining slashes (`/`) are converted to underscores (`_`)
- Hyphens (`-`) are converted to underscores (`_`)
- The result is converted to uppercase

Examples:
- `/myapp/my-service/auth-token` → `AUTH_TOKEN`


#### Shell Integration

The `--export` flag makes it easy to integrate secrets into shell scripts and workflows:

**Bash:**
```bash
# Source a single secret
eval "$(crumb get /myapp/key --export)"
echo "Key: $KEY"

# Source multiple secrets in a script
#!/bin/bash
eval "$(crumb get /myapp/  --export)"
```

**Fish:**
```fish
# Source a single secret
eval (crumb get /myapp/key --export --shell fish)

# Source multiple secrets
eval (crumb get /myapp/ --export --shell fish)
```

### Init Command

The `init` command creates a YAML configuration file in the current project directory.

```bash
crumb init
```

#### Example Usage

```bash
# Create a new .crumb.yaml file
$ crumb init
Successfully created .crumb.yaml

#### Default Configuration Structure

The created `.crumb.yaml` file contains:

```yaml
version: "1.0"
environments:
  default:
    path: ""
    remap: {}
    env: {}
    keys: {}
```

This structure allows you to configure multiple environments, each with:
- `path`: Load every secret under this path. Must end with `/` (e.g., `/myapp/dev/`)
- `remap`: Rename variables that came from `path`
- `env`: Literal string values (never resolved as secrets)
- `keys`: Load individual secrets from any path, by full secret path

You can add additional environments for different deployment contexts:

```yaml
version: "1.0"
environments:
  default:
    path: "/myapp/dev/"
    remap: {}
    env: {}
  production:
    path: "/myapp/prod/"
    remap: {}
    env: {}
```

```bash
export MY_KEY=******
```


### Delete Command

The `delete` command deletes a secret key-value pair from the encrypted file.

```bash
crumb delete <key-path>
```

#### Example Usage

```bash
# Delete a secret (with confirmation)
$ crumb delete /myapp/dev/api_key
Type the key path to confirm deletion: /myapp/dev/api_key
Successfully deleted key: /myapp/dev/api_key
```

### Move Command

The `move` (or `mv`) command renames a secret key to a new path, preserving its value. This is useful for reorganizing or refactoring your secret key structure without losing data.

```bash
crumb move <old-key-path> <new-key-path>
# or using the alias
crumb mv <old-key-path> <new-key-path>
```


### Info Command

The `info` command shows metadata for a secret without revealing its value.

```bash
crumb info <key-path> [-i]
```

#### Example Usage

```bash
# Interactively pick a secret to inspect
$ crumb info -i

$ crumb info /myapp/api_key
Key:     /myapp/api_key
Updated: 2026-05-01T10:30:00Z
Expires: (none)
```

### Import Command

The `import` command allows you to import multiple secrets from a `.env` file into your encrypted storage. This is particularly useful when migrating from `.env` files to Crumb or when setting up a new project with existing environment variables.

```bash
crumb import --file <path-to-env-file> --path <destination-path>
```

#### .env File Format Support

The import command supports standard `.env` file formats:

```bash
# Comments are ignored
API_KEY=secret123
DATABASE_URL="postgresql://localhost:5432/mydb"
DEBUG=true
```

#### Example Usage

**Basic import:**
```bash
# Import to /myapp/dev path
$ crumb import --file .env --path /myapp/dev/

# Verify the imported secrets
$ crumb ls /myapp/dev/
```

**Using with different profiles:**
```bash
# Import to work profile
$ crumb --profile work import --file work.env --path /work/secrets/
```

### Storage Management Commands

The `storage` command provides subcommands to manage storage file paths for profiles.

#### Storage Set

Set the storage file path for the current profile:

```bash
crumb storage set <path> [--profile <profile-name>]
```

Example:
```bash
# Set storage path for work profile
$ crumb --profile work storage set ~/.config/crumb/work-vault.age

# Set storage path for default profile
$ crumb storage set ~/personal-vault.age
```

#### Storage Get

Show the current storage file path for the current profile:

```bash
crumb storage get [--profile <profile-name>]
```

Example:
```bash
# Check storage path for work profile
$ crumb --profile work storage get
Storage: /Users/username/.config/crumb/work-vault.age (profile: work)

# Check storage path for default profile
$ crumb storage get
Storage: /Users/username/.config/crumb/vault.age (profile: default)

```

#### Storage Clear

Clear the storage file path for the current profile (reverts to default):

```bash
crumb storage clear [--profile <profile-name>]
```

Example:
```bash
# Clear custom storage path for work profile
$ crumb --profile work storage clear
Storage path cleared for profile: work (using default)
```

### Sync Commands

The `sync` command group syncs a profile's secrets with a self-hosted [`crumbd`](crumbd/README.md) server, so the same profile can be used from multiple machines. See [crumbd's README](crumbd/README.md#how-sync-works) for how conflicts are resolved. All machines sharing a profile need the same `crumb.key`, so copy it over a secure channel such as `scp` before running `sync init` on a new machine. It is never sent to the server. SSH keys are only used to log in, so each machine can have its own.

#### Sync Init

Configure the current profile to sync with a server — either creating a brand-new vault, or joining one that already exists via an invite token:

```bash
crumb sync init --server <url> [--invite <token>] [--profile <profile-name>]
```

| Flag | Required | Description |
|---|---|---|
| `--server` | yes | The `crumbd` server URL, e.g. `https://sync.example.com` |
| `--invite` | no | An invite token from `crumb sync invite` on another machine. Omit to create a new vault instead. |

Example — first machine, creating a new vault (and pushing any secrets it already has as the starting point):
```bash
$ crumb sync init --server https://sync.example.com
Created new vault 43cd2c16-ee52-41ea-b62e-926934e9272f and registered this device as owner.
Synced.
Now at version 1.
```

Example — second machine, joining that vault:
```bash
$ crumb sync init --server https://sync.example.com --invite 43cd2c16-ee52-41ea-b62e-926934e9272f.vzTKUHZ...
Joined vault 43cd2c16-ee52-41ea-b62e-926934e9272f.
Synced (merged remote changes).
Now at version 1.
```

#### Sync Invite

Mint a one-time invite token for adding another machine to the current profile's vault:

```bash
crumb sync invite [--max-uses <n>] [--ttl <duration>] [--profile <profile-name>]
```

| Flag | Default | Description |
|---|---|---|
| `--max-uses` | `1` | How many times the invite can be used |
| `--ttl` | `15m` | How long the invite stays valid, e.g. `15m`, `1h` |

Example:
```bash
$ crumb sync invite
Invite (expires 2026-08-19T09:29:04Z, max 1 use(s)):

  43cd2c16-ee52-41ea-b62e-926934e9272f.vzTKUHZumzW7OOg+Vd16v00j7JvUDdTZskMc2zBNyJQ=

On the other machine, run:
  crumb sync init --server https://sync.example.com --invite 43cd2c16-ee52-41ea-b62e-926934e9272f.vzTKUHZumzW7OOg+Vd16v00j7JvUDdTZskMc2zBNyJQ=
```

#### Sync Status

Show this profile's sync configuration and whether it's up to date, without changing anything:

```bash
crumb sync status [--profile <profile-name>]
```

Example:
```bash
$ crumb sync status
Profile:    default
Server:     https://sync.example.com
Vault ID:   43cd2c16-ee52-41ea-b62e-926934e9272f
Device ID:  a301c633-368f-42e6-8f3d-3d20b0ebca67
Last sync:  2026-08-19T09:13:56Z (local version 1)
Remote version: 1
Up to date.
```

#### Sync

Push local changes, pull remote changes, and merge if anyone else has synced since this machine's last sync:

```bash
crumb sync [--profile <profile-name>]
```

Example:
```bash
$ crumb sync
Synced (merged, 1 key(s) changed on both sides — newest write won):
  /shared/key
Now at version 11.
```

## Profile Management

### Multiple Profiles

You can maintain separate secret stores for different contexts (work, personal, projects):

```bash
# Set up different profiles
crumb --profile work setup

# Add secrets to different profiles
crumb --profile work set /myapp/key
# Enter "work-secret" when prompted

# List secrets by profile
crumb --profile work ls

# Set default profile via environment variable
export CRUMB_PROFILE=work
crumb ls  # Lists work profile secrets
```

### Load Command

The `load` command exports secrets as shell-compatible environment variable assignments, driven by a `.crumb.yaml` project configuration file.

```bash
crumb load [-f config-file] [--env environment] [--shell=bash|fish] [--profile <profile-name>]
```

#### Example Usage

First, create a `.crumb.yaml` configuration file:

```yaml
version: "1.0"
environments:
  default:
    path: "/myapp/dev/"
    remap: {}
    env: {}
```

Then load the secrets:

```bash
# Load default environment
$ crumb load

# Load staging environment
$ crumb load --env staging

# Load for fish shell
$ crumb load --shell fish

# Use a custom config file
$ crumb load -f my-project.yaml

# Use custom config file
$ crumb load --file my-project.yaml --shell fish

# Load from work profile
$ crumb load --profile work

# Use environment variable for profile
$ CRUMB_PROFILE=work crumb load --shell=fish

# Source the output directly
$ eval "$(crumb load)"
```

#### Remapping Keys

You can change what finally gets exported to shell by using the `remap` section within an environment:

```yaml
version: "1.0"
environments:
  default:
    path: "/myapp/dev/"
    remap:
      "FROM": "TO"
```

For example:
```yaml
version: "1.0"
environments:
  default:
    path: "/myapp/dev/"
    remap:
      "SOME_SECRET_KEY": "MY_KEY"
```
will result in SOME_SECRET_KEY being exported as MY_KEY

`remap` only applies to variables loaded from `path`, not to `keys` or `env`.

#### Loading Specific Secrets (`keys`)

Use `keys` to load individual secrets from any path, including paths outside `path`. Each entry maps a variable name to a full secret path:

```yaml
version: "1.0"
environments:
  default:
    path: "/myapp/dev/"
    keys:
      API_KEY: "/shared/API_KEY"
      STRIPE_KEY: "/payments/STRIPE_KEY"
```

`keys` works with or without `path`. If you only need a few secrets from a broad path, prefer `keys`. Everything under `path` gets exported into your shell and inherited by every process you start from it.

If a `keys` secret doesn't exist, `crumb load` fails and exports nothing.

#### Setting Literal Values (`env`)

Use `env` to export plain values that aren't secrets:

```yaml
environments:
  default:
    ...
    env:
      LOG_LEVEL: "info"
```

`env` values are always literal. `CONFIG_DIR: "/etc/app"` exports the string `/etc/app`.

#### Precedence

Later steps win: `path` → `remap` → `keys` → `env`. Defining the same variable in both `keys` and `env` is a config error.


### Export Command

The `export` command exports secrets from a specific path directly, without requiring a `.crumb.yaml` file.

```bash
crumb export <secret-path> [--shell=bash|fish] [--profile <profile-name>] [-i]
```

#### Example Usage

```bash
# Export a single secret
$ crumb export /myapp/dev/api_key

# Export all secrets under a path (trailing slash)
$ crumb export /myapp/dev/

# Export with fish shell format
$ crumb export /myapp/dev/ --shell fish

# Use with a different profile
$ crumb export /myapp/dev/ --profile work

# Source directly into shell
$ eval "$(crumb export /myapp/dev/)"

# Pick a secret path interactively with a fuzzy finder
$ crumb export -i
```

**Path to Variable Name Conversion**:
- Only the final segment (actual secret name) is used, intermediate path segments are ignored
- Hyphens in the secret name are converted to underscores, and the result is uppercase

### Copy Command

The `copy` (alias `cp`) command copies secrets from a path directly to an external provider. It currently supports GitHub Actions repository secrets by wrapping the `gh` CLI, which must be installed and authenticated (`gh auth login`).

```bash
crumb copy <secret-path> <destination> [--provider github] [--yes|-y]
```

#### Example Usage

```bash
# Copy a single secret to a GitHub repo's Actions secrets
$ crumb copy /myapp/dev/api_key owner/repo --provider github

# Copy all secrets under a path (trailing slash) — prompts for confirmation
$ crumb copy /myapp/dev/ owner/repo --provider github
```

### Hook Command

The `hook` command generates shell integration scripts that automatically load secrets when you enter a directory containing a `.crumb.yaml` file. This provides seamless, automatic environment variable management similar to direnv.

```bash
crumb hook <shell>
```

Supported shells:
- `bash`
- `zsh`
- `fish`

#### Setup Instructions

Add the following to your shell's configuration file:

**Bash** (`~/.bashrc` or `~/.bash_profile`):
```bash
eval "$(crumb hook --shell bash)"
```

**Zsh** (`~/.zshrc`):
```bash
eval "$(crumb hook --shell zsh)"
```

**Fish** (`~/.config/fish/config.fish`):
```fish
crumb hook --shell fish | source
```

#### How It Works

Once the hook is installed:

1. When you enter a directory containing a `.crumb.yaml` file, the hook automatically runs `crumb load`
2. The secrets defined in `.crumb.yaml` are loaded as environment variables
3. When you leave the directory, the environment variables remain (they are not automatically unloaded)

#### Example Workflow

```bash
# 1. Create a project with secrets
$ mkdir myapp && cd myapp
$ crumb init

# 2. Edit .crumb.yaml to configure your secrets
$ cat > .crumb.yaml << EOF
version: "1.0"
environments:
  default:
    path: "/myapp/dev/"
    env: {}
    remap: {}
EOF

# 3. Add some secrets to crumb
$ crumb set /myapp/dev/API_KEY
Enter secret value: ********

$ crumb set /myapp/dev/DATABASE_URL
Enter secret value: ********

# 4. With the hook installed, cd into the directory
$ cd myapp
# Secrets are automatically loaded!

$ echo $API_KEY
your-api-key-value

$ echo $DATABASE_URL
your-database-url
```

#### Notes

- The hook checks for `.crumb.yaml` in the current directory only (not parent directories)
- Errors from `crumb load` are silently suppressed (redirected to `/dev/null`)
- The hook preserves the exit status of the previous command (important for bash prompt functions)
- For bash/zsh, the hook runs on each prompt display and directory change
- For fish, the hook runs on PWD changes and prompt events


## Configuration


`~/.config/crumb/config.yaml` - Stores profile configurations with key paths and storage locations. `crumb_key_path` is the key that encrypts the vault; the SSH key paths are only used to log in to `crumbd`.

**Multi-profile structure:**
```yaml
profiles:
  default:
    crumb_key_path: ~/.config/crumb/crumb.key
    public_key_path: ~/.ssh/id_ed25519.pub
    private_key_path: ~/.ssh/id_ed25519
    storage:
      local:
        path: ~/.config/crumb/secrets
  work:
    crumb_key_path: ~/.config/crumb/crumb-work.key
    public_key_path: ~/.ssh/work.pub
    private_key_path: ~/.ssh/work
    storage:
      local:
        path: ~/.config/crumb/work-secrets
```

### Storage Files

Each profile has its own encrypted storage file:
- Default profile: `~/.config/crumb/secrets` (unless customized)
- Named profiles: Configurable per profile (e.g., `~/.config/crumb/work-secrets`)

### Migrating from SSH-encrypted vaults

Older versions encrypted vaults with your SSH key. SSH keys [aren't safe against future quantum computers](https://age-encryption.org/pq-warning), so crumb now encrypts with its own key, `crumb.key`, and only uses SSH keys to log in to `crumbd`. Existing vaults must be converted once, using the [`age`](https://github.com/FiloSottile/age) CLI v1.4.0 or later.

1. Run `crumb sync` on every machine with the old version, then stop using crumb until you're done.
2. On one machine, convert the vault (adjust the paths to match your `config.yaml`):

   ```bash
   cd ~/.config/crumb
   umask 077    # keep new files readable only by you
   cp vault.age vault.age.bak
   age-keygen -o crumb.key
   age -d -i ~/.ssh/id_ed25519 vault.age.bak | age -e -i crumb.key -o vault.new
   age -d -i crumb.key vault.new | wc -c    # must not be 0
   mv vault.new vault.age
   ```

3. Install the new crumb, add `crumb_key_path: ~/.config/crumb/crumb.key` to the profile in `config.yaml`, and check that `crumb ls` lists everything.
4. If you sync: remove the profile's `sync` section from `config.yaml`, then run `crumb sync init --server <url>` to create a new server vault from the converted one.
5. On each other machine: install the new crumb, copy `crumb.key` over with `scp`, set `crumb_key_path`, move the old `vault.age` aside, remove the `sync` section, and join with `crumb sync init --server <url> --invite <token>`.
6. Once every machine works, delete the `.bak` files, the old server vault and old backups. This can't be undone.

Old copies stay readable with your SSH key. If one may have leaked (for example in a server backup or a dotfiles repo), rotate the secrets in it.

### User Preferences

`~/.config/crumb/crumb.toml` - Optional TOML configuration file for user preferences.

**Shell configuration:**
```toml
shell = "bash". # Supported values: "bash", "fish", "zsh". Default: "bash"
mask_values = true
```

**Priority order for shell configuration:**
1. Command-line flag (e.g., `crumb hook --shell fish`)
2. TOML config file (`~/.config/crumb/crumb.toml`)
3. Default value (`bash`)

## Development

This project uses [Task](https://taskfile.dev/) for build automation. Common tasks:

- `task test` - Run all tests
- `task test-coverage` - Run tests with coverage report
- `task bench` - Run benchmark tests
- `task build` - Build the application
- `task ci` - Run CI pipeline
- `task clean` - Clean build artifacts
- `task --list` - Show all available tasks


## Contributing
If you find bugs, please open an issue first.
