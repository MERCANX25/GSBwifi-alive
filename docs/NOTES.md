# NOTES — Engineering Memory and Technical Constraints

## Architecture Decisions and Trade-offs

- `cmd/gsbwifi-alive` stays a thin `main`. Reusable/testable CLI logic lives in `internal/cli`; existing core packages remain `internal/config`, `internal/daemon`, `internal/logx`, `internal/netinfo`, `internal/plugin`, `internal/portal`.
- CLI JSON schemas and legacy aliases are contractual; refactors must keep `status --json`, `paths --json`, `check`, `logs`, `run`, `once`, `logout`, legacy `--daemon/-d`, `--once/-o`, `--status/-s`, `--logout/-l`, `--config/-c`, `--version/-V`, `main.version` ldflag, `plugin.yaml`, and canonical lowercase states intact.
- `settings` is an alias-style user-friendly command layered over `config`; it does not change stored `.env` / `config.yaml` formats. `.env` only loads from `config_dir` (or `--config` directory + sibling `.env`, never CWD). Secrets belong in `.env`, `GSBWIFI_TC_KIMLIK`, or `GSBWIFI_SIFRE`, never `config.yaml`, logs, commits, examples, or output.
- Build-time version remains injectable with `-X main.version=...`; `cmd` receives `version` and passes it into `internal/cli.Main`.
- User-facing text is Turkish, always. Log keys, JSON field names, and error codes (`invalid_credentials` etc.) stay English so machine contracts and log analysis remain stable. Every configuration error ends with the command that fixes it (for example `gsbwifi-alive settings set`).

## Discarded Approaches

- **Re-exec into arbitrary Linux/macOS terminal emulators from `run()`:** removed because no reliable cross-platform detection exists and it broke piped/non-interactive use; ship explicit `.desktop`, `.command`, `.cmd` launchers instead.
- **Remove destination + rename for atomic replacement:** rejected; it breaks atomicity. Use `os.Rename` on POSIX and `MoveFileExW(MOVEFILE_REPLACE_EXISTING|MOVEFILE_WRITE_THROUGH)` on Windows.
- **Put all settings in `config.yaml`:** rejected; secrets remain in `config_dir/.env`, other knobs in `config.yaml`, `GSBWIFI_*` overrides win.
- **CAPTCHA automation:** rejected; detect `captcha_required`, back off, never solve/forward CAPTCHA or OTP.

## Verified Constraints and Thresholds

- `CGO_ENABLED=0`; no C/CGO dependencies; targets: `linux/amd64`, `linux/arm64`, `windows/amd64`, `darwin/amd64`, `darwin/arm64`.
- Check interval minimum `5` seconds; default `60`; log rotation `5 MB × 5`; `.env` / `config.yaml` `0600` recommended + applied by `settings`, `.env` created by `settings set`, `config_dir` `0700`, POSIX permission warnings; Windows uses ACL guidance.
- Login requires HTTPS, TLS verification always on, only configured portal host receives credentials, no redirects, no proxy, no portal response bodies, no secrets/TC/cookie/auth/token logging; CAPTCHA never solved.
- `check_interval`, `log_level`, `target_ssid`, `portal.login_url`, `portal.logout_url`, `portal.test_url`, `portal.username_field`, `portal.password_field`, `portal.success_text`, `GSBWIFI_LOG_LEVEL`, `GSBWIFI_CONFIG`.
- Canonical repo `Mefamex/GSBwifi-alive`, project name `GSBwifi-alive`, binary `gsbwifi-alive`, module `github.com/Mefamex/GSBwifi-alive`, repo topic `mefamex`.

## Platform Quirks and Gotchas

- Windows console double-click closes when process exits; no-args + `launchedFromExplorer()` pauses before `os.Exit`. `.cmd` launcher also uses `pause`; don't double-pause raw exe + `.cmd` unless both are used.
- Windows `os.Rename` cannot replace existing destination; `renameReplace` handles replace. `os.Chmod(0600)` is not full ACL hardening; `icacls /inheritance:r /grant:r "%USERNAME%:R,W"` documented.
- Windows SmartScreen and macOS Gatekeeper can block unsigned binaries; `.command` needs executable permission; `.desktop` needs executable permission + desktop trust; Linux raw binaries opened from file manager may not get a terminal, use shipped launcher.
- macOS state/config paths, Linux XDG paths, Windows `%APPDATA%` / `%LOCALAPPDATA%`; no Unix-only shared code; `syscall.SIGTERM` is used only for graceful shutdown and cross-compiles.
- Real live GSBWIFI smoke, NerveDispatch, wifiSentinel, and desktop GUI checks require external systems/credentials; not inferred as tested.

## Diagnostic logging (vNext)

- `internal/daemon.Cycle` uses `cycle-N` `cycle_id`, explicit `phase`, safe `error_code`, safe `reason`, `http_status`, `duration_ms`, `check_status`, `verify_status`, `portal_host`, `location_host`, `current_ssid`, `target_ssid`, `on_target_network`; never log raw `portal.Error.Err`, response bodies, form data, cookies, T.C. Kimlik No, or `GSBWIFI_SIFRE`. `Run` logs `delay_ms`, `backoff_multiplier`, `failures`, `next_check_at`; `nextDelay` semantics unchanged.
- `internal/portal.ReasonOf` returns fixed reason labels only (DNS, connection refused/reset/unreachable, timeout, TLS, HTTP 4xx/5xx, invalid credentials, CAPTCHA/OTP, cross-host redirect, invalid redirect, etc.); raw error strings are inspected locally but never returned as log detail. `HTTPStatusOf` extracts numeric status only. `CodeOf` remains canonical `last_error`.
- `logx.AnalyzeFile` reads a supplied log or `gsbwifi-alive.log` + rotated siblings; `logx.Analyze` is tolerant of non-slog lines; `logx.Sanitize` scrubs checksum-valid T.C. Kimlik No + obvious `password/sifre/secret/token/authorization/cookie/jsessionid/sessionid/api_key/private_key` key-value forms + `GSBWIFI_SIFRE` + `GSBWIFI_TC_KIMLIK`. `logx.RenderAnalysis` + `cmdLogsInspect` expose human + JSON + filters; `logs --export` remains stricter sanitized support bundle path.
- `docs/LOGGING.md` is the canonical diagnostic guide. If a friend sends raw logs, inspect `logs inspect --file`; ask for `logs inspect` / `logs inspect --json` or `logs --export --redact-level strict` when secrets/PII are suspected; never ask for `.env`.
