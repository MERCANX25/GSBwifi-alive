# ASK - Open Questions and Decision Queue

> **Core Principle:** *"Never code on an unverified assumption."*

---

## 2. My Own Decision (Autonomous Choices)

Mefamex kararları (2026-12-09): V-1 ... V-10 önerildiği gibi onaylandı. The detailed choices and rationale are in the feedback report; approved project decisions are recorded here.

| No | Parameter / Area | Chosen Decision | Rationale / Why This Path? |
| :--- | :--- | :--- | :--- |
| V-1 | Double-click behavior | Missing credentials ask for setup, then foreground continuous protection (`run`); one human-readable line per cycle; no menu. Ctrl+C or close the window stops. | Keep the session alive; avoid a one-check false impression. |
| V-2 | README language | [`README.md`](../README.md) English + [`README.tr.md`](../README.tr.md) Turkish; same nine sections; language switch links. | Template rule; public repo; Turkish quick start. |
| V-3 | Rejected password | On `invalid_credentials`, stop automatic login; remain `login_failed`; check connectivity; retry when `.env` mtime, `GSBWIFI_TC_KIMLIK`, `GSBWIFI_SIFRE`, or restart changes credentials. | Prevent account lockout and infinite retry loops. |
| V-4 | `config` vs `settings` | `settings` is official; `config` hidden alias. Visible `settings set` flags: `--tc`, `--password`, `--password-stdin`; `--password` listed last. Hidden `--tc-kimlik`, `--kimlik`, `--sifre` remain for one version. | Reduce surface without breaking callers. |
| V-5 | Task runner | `Makefile`; no `justfile`. Windows source build uses `go build`. | Keep development tooling simple. |
| V-6 | `plan.md` | Move to `docs/archive/plan-2026-12-08.md`, not delete; update links. | Keep root small; preserve history. |
| V-7 | Release path | Single GoReleaser path; add launchers; `scripts/build.sh` removed or wraps `goreleaser release --snapshot --clean`. Tag-triggered draft release workflow; no tag pushed by this work. | One reproducible package; orchestrator handles release. |
| V-8 | Stale status | If process is not live and `last_check_at` is empty or older than `max(3 * check_interval, 180s)`, report `disconnected`, clear `last_error`, `internet_online=false`, `stale=true`. | Avoid stale portal decisions in wifiSentinel. |
| V-9 | Console verbosity | Human summary + `warn`/`error` on console; full logs in file. `-v` / `--verbose`, or `--log-level debug`, mirrors file logs to console. | Readability; file logs remain available. |
| V-10 | `logs inspect` | Keep and simplify; recommendations table; no removal. | Support diagnosis; removal would be risky. |

- **Developer Approval:** Approved by Mefamex (2026-12-09).
