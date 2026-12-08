# Changelog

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
