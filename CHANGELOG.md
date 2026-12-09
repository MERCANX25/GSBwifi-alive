# Changelog

## 2026-12-09 | v0.1.2 | Safer login, honest status, double-click setup

### Security

- **Hidden password input :** first-run and `settings set` no longer echo the password on screen.
- **No account lockout loop :** after `invalid_credentials` automatic login stops until the credentials change or the program restarts.
- **Correct login result :** a same-host redirect after login is no longer treated as success.

### Changed

- **Honest `status --json` :** stale state is reported as `disconnected` with `stale: true` instead of an old `login_failed`/`login_in_progress`.
- **Single instance and faster retry :** one running process per user; shorter check interval while offline.
- **Console :** only warnings and a human summary on screen; full log in the file (`--verbose` for everything).
- **Modular code :** daemon cycle, `check` and shared setup split into smaller files; one atomic file writer.
- **Docs :** README rewritten (English + Turkish), conventions files, decisions recorded in `docs/ASK.md`.

## Earlier unreleased (now part of v0.1.2)

### Changed

- **Daemon diagnostic logging:** added `cycle_id`, `cycle_seq`, `phase`, `duration_ms`, `check_duration_ms`, `login_duration_ms`, `verify_duration_ms`, `cycle_duration_ms`, `check_status`, `verify_status`, `check_error_code`, `check_reason`, `verify_error_code`, `verify_reason`, `reason`, `http_status`, `portal_host`, `location_host`, `current_ssid`, `target_ssid`, `on_target_network`, `backoff`, `failures`, `next_check_at`, `next_cycle`, `state`, `error_code`, `last_error`; run/once/check/logout lifecycle logs; safe `portal.ReasonOf`, `portal.HTTPStatusOf`, `safeReason`, `safeOSReason`; raw transport/server errors are not emitted.
- **`logs inspect`:** local + single-file + rotated analysis; human + JSON; `--file`, `--component`, `--phase`, `--error-code`, `--level`, `--recent`, `--max-bytes`; problem localization, top repeated issues, recommendations, error/reason explanations; obvious secret + T.C. Kimlik scrub; safe `Sanitize`.
- **`docs/LOGGING.md`:** complete log schema, phases, common problems, diagnosis workflow, safe sharing, source pointers.

## 2026-12-09 | v0.1.1 | Modular CLI, safer settings, launchers

### Changed

- Split `cmd/` implementation into a thin entrypoint + modular `internal/cli` commands, configuration, dotenv, logging, usage, interactive, pause, portal, and terminal helpers.
- Expanded `settings` / `config` UX: `set`, `show`, `init`, `path`, `--tc`, `--tc-kimlik`, `--kimlik`, `--password`, `--sifre`, `--password-stdin`, `--config`, `--force`, interactive first-run setup, actionable non-interactive hints, validation, masked output, preserved unrelated `.env` keys, `config.yaml` template, atomic `0600` writes, atomic replacement on Windows.
- Added validation for `--log-level` overrides (`debug`, `info`, `warn`, `error`, `warning`).
- Hardened `logx` attribute redaction for sensitive keys (passwords, TC/credentials, tokens, cookies, authorization, session IDs, private keys) while preserving existing T.C. Kimlik checksum masking and KVKK logs-export safeguards.
- Added no-args interactive launch + Windows console pause + `settings` shortcut + missing-credentials auto-setup.
- Added reproducible `scripts/build.sh` + `make dist` for `CGO_ENABLED=0` builds: linux/darwin amd64+arm64, windows amd64; per-target archives; `checksums.txt`.
- Added double-click launchers: Windows `.cmd`, macOS `.command`, Linux `.desktop` + shell; generated per-package launchers; cross-platform `.gitattributes`.
- Added MFMX repo conventions: `docs/TODO`, `docs/TODO.DONE`, `docs/NOTES`, `docs/STRUCTURE`, README metadata/session, `CHANGELOG`.

### Fixed

- Replace-existing atomic writes no longer remove the destination before rename on Windows.
- Windows `.env` permission documentation now grants current user read/write after disabling inheritance.
- `settings set` can preserve an already saved TC or password when only the other credential is supplied in non-interactive mode.

## 2026-12-08 | v0.1.0 | Go rewrite

- Public Go rewrite of GSBWIFI keep-alive with hardened HTTPS captive-portal login, keep-alive loop, structured KVKK-safe logging, `status --json`, `paths --json`, `check`, `logs`, `plugin.yaml`, cross-platform release targets.
