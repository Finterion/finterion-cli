# finterion CLI

The Finterion platform command-line interface — a single static binary
for macOS, Linux, and Windows.

## Install

Download the archive for your OS and architecture (`amd64` for Intel/AMD,
`arm64` for Apple Silicon and other ARM64 systems) from
[finterion.com/cli](https://finterion.com/cli) or
[GitHub Releases](https://github.com/Finterion/finterion-cli/releases/latest).
Verify its SHA-256 against `checksums.txt`, extract it, and put the `finterion`
binary (`finterion.exe` on Windows) on your PATH.

Alternatively, download and run the installer for your platform. It checks
the archive against the published SHA-256 before installing it.

### macOS and Linux
```sh
curl -fsSLo install.sh https://get.finterion.com/cli
sh install.sh
```

### Windows (PowerShell)
```powershell
Invoke-WebRequest https://get.finterion.com/cli.ps1 -OutFile install.ps1
.\install.ps1
```

Run `finterion --version` to confirm the installation (on Windows, open a
new shell so it picks up the PATH change).

## Quick start

Run `finterion --help` (or `finterion help`) for the FINTERION banner and
command list. The banner uses cyan block lettering with a shaded offset,
a blue-and-gold half-block emblem, and a dark framed background. It matches
the supplied PowerShell artwork in terminals at least 148 columns wide.
Narrower terminals reduce padding and remove the frame or emblem as needed,
keeping the large block lettering. Below 102 columns, the lettering uses
narrower blocks at the same seven-row height; the emblem appears alongside
it when space permits. At 80 columns the full frame and emblem are retained:
only empty emblem columns are cropped, and thin edge shadows keep the
lettering distinct without removing any foreground pixels.
Only terminals below 51 columns use the small logo
and title fallback. The width is measured each time help is printed, so
rerun `--help` after resizing the terminal.
No PowerShell installation is required.
Redirected output uses an 80-column layout. Redirected output, `--no-color`,
and `NO_COLOR` keep the artwork monochrome without changing the terminal
background. Subcommand help stays compact. With Docker, add `-t` to
`docker run` to enable terminal size and color detection.

```sh
finterion login                       # choose browser or PAT, then organization
finterion whoami                      # confirm account and active organization
finterion organization list
finterion organization select <id-or-name>
finterion backtest upload ./run.iafbt # upload a study
finterion backtest list
finterion backtest get r-9f3a
```

## Login and organizations

```sh
finterion login --browser
finterion login --pat
finterion login --browser --no-open --organization <id-or-name>
finterion login --token-stdin --organization <id-or-name> < /secure/path/token
```

Browser login prints a short verification code and opens the website. Sign in
there (including MFA), check that the displayed code matches your terminal,
then explicitly approve the CLI. The terminal receives a 30-day personal
access token; neither your password nor your browser session is copied into
the CLI. `--no-open` lets you open the printed URL on another device.
The browser flow requires the new device-authorization backend, gateway routes,
database migration, and approval page to be deployed together.
The backend uses `CLI_FRONTEND_URL` for the website destination; local
Compose sets it to `http://localhost:3000`. See the platform's CLI
architecture for rollout and rate-limit details.

PAT login accepts a token from `FINTERION_TOKEN`, hidden interactive input
(`--pat`), or `--token-stdin`. Never pass a token as a command-line argument.
`FINTERION_TOKEN` overrides stored credentials for subsequent commands; unset
it when switching to a saved browser login.

After authentication, one organization is selected automatically. Multiple
memberships show a numbered picker; use `--organization` in non-interactive
or JSON mode. Accounts without memberships can sign in, but must create or
join an organization on the website before selecting one.

Account and organization-name reads use `/web/me` and
`/web/me/organizations/{id}`. These routes support PATs; this does not
enable PAT authentication for the still-draft backtest API routes.

```sh
finterion organization list --output json
finterion org select <id-or-name>
finterion config get org_id
finterion whoami --output json
```

`org` and `organizations` alias `organization`. Selection is validated against
the signed-in account's memberships and saved per profile, without changing
other profiles or the website's default organization. An asterisk marks the
current selection in the list; `whoami` reports `current_organization_id` in
JSON. Selection does not grant membership or change server-side permissions.

## Signal experiments

```sh
finterion research experiment init --file experiment.json
# Edit the template's name, asset, date ranges, indicators and conditions.
finterion research experiment validate --file experiment.json
finterion research experiment create --file experiment.json --output json
finterion research experiment list --limit 20 --output json
finterion research experiment list --limit 20 --page-token '<next_token>'
```

`init` works offline and never overwrites an existing file. The file is a JSON
object with `name`, `description`, optional `algorithm_id`, and `definition`;
`run_configuration` can also be supplied when saving. Definitions use the same
version-2 format as the website.

`validate` sends the definition to the server compiler and returns candidate and
batch estimates, including variants for multiple decision timeframes in JSON
output. It does not save an experiment, validate execution settings or reserve
market data. The create endpoint remains authoritative for all save metadata.
`create` saves the experiment and prints its ID, revision and website URL.
Identical content uses the same server-generated identity, so retrying does not
silently create another experiment. None of these commands starts compute.

Listing returns one workspace page, loads its experiment metadata, and exposes
`next_token` for the next request. Treat the token as opaque; an empty page can
still have a next token. Use the same organization and limit when continuing.

Remote operations use the selected organization and existing browser-login PAT.
They require Signal Research access; creation additionally requires
`CREATE_ALGORITHM` (or administrator privileges). Restricted PATs need
`research:read` for validation/listing or `research:write` for creation;
`research:write` also permits these reads. `market-data:read` alone is not enough.
This requires the matching web-gateway research PAT support to be deployed.
Run, update, delete, assets, catalog and standalone get commands are not included.

Production website links use `https://finterion.com`; loopback API profiles use
`http://localhost:3000`. For another environment, pass
`create --website-url https://your-website.example`. This changes only the
displayed link, not the API destination or authentication.

## Configuration

| Source | Example |
|---|---|
| Flag | `--profile staging --api-url https://api.staging.finterion.com` |
| Env  | `FINTERION_TOKEN`, `FINTERION_API_URL`, `FINTERION_PROFILE`, `FINTERION_OUTPUT`, `NO_COLOR`, `FINTERION_CONFIG_DIR` |
| File | `$XDG_CONFIG_HOME/finterion/config.yaml` (Unix) · `%APPDATA%\Finterion\config.yaml` (Windows) |

Tokens are stored in the OS keyring (Keychain / Credential Manager /
Secret Service). On headless systems the CLI falls back to a `0600`
credentials file in the same directory and warns when login uses that fallback.
The non-secret profile records the account and selected `org_id`/`org_name`.

## Build from source

Run these commands from the CLI repository directory. Native builds require
Go 1.20 or newer.

```sh
go build ./cmd/finterion
./finterion --help
```

To build and run with Docker instead (no local Go installation required):

```sh
docker build -t finterion-cli:local .
docker run --rm finterion-cli:local --help
docker run --rm finterion-cli:local --version
```

For authenticated container commands, supply an existing PAT through
`FINTERION_TOKEN`; interactive login does not persist across disposable
containers. Mount the upload directory so the CLI can read it:

```sh
docker run --rm -e FINTERION_TOKEN \
  -v "$PWD":/work:ro -w /work \
  finterion-cli:local backtest upload ./run.iafbt
```

To persist browser login on Linux, mount a writable configuration directory:

```sh
mkdir -p "$HOME/.config/finterion"
docker run --rm -it --user "$(id -u):$(id -g)" \
  -e FINTERION_CONFIG_DIR=/config \
  -v "$HOME/.config/finterion":/config \
  finterion-cli:local login --browser --no-open
```

Use the same configuration mount and user for subsequent container commands.

The release workflow runs [GoReleaser](https://goreleaser.com) when a `v*`
tag is pushed. It publishes the archives, signed checksums, and installers
to GitHub Releases. To validate the build locally without publishing:

```sh
go test ./...
goreleaser check
goreleaser release --snapshot --clean --skip=publish,sign
```

## Project layout

```
cmd/finterion         entrypoint
internal/cli          cobra commands
internal/api          HTTP client (will be OpenAPI-generated)
internal/auth         PAT format + keyring/file storage
internal/config       config.yaml + profile resolution
internal/iafbt        .iafbt folder reader + manifest validator
internal/upload       streaming, retrying, parallel artifact uploader
internal/ui           progress bars, JSON/text output
install/              install.sh + install.ps1 published to GitHub Releases
.goreleaser.yaml      release archives, checksums, cosign
Dockerfile            distroless image
```

## License

Apache-2.0
