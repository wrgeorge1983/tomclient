# tomclient

A CLI client and Go library for the [Tom Smykowski](https://github.com/wrgeorge1983/tom) network automation broker service.

Authenticate with OAuth, API keys, or no auth, then execute commands on network devices or export inventory.

Works on Linux, macOS, and Windows. On Windows, place `tomclient.exe` somewhere on your `PATH` (or add its folder to `PATH`).

## Using as a Library

The `tomapi` package can be imported into other Go projects without pulling in CLI dependencies. See **[LIBRARY.md](LIBRARY.md)** for full documentation and examples.

Quick example:
```go
import "github.com/wrgeorge1983/tomclient/tomapi"

client := tomapi.NewClientWithAPIKey("https://tom.example.com", "your-api-key")
devices, err := client.GetInventory("")
```

## Installation

- Download a release binary for Linux, macOS, or Windows and place it on your `PATH`.
  - Windows: use `tomclient.exe` and add its folder to `PATH`.
- Or build from source:

```bash
go build
```

## Quick Start

### With No Authentication (scary!)

```bash
export TOM_API_URL=http://localhost:8020
export TOM_AUTH_MODE=none

tomclient device router1 "show version"
```

### With API Key

```bash
export TOM_API_URL=http://localhost:8020
export TOM_AUTH_MODE=api_key
export TOM_API_KEY=your-secret-key

tomclient device router1 "show version"
```

### With OAuth

See [Authentication Modes - OAuth (JWT)](#oauth-jwt) below.

## Commands

### Inventory Cache

List and cache device hostnames for fast lookups and shell autocomplete:

```bash
# List all devices (auto-fetches and caches)
tomclient inventory

# Force refresh from API
tomclient inventory --refresh

# Filter by prefix
tomclient inventory --prefix=router

# Output in hosts file format
tomclient inventory --hostfile

# Update hosts file with device entries (requires sudo/Administrator)
sudo tomclient inventory --update-hosts

# Clear cache
tomclient inventory clear
```

The inventory cache:
- Stored in `~/.tom/inventory_cache.json`
- Default TTL: 1 hour (configurable via `TOM_CACHE_TTL`)
- Automatically refreshed when expired
- Used for device name autocomplete

Hosts file integration:
- Creates managed block in hosts file (`/etc/hosts` on Linux/macOS, `C:\\Windows\\System32\\drivers\\etc\\hosts` on Windows)
- Maps device names to IP addresses from inventory
- Updates are atomic (writes to temp file, then renames)
- Preserves existing entries outside managed block

### Authentication (when using oAuth)

```bash
# Login with oAuth
tomclient auth login

# Check authentication status
tomclient auth status

# Logout (clear stored token)
tomclient auth logout
```

### Run Commands

Run commands on a device and print what it answers:

```bash
tomclient run <device> <command>... [flags]

# Examples
tomclient run router1 "show version"
tomclient run 192.0.2.1 "show clock" "show ip bgp summary"
tomclient run fw1 "configure" "show template" -t 120 > template.txt
tomclient run router1 "clear counters" "y"
tomclient run 192.0.2.9 "show version" --driver cisco_ios --credential default
```

- The device is a name from inventory, in any case, or an IP address. A host that is not in inventory needs `--driver` and `--credential`.
- With `--resolve` the device is a DNS name. See [DNS Names](#dns-names).
- The commands run in order, in one session. A command can change the mode for the ones after it. When a command asks for confirmation, the next one is sent as the answer.
- Output always comes from the device, never from Tom's cache, and commands are never retried.
- Only output goes to stdout. With more than one command, each output has a `### command ###` line above it.

**Flags:**
- `-t, --timeout int` - Seconds the commands may take in all, including connecting (default: 60)
- `--driver string` - Use this driver instead of the one in inventory
- `--credential string` - Log in with this credential instead of the one in inventory

**Exit status:** 0 when every command ran, 1 when not, 2 when there was no result in time and the commands may still run. A command that the device rejects still ran.

Finding devices by address or in any case, `--driver`, `--credential`, and answering confirmations need Tom 1.4.17 or later.

### DNS Names

By default tomclient sends a device name to Tom as it is. With `--resolve` it looks the name up in DNS on this machine first, and sends the address:

```bash
tomclient run router1.example.com "show version" --resolve
```

This applies to `run`, `device` and `grep --devices`. To make it the default for a profile, set `"resolve_dns": true` in its file, or set `TOM_RESOLVE_DNS=true`. `--resolve=false` turns it off for one call, for a device that is only known by its inventory name.

There is no fallback from one to the other. A name that does not resolve, or that has more than one address, is an error.

### Device Commands

Run a single command, with control over caching, credentials and output format:

```bash
tomclient device <device-name> <command> [flags]

# Examples
tomclient device router1 "show version"
tomclient device switch1 "show interface" --timeout=30
tomclient device router2 "show ip route" --raw
```

**Flags:**
- `-t, --timeout int` - Seconds the command may take, including connecting (default: 10)
- `-w, --wait` - Wait for command completion (default: true)
- `-r, --raw` - Return raw output (default: true)
- `-u, --username string` - Override username
- `-p, --password string` - Override password

### Export Inventory

Export device inventory from Tom API:

```bash
tomclient export [flags]

# Examples
tomclient export                          # All devices, pretty JSON
tomclient export --filter=routers         # Filtered devices
tomclient export --output=json            # Compact JSON
```

**Flags:**
- `-f, --filter string` - Filter name (optional)
- `-o, --output string` - Output format: `json` or `pretty` (default: pretty)

### Hosts File Management (Linux/macOS/Windows)

Automatically populate your system hosts file with device names from inventory:

```bash
# Preview hostfile format
tomclient inventory --hostfile

# Update hosts file (requires sudo/Administrator)
sudo tomclient inventory --update-hosts

# Windows (run terminal as Administrator)
tomclient inventory --update-hosts

# Update with filtered devices
sudo tomclient inventory --prefix=prod --update-hosts
```

The managed block in the hosts file looks like:
```
# BEGIN tomclient managed block
# This section is automatically managed by tomclient
# Do not edit manually - changes will be overwritten
192.168.1.1    router1
192.168.1.2    router2
192.168.2.1    switch1
# END tomclient managed block
```

**Features:**
- Safe updates (atomic write via temp file)
- Preserves existing entries
- Clearly marked managed section
- Can be run repeatedly to update
- Linux/macOS: Sudo-aware; uses your config/cache even when run with `sudo`
- Windows: Run Terminal/PowerShell as Administrator to update `C:\\Windows\\System32\\drivers\\etc\\hosts`

**Note:**
- Linux/macOS: When using `sudo`, tomclient detects the original user and uses their config directory (`~/.tom/`), so authentication and cache work seamlessly.
- Windows: Run as Administrator when updating the hosts file. Config and cache live under `%USERPROFILE%\.tom\`.

## Configuration

### Config File (Recommended)

Store settings in `~/.tom/config.json` (Windows: `%USERPROFILE%\.tom\config.json`):

**Standard OIDC Provider (Duo, Okta, Keycloak, etc.):**
```json
{
  "api_url": "http://localhost:8020",
  "auth_mode": "jwt",
  "oauth_provider": "oidc",
  "oauth_client_id": "your-client-id",
  "oauth_discovery_url": "https://your-provider/.well-known/openid-configuration"
}
```

**Google Provider:**
```json
{
  "api_url": "http://localhost:8020",
  "auth_mode": "jwt",
  "oauth_provider": "google",
  "oauth_client_id": "xxx.apps.googleusercontent.com",
  "oauth_client_secret": "GOCSPX-xxxxx",
  "oauth_discovery_url": "https://accounts.google.com/.well-known/openid-configuration"
}
```

### Override Config Location

```bash
# Via flag
tomclient --config-dir=/path/to/config auth status

# Via environment variable
export TOM_CONFIG_DIR=/path/to/config
tomclient auth status
```

**Sudo Behavior:** When running with `sudo`, tomclient automatically detects the original user (via `SUDO_USER` environment variable) and uses their config directory. This means authentication and cached inventory work correctly even when elevated privileges are needed (e.g., for `--update-hosts`).

### Configuration Precedence

Settings are loaded in this order (later overrides earlier):

1. **Config file** (`~/.tom/config.json`) - Primary configuration
2. **Environment variables** (`TOM_*`) - Override config file
3. **Command-line flags** - Override both

### Environment Variables

Environment variables can override config file settings:

| Variable | Default | Description |
|----------|---------|-------------|
| `TOM_API_URL` | `http://localhost:8000` | Tom API server URL |
| `TOM_AUTH_MODE` | `none` | Auth mode: `none`, `api_key`, or `jwt` |
| `TOM_API_KEY` | - | API key (for `api_key` mode) |
| `TOM_OAUTH_PROVIDER` | `oidc` | OAuth provider: `oidc`, `google`, or `microsoft` |
| `TOM_OAUTH_CLIENT_ID` | - | OAuth client ID (for `jwt` mode) |
| `TOM_OAUTH_CLIENT_SECRET` | - | OAuth client secret (required for Google only) |
| `TOM_OAUTH_DISCOVERY_URL` | - | OIDC discovery URL (for `jwt` mode) |
| `TOM_OAUTH_REDIRECT_PORT` | `8899` | OAuth callback port |
| `TOM_OAUTH_SCOPES` | `openid email profile` | OAuth scopes |
| `TOM_CONFIG_DIR` | `~/.tom` | Config directory path |
| `TOM_RESOLVE_DNS` | `false` | Look device names up in DNS and send Tom the address |
| `TOM_CACHE_TTL` | `1h` | Inventory cache TTL (duration: 30m, 2h, etc.) |

### Global Flags

Available on all commands:

- `-a, --api-url string` - Tom API server URL
- `--config-dir string` - Config directory path
- `--profile string` - Configuration profile to use instead of the active one (or set `TOM_PROFILE`)
- `--resolve` - Look the device name up in DNS here, and give Tom its address
- `-h, --help` - Help for command

## Authentication Modes

### None (Default)

No authentication. Use when Tom API runs with `TOM_CORE_AUTH_MODE=none`.

```bash
export TOM_AUTH_MODE=none
```

### API Key

Static key authentication. Key sent in `X-API-Key` header.

```bash
export TOM_AUTH_MODE=api_key
export TOM_API_KEY=your-secret-key
```

### OAuth (JWT)

OAuth 2.0 with PKCE. Supports multiple providers:
- **Standard OIDC** (Duo, Okta, Keycloak, Auth0) - No client secret required
- **Google** - Requires client secret
- **Microsoft** (Entra ID / Azure AD) - No client secret required (public client)

**config.json (standard OIDC):**
```json
{
  "auth_mode": "jwt",
  "oauth_provider": "oidc",
  "oauth_client_id": "your-client-id",
  "oauth_discovery_url": "https://provider/.well-known/openid-configuration"
}
```

**config.json (Google):**
```json
{
  "auth_mode": "jwt",
  "oauth_provider": "google",
  "oauth_client_id": "xxx.apps.googleusercontent.com",
  "oauth_client_secret": "GOCSPX-xxxxx",
  "oauth_discovery_url": "https://accounts.google.com/.well-known/openid-configuration"
}
```

**config.json (Microsoft):**
```json
{
  "auth_mode": "jwt",
  "oauth_provider": "microsoft",
  "oauth_client_id": "your-client-id",
  "oauth_discovery_url": "https://login.microsoftonline.com/your-tenant-id/v2.0/.well-known/openid-configuration"
}
```

```bash
tomclient auth login    # Authenticate via browser
```

Tokens stored in `~/.tom/token.json` and used automatically for API requests.

See [AUTH.md](AUTH.md) for detailed authentication documentation.

## Examples

### Basic Device Command

```bash
tomclient device ROUTER1 "show version"
```

### Device Command with Timeout

```bash
tomclient device ROUTER1 "show running-config" --timeout=60
```

### Export All Devices

```bash
tomclient export
```

### Export Filtered Devices

```bash
tomclient export --filter=routers --output=json
```

### Using Config File

```bash
# Create config
mkdir -p ~/.tom
cat > ~/.tom/config.json << EOF
{
  "api_url": "http://localhost:8020",
  "auth_mode": "jwt",
  "oauth_provider": "oidc",
  "oauth_client_id": "your-client-id",
  "oauth_discovery_url": "https://your-provider/.well-known/openid-configuration"
}
EOF

# Authenticate
tomclient auth login

# Use it
tomclient device router1 "show version"
```

### OAuth Authentication

**Using config.json (recommended):**
```bash
# Create config
mkdir -p ~/.tom
cat > ~/.tom/config.json << EOF
{
  "auth_mode": "jwt",
  "oauth_provider": "oidc",
  "oauth_client_id": "your-client-id",
  "oauth_discovery_url": "https://your-provider/.well-known/openid-configuration"
}
EOF

# Login
tomclient auth login

# Check status
tomclient auth status

# Use authenticated commands
tomclient device router1 "show version"
tomclient export --filter=switches
```

**Or using environment variables:**
```bash
export TOM_AUTH_MODE=jwt
export TOM_OAUTH_PROVIDER=oidc
export TOM_OAUTH_CLIENT_ID=your-client-id
export TOM_OAUTH_DISCOVERY_URL=https://your-provider/.well-known/openid-configuration

tomclient auth login
tomclient device router1 "show version"
```

## Error Handling

Common errors and solutions:

| Error | Solution |
|-------|----------|
| `Configuration error: auth_mode is 'jwt' but TOM_OAUTH_CLIENT_ID is not set` | Set required OAuth variables |
| `not authenticated - run 'tomclient auth login' first` | Run `tomclient auth login` |
| `token expired - run 'tomclient auth login'` | Re-authenticate |
| `API returned status code: 401` | Check auth mode and credentials |
| `failed to fetch OIDC discovery from ...` | Verify discovery URL is correct |

## Project Structure

```
tomclient/
├── auth/              # OAuth/PKCE authentication (CLI-specific)
├── cmd/               # CLI commands (auth, device, export)
├── tomapi/            # Tom API client library (importable)
├── shell/             # Shell completion scripts
├── AUTH.md            # Authentication guide
├── LIBRARY.md         # Library usage guide
├── README.md          # This file
├── go.mod             # Go dependencies
└── main.go            # Entry point
```

## Shell Autocomplete

tomclient provides device name autocomplete for SSH and other commands using cached inventory.
Currently supports Bash and Zsh. PowerShell completion on Windows is not provided yet.

### Quick Setup

**Bash** - Add to `~/.bashrc`:
```bash
eval "$(tomclient completion bash)"
source /path/to/tomclient/shell/ssh_complete.sh
```

**Zsh** - Add to `~/.zshrc`:
```zsh
eval "$(tomclient completion zsh)"
source /path/to/tomclient/shell/ssh_complete.zsh
```

### Usage

```bash
# Populate cache
tomclient inventory --refresh

# SSH autocomplete now works
ssh router<TAB>
# Completes to: router1, router2, router-3, etc.
```

See [AUTOCOMPLETE.md](AUTOCOMPLETE.md) for complete setup guide, troubleshooting, and advanced usage.

## Pending Tom API Changes

Changes in Tom 1.4.16 that this client does not fully reflect yet.

- **`timeout` has a precise meaning.** It is the number of seconds each attempt may spend on the device, including connecting. With `wait=true` it is also how long the request waits for a result. A command may now use all of it. Before, Tom gave up on a command after 10 seconds (Netmiko) or 30 (Scrapli) whatever `timeout` said.
  - `RawCommandRequest` in `tomapi/types.go` has no `Timeout` field, so raw commands always get the default of 10 seconds.
- **`adapter_options` on device requests.** `send_command`, `send_commands` and `send_configs` accept an object of connection options that apply to that request only, on top of the device's inventory options. The raw endpoints already accepted it. No request type in `tomapi/types.go` has the field, and there is no flag for it. An unknown option is a 400.
- **Jobs for one device run in the order Tom accepted them.** No client change is needed. With `grep --parallel` and similar, several requests for the same device now queue strictly in order.

## Development

### Build

```bash
go build
```

### Versioning

This project uses [bump-my-version](https://github.com/callowayproject/bump-my-version) for version management.

```bash
# Install bump-my-version
pip install bump-my-version

# Bump patch version (0.1.0 -> 0.1.1)
bump-my-version bump patch

# Bump minor version (0.1.0 -> 0.2.0)
bump-my-version bump minor

# Bump major version (0.1.0 -> 1.0.0)
bump-my-version bump major
```

Versions are maintained independently from the Tom server. Current version is stored in `cmd/root.go`.

### Test with Local Config

```bash
mkdir -p .tom-test
cat > .tom-test/config.json << EOF
{
  "api_url": "http://localhost:8020",
  "auth_mode": "none"
}
EOF

./tomclient --config-dir=.tom-test device test-device "show version"
```

## License

[Add license here]
