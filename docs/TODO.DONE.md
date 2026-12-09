# TODO.DONE — gsbwifi-alive

> Latest first. Verification lines are repeatable commands + short results; no raw logs or secrets.

---

### 2026-12-09 — Diagnostic logging expansion + `logs inspect`
- **Changes:** `internal/daemon`, `internal/cli`, `internal/logx`, `internal/portal`, `docs/LOGGING`, tests; cycle phase/duration/error/reason correlation; run/once/check/logout lifecycle; `logs inspect`; safe scrub; recommendations; rotated logs; JSON/filtering.
- **Root Cause / Problem:** Friend/support logs needed precise problem localization and safe diagnosis.
- **Verification:** `go test ./... -count=1`, `go test -race ./... -count=1`, `go vet ./...`, `gofmt`; `logs inspect` human/JSON/filter/secret tests.

### 2026-12-09 02:31 +03:00 — Modular CLI + launchers + conventions + verification
- **Changes:** Split `cmd/gsbwifi-alive` into thin `main.go` + `internal/cli` command/config/dotenv/logging/pause/usage packages; added modularization test; added structured-log sensitive-key redaction; added `renameReplace` atomic replacement incl. Windows `MoveFileExW`; atomic `config.yaml`; expanded `settings`/`config` scenarios + `settings set` aliases + log-level validation; added `launchers/` Windows `.cmd`, macOS `.command`, Linux `.desktop` + shell; added `scripts/build.sh`, `make dist`; added `.gitattributes`, `CHANGELOG`, `docs/`.
- **Root Cause / Problem:** `cmd/gsbwifi-alive/main.go` had grown into a monolith; configuration UX and double-click launcher needs across platforms; repo hygiene/release checklist.
- **Verification:** `go test ./... -count=1`, `go test -race ./...`, `go vet ./...`, `gofmt`, `CGO_ENABLED=0` 5-target cross-builds, `VERSION=0.1.1 sh scripts/build.sh`, `sha256sum -c checksums.txt`, launcher syntax checks, `.githooks/pre-commit`, `gh` publish checks. *(Final results recorded in release report; live GSBWIFI + external integrations not available.)*
