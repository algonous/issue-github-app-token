# issue-github-app-token

A minimal Go CLI for GitHub Apps that:

1. Builds an intermediate GitHub App JWT in memory.
2. Exchanges that JWT for an Installation Access Token.

The resulting token is what your bot uses to call GitHub APIs on repositories where the app is installed.

## Recommended Authentication Model

For repository automation, the recommended model is:

- Use a GitHub App installation token (not a long-lived user token).
- Use `Client ID` as JWT `iss`.
- Keep the private key in a secret store.
- Refresh tokens automatically when they expire.

## How The Flow Works

1. You provide:
- `--client_id`
- `--installation_id`
- private key via `GITHUB_APP_PRIVATE_KEY` (preferred) or `--pem`

2. This CLI creates a short-lived JWT in memory.

3. This CLI calls:
- `POST /app/installations/{installation_id}/access_tokens`

4. GitHub returns a short-lived installation token (`token`, `expires_at`, permissions, etc.).

## Prerequisites

- Go 1.22+
- A GitHub App with required permissions (for example: `issues:write`, `contents:read`)
- The app installed on the target owner/repository
- App private key downloaded from GitHub App settings

## Build / Test / Install

```bash
make
```

`make` runs all steps by default: `test -> build -> install`.

Optional overrides:

```bash
make BIN_DIR="$HOME/.local/bin"
make build
make test
```

## Usage

### Preferred (private key from environment variable)

```bash
export GITHUB_APP_PRIVATE_KEY="$(cat /path/to/private-key.pem)"

issue-github-app-token \
  --client_id Iv1.1234567890abcdef \
  --installation_id 12345678
```

### Fallback (private key from file)

```bash
issue-github-app-token \
  --client_id Iv1.1234567890abcdef \
  --installation_id 12345678 \
  --pem /path/to/private-key.pem
```

## Flags

- `--client_id` (required): GitHub App Client ID
- `--installation_id` (required): installation ID to mint token for
- `--pem`: private key file path (used only when `GITHUB_APP_PRIVATE_KEY` is empty)
- `--api_base`: API base URL (default: `https://api.github.com`)
- `--jwt_ttl_seconds`: JWT lifetime in seconds, range `1..600` (default: `540`)
- `--api_version`: GitHub API version header (default: `2022-11-28`)
- `--print_jwt`: print intermediate JWT (debug only; avoid in production)

Environment variable:

- `GITHUB_APP_PRIVATE_KEY`: PEM content of the app private key (takes precedence over `--pem`)

## Output

The CLI prints JSON from GitHub, including:

- `token`
- `expires_at`
- installation token metadata fields returned by GitHub

## Multiple Repositories And Installation IDs

Important: installation is per owner (org/user), not always per repo.

- One installation can cover multiple repositories under the same owner.
- Different owners usually mean different installation IDs.

To switch target context, pass a different `--installation_id`.

## Token Expiration And Long-Running Bots

Installation tokens are intentionally short-lived. This is expected.

Recommended pattern for bots:

1. Request a token at startup.
2. Cache it in memory.
3. Refresh before `expires_at` (for example, 5 minutes early).
4. Never hardcode long-lived credentials in source code.

## Local Machine Secret Storage Recommendations

For local use:

1. Store `client_id` and `installation_id` in local config (not sensitive).
2. Store private key in OS secret storage when possible (for example, macOS Keychain).
3. If you must keep a PEM file on disk, use strict permissions (`chmod 600`) and never commit it.

## Multiple Bots On One Machine

If you run multiple bots, each bot can keep its own private key file path variable, and your wrapper script can inject that key into `GITHUB_APP_PRIVATE_KEY` only for a single command.

This avoids keeping one global key in your shell session.

Copy-pasteable example (`issue-github-app-for-bot-a.sh`):

```bash
#!/usr/bin/env bash
set -euo pipefail

# Bot-specific configuration
CLIENT_ID="Iv1.your_bot_a_client_id"
INSTALLATION_ID="12345678"
TOKEN_FOR_BOT_A="${TOKEN_FOR_BOT_A:?TOKEN_FOR_BOT_A is required and must point to a PEM file}"

# Optional safety check: PEM file should be private to your user
chmod 600 "$TOKEN_FOR_BOT_A"

# Inject key only for this command invocation
GITHUB_APP_PRIVATE_KEY="$(cat "$TOKEN_FOR_BOT_A")" \
issue-github-app-token \
  --client_id "$CLIENT_ID" \
  --installation_id "$INSTALLATION_ID"
```

Then run:

```bash
chmod +x issue-github-app-for-bot-a.sh
TOKEN_FOR_BOT_A="$HOME/.config/github-apps/bot-a.private-key.pem" ./issue-github-app-for-bot-a.sh
```

## Security Notes

- Intermediate JWT is created and used only in memory.
- Private key is only used for signing.
- Do not log or share JWT/token/private key.
- Avoid `--print_jwt` outside debugging.

## References

- [Generating an installation access token for a GitHub App](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-an-installation-access-token-for-a-github-app)
- [Generating a JWT for a GitHub App](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-json-web-token-jwt-for-a-github-app)
- [Managing private keys for GitHub Apps](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/managing-private-keys-for-github-apps)
