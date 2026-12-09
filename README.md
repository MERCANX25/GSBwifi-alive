# GSBwifi-alive

**English** · **[Türkçe](./README.tr.md)**

|              |                                                                                 |
| ------------ | ------------------------------------------------------------------------------- |
| **Author**   | [Mefamex](https://github.com/Mefamex)                                           |
| **Website**  | [https://www.mefamex.com/](https://www.mefamex.com/)                            |
| **License**  | MIT                                                                             |
| **Created**  | 2026-12-08                                                                      |
| **Updated**  | 2026-12-09                                                                      |
| **Stack**    | Go 1.24, `gopkg.in/yaml.v3`, `golang.org/x/term`, `CGO_ENABLED=0`             |
| **Platform** | Linux, macOS, Windows                                                           |
| **Status**   | Active Development                                                              |
| **Template** | [mfmx-project-conventions](https://github.com/Mefamex/mfmx-project-conventions) |

GSBWIFI captive portal automatic login and keep-alive. It probes connectivity, signs in over HTTPS, verifies the session, and exposes local JSON state. One static binary serves terminal users and `wifiSentinel` / `NerveDispatch`; no runtime dependency or `sudo` is required.

> **Starting a session (developer or AI agent):** All working documents live under [`docs/`](./docs/). Read [`docs/TODO.md`](./docs/TODO.md), [`docs/NOTES.md`](./docs/NOTES.md), and [`docs/STRUCTURE.md`](./docs/STRUCTURE.md) in order. Rules live in the linked conventions repository; no private local notes are required.

## 1. Architecture and Preview

```text
[connectivity probe] -> 204 ok / 302 to portal host -> [HTTPS login] -> [verify] -> state.json -> status --json -> wifiSentinel / NerveDispatch
```

Each cycle checks the configured connectivity endpoint. A matching redirect to the portal host triggers login, a short recheck verifies it, and the result is written atomically. An optional `target_ssid` filter narrows portal handling; it is not required for detection. Disconnected checks poll every 10 seconds instead of the normal interval. Rejected credentials stop automatic login until credentials change or the process restarts. CAPTCHA and OTP are reported, never solved.

**Integration.** [`plugin.yaml`](./plugin.yaml) exposes `status_cmd`, `paths_cmd`, `login-now`, `logout`, and `export-logs` for NerveDispatch. `wifiSentinel` can run `gsbwifi-alive status --json`, for example through `WIFISENTINEL_PORTAL_HELPER_STATUS_CMD`. `login_in_progress` and `portal_login_needed` mean waiting for portal login; `captcha_required`, `login_failed`, `invalid_credentials`, and `stale` status details require attention. `invalid_credentials` prints `gsbwifi-alive settings set`.

## 2. Key Capabilities

- **Continuous keep-alive:** `run`, `once`, `check`, `logout`, `status`, `settings`, `paths`, `logs`, and a one-command interactive launcher.
- **Secure portal login:** HTTPS only, certificate verification, no redirects, no proxy inheritance, credentials sent only to the configured portal host.
- **Safe failure handling:** rejected credentials stop retries; CAPTCHA backs off; errors are classified without response bodies; a single-run lock protects state.
- **Fresh status:** `status` / `status --json`, `schema_version: 1`, `state`, `last_check_at`, `last_error`, `details`, `running`, `stale`, `internet_online`, `last_login_at`, and PID checks. Old snapshots from a stopped process become `disconnected`, not stale portal failures.
- **Portable output:** human-readable Turkish CLI, quiet console logs, `-v` / `--verbose`, `--log-level debug`, rotated file logs, `logs inspect`, anonymized `logs --export`.
- **Double click:** Windows `.cmd`, macOS `.command`, Linux `.desktop`, and shell launchers ask for missing credentials, start foreground protection, print progress, and pause where needed.

## 3. Tech Stack and Requirements

- Released binaries need no Go, account, administrator rights, or extra runtime. Builds use `CGO_ENABLED=0` for Linux, macOS, and Windows on AMD64 and ARM64.
- Source builds require Go 1.24+. `Makefile`, `.goreleaser.yaml`, and `scripts/build.sh` provide local build paths; `scripts/build.sh` is not needed when using a release archive.
- A terminal is required for interactive setup. Non-interactive runs need `GSBWIFI_TC_KIMLIK`, `GSBWIFI_SIFRE`, or pre-saved credentials; passwords can also be piped with `--password-stdin`.
- Optional location permission can improve SSID reading on Windows 11 (24H2+), macOS 14+, or macOS 15+. SSID reading is not needed for basic portal detection. Disable randomized MAC on portal Wi-Fi. Disable `sudo`; none is used.

## 4. Installation and Quick Start

### Windows

1. Download the Windows `.zip`, extract it, and double-click `gsbwifi-alive.cmd` (or `gsbwifi-alive.exe`). Enter your T.C. Kimlik No; the password is hidden and requested twice. Keep the window open.
2. Terminal alternative: `.\gsbwifi-alive.exe` or `.\gsbwifi-alive.exe run`.
3. Stop with Ctrl+C or close the window; an Explorer launch may pause for Enter before closing.
4. Unsigned binaries can trigger SmartScreen; choose "More info" then "Run anyway", or use organizational signing.

### macOS

1. Download the macOS `.tar.gz`, extract it, `chmod +x gsbwifi-alive`, then double-click `gsbwifi-alive.command`. Enter your T.C. Kimlik No; the password is hidden and requested twice. Keep the Terminal window open.
2. Terminal alternative: `./gsbwifi-alive` or `./gsbwifi-alive run`; stop with Ctrl+C.
3. `chmod +x gsbwifi-alive.command`; unsigned binaries may need `xattr -d com.apple.quarantine gsbwifi-alive`.
4. Keep `gsbwifi-alive.command` beside the binary; package archives already do this.

### Linux

1. Download the Linux `.tar.gz`, extract the binary and launchers, then `chmod +x gsbwifi-alive gsbwifi-alive-launcher.sh`. Double-click `gsbwifi-alive.desktop`, or run `./gsbwifi-alive-launcher.sh`. Enter your T.C. Kimlik No; the password is hidden and requested twice. Keep the terminal open.
2. Terminal alternative: `./gsbwifi-alive` or `./gsbwifi-alive run`; stop with Ctrl+C.
3. `gsbwifi-alive.desktop` uses `Exec` in its own folder; copy it elsewhere only if you edit `Exec`. Your file manager may ask to trust it.
4. `.desktop` and shell launchers pause for Enter at the end; this does not change `run` protection.

**Source build on any platform:** `git clone https://github.com/Mefamex/GSBwifi-alive.git`, `cd GSBwifi-alive`, `make build`, `make test`. Windows without `make`: `go build ./cmd/gsbwifi-alive`. Release-style local artifacts use `make snapshot` when GoReleaser is installed.

## 5. Configuration

`gsbwifi-alive settings set` saves `GSBWIFI_TC_KIMLIK` and `GSBWIFI_SIFRE` in `config_dir/.env`, created with `0600`; existing unrelated lines are preserved. `settings` / `settings show` show masked values; `settings init` creates `config.yaml`; `settings path` shows paths. `config` remains an alias. `.env` is read only from config dir, never from the working directory. `GSBWIFI_*` environment variables override `.env`, which overrides `config.yaml`, which overrides defaults.

| Platform | Config dir | State dir | Log dir |
| :--- | :--- | :--- | :--- |
| Linux | `~/.config/gsbwifi-alive` | `~/.local/state/gsbwifi-alive` | `<state>/logs` |
| macOS | `~/Library/Application Support/gsbwifi-alive` | `~/Library/Application Support/gsbwifi-alive` | `~/Library/Logs/gsbwifi-alive` |
| Windows | `%APPDATA%\gsbwifi-alive` | `%LOCALAPPDATA%\gsbwifi-alive` | `%LOCALAPPDATA%\gsbwifi-alive\logs` |

`GSBWIFI_CONFIG` or `--config` selects another `config.yaml`; `.env` is beside it. `gsbwifi-alive paths` prints real paths. `XDG_CONFIG_HOME` and `XDG_STATE_HOME` affect Linux. Restrict `.env` to your user on Windows (`icacls ... /inheritance:r /grant:r "%USERNAME%:R,W"`); program prints a warning when it cannot verify ACLs.

```yaml
target_ssid: ""            # empty disables SSID filter
check_interval: 60         # seconds, minimum 5
log_level: info
portal:
  login_url: "https://wifi.gsb.gov.tr/j_spring_security_check"
  logout_url: "https://wifi.gsb.gov.tr/logout"
  test_url: "http://connectivitycheck.gstatic.com/generate_204"
  username_field: "j_username"
  password_field: "j_password"
  success_text: "giriş başarılı"
```

Prefer interactive `settings set` or `--password-stdin`. `--password` can reach command history and `ps`; it is listed last. `--tc`, `--password`, `--password-stdin`, `--config` are command-line forms; see `gsbwifi-alive settings set --help`. For example, `gsbwifi-alive settings set --tc <11-haneli-tc> --password-stdin` is preferred over `gsbwifi-alive settings set --tc <11-haneli-tc> --password 'sifre'`. `GSBWIFI_TARGET_SSID`, `GSBWIFI_CHECK_INTERVAL`, `GSBWIFI_LOGIN_URL`, `GSBWIFI_LOGOUT_URL`, `GSBWIFI_TEST_URL`, `GSBWIFI_USERNAME_FIELD`, `GSBWIFI_PASSWORD_FIELD`, `GSBWIFI_SUCCESS_TEXT`, `GSBWIFI_LOG_LEVEL`, `GSBWIFI_TC_KIMLIK`, and `GSBWIFI_SIFRE` are supported. Old `config.ini`, `--speed`, and `--full-cycle` are not.

## 6. Usage and Commands

```bash
gsbwifi-alive                         # interactive setup, then continuous protection
gsbwifi-alive run                     # foreground keep-alive
gsbwifi-alive once                    # one check; --json for contract output
gsbwifi-alive check                   # diagnostics; --test-login, --test-logout, --json
gsbwifi-alive status                  # human status; --json for machine output
gsbwifi-alive paths                   # --json prints contract paths
gsbwifi-alive settings set            # hidden password, asked twice
gsbwifi-alive logs --tail 100         # recent logs
gsbwifi-alive logs inspect            # findings and recommendations
gsbwifi-alive logs --export --yes     # anonymized support bundle
gsbwifi-alive logout                  # test portal logout
gsbwifi-alive version
```

Global `-v`, `--verbose`; per-command `--log-level`, `-c`, `--config`, `--help`. `settings set` saves credentials; `login-now` maps to `once`. `logs --export` supports `--out`, `--redact-level standard|strict`, `--yes`; non-interactive export requires `--yes`. Full field map: [`docs/LOGGING.md`](./docs/LOGGING.md).

**Exit codes.** `0` success / connected; `1` configuration, I/O, unknown command, or general error; `2` `login_failed` / `captcha_required`; `3` disconnected or `check` found no session. `once` returns `2` for rejected credentials and CAPTCHA, `3` when not connected. `settings show` does not fail merely because credentials are missing.

**`status --json`.** `state` is `connected`, `portal_login_needed`, `login_in_progress`, `captcha_required`, `login_failed`, or `disconnected`. `last_error` is `""`, `tls_error`, `timeout`, `cross_host_redirect`, `invalid_credentials`, `captcha_required`, `http_error`, or `network_error`. `details.stale`, `details.internet_online`, `details.current_ssid`, `details.target_ssid`, `details.last_login_at`, `details.pid`, `details.os`, `details.arch`, `details.on_target_network`. Stale output keeps schema fields; no fields are removed. Human stale output says to start `gsbwifi-alive run`. Source fields are otherwise documented in [`docs/STRUCTURE.md`](./docs/STRUCTURE.md) and `plugin.yaml`.

### Service

Linux user `systemd` runs `ExecStart=%h/.local/bin/gsbwifi-alive run`, `Restart=on-failure`; `systemctl --user enable --now gsbwifi-alive`. macOS uses a launchd plist; Windows uses Task Scheduler at logon. No root is needed. Console progress prints only on a terminal; logs still go to file. Run `gsbwifi-alive check --log-level debug`, `once`, `logs inspect`, then `logs --export --redact-level standard` for support. In NerveDispatch/wifiSentinel, verify `status --json`, `paths --json`, `login-now`, `export-logs`, and `WIFISENTINEL_PORTAL_HELPER_STATUS_CMD`; live external checks require installed tools.

## 7. Safety and Red Lines

1. **Only HTTPS** for `login_url`; plain HTTP credentials are rejected.
2. **TLS verification always on.** `InsecureSkipVerify` is not exposed; self-signed or wrong-host certificates receive no credentials.
3. **Only portal host.** Credentials are sent only to `login_url`; cross-host redirects are rejected; no credential forwarding.
4. **No redirect following.** Same-host login redirects are inspected for failure markers; other redirects are classified, not followed.
5. **No proxy inheritance.** Environment or system proxies cannot reroute portal traffic. No CAPTCHA / OTP automation; no human verification bypass.
6. **No password leaks.** Credentials are masked in settings/log output, not printed by `logs`; `.env` uses `0600`; `--password` exposes argv/history, prefer hidden input or `--password-stdin`.
7. **KVKK-friendly logs.** T.C. Kimlik No checksum masking, sensitive attributes scrubbed, no portal bodies; `logs --export` anonymizes hostname, username, SSID/BSSID/MAC, IP, email, secrets; `--yes` confirms, `strict` gives `***`. `.env`, logs, and `state.json` are local.
8. **No Wi-Fi takeover.** No adapter toggles, network priority changes, SSID switching, or failover. No secrets in repo. No `sudo`. Own errors are reported; nothing is silently hidden.

## 8. Project Structure (Root)

Start at [`docs/STRUCTURE.md`](./docs/STRUCTURE.md). Root-level:

- [`cmd/`](./cmd/) thin CLI entrypoints; [`cmd/gsbwifi-alive/`](./cmd/gsbwifi-alive/) calls `internal/cli`.
- [`internal/`](./internal/) `cli`, `config`, `daemon`, `fsutil`, `logx`, `netinfo`, `plugin`, `portal`.
- [`launchers/`](./launchers/) Windows, macOS, Linux double-click files.
- [`scripts/`](./scripts/) reproducible build helpers; [`scripts/build.sh`](./scripts/build.sh).
- [`docs/`](./docs/) `TODO`, `TODO.DONE`, `NOTES`, `STRUCTURE`, `LOGGING`, working notes.
- [`dist/`](./dist/) generated artifacts, not tracked; [`config.example.yaml`](./config.example.yaml); [`.env.example`](./.env.example).
- [`plugin.yaml`](./plugin.yaml); [`Makefile`](./Makefile); [`CHANGELOG.md`](./CHANGELOG.md); [`LICENSE`](./LICENSE); [`plan.md`](./plan.md).
- [`README.md`](./README.md); [`README.tr.md`](./README.tr.md); [`.gitignore`](./.gitignore); [`.gitattributes`](./.gitattributes); [`.githooks/`](./.githooks/); [`.github/`](./.github/); [`.goreleaser.yaml`](./.goreleaser.yaml).
- [`go.mod`](./go.mod); [`go.sum`](./go.sum); root `.gitignore` rules; generated binary output is not committed.

## 9. License

MIT; see [`LICENSE`](./LICENSE).
