# Logging guide

## Where logs live

```bash
gsbwifi-alive paths --json
gsbwifi-alive logs --tail 100
gsbwifi-alive logs inspect
```

The active file is `gsbwifi-alive.log`. Rotated siblings are `gsbwifi-alive.log.1`, `.2`, `.3`, `.4`, `.5`. Rotation is **5 MB per file × 5 files**. Logs are local, RFC3339 timestamped, `0600`, and UTF-8.

To set detail:

```yaml
log_level: debug   # debug | info | warn | error
```

or:

```bash
GSBWIFI_LOG_LEVEL=debug gsbwifi-alive run
gsbwifi-alive check --log-level debug
gsbwifi-alive once --log-level debug
```

`debug` adds source file/line. `warn` + `error` reduce output; `debug` is best for diagnosing a reproducible issue.

## Common log fields

Every `logx.Setup` record has `app`, `version`, `os`, `arch`, `component`, `time`, `level`, `msg`. Commands/components include `run`, `once`, `check`, `logout`, `daemon`, `check`, `logs`.

Cycle fields:

| Field | Meaning |
| :--- | :--- |
| `cycle_id`, `cycle_seq` | Correlate all lines from one daemon check; `cycle-N`. |
| `phase` | `cycle_started`, `ssid`, `portal_check`, `portal_check_skipped`, `login`, `verify`, `status_write`, `cycle_finished`, `next_cycle`, `check_started`, `check_finished`, `test_login`, `test_logout`, `logout`. |
| `state` | `connected`, `portal_login_needed`, `login_in_progress`, `captcha_required`, `login_failed`, `disconnected`. |
| `check_status`, `verify_status` | What `CheckInternet` saw before/after login. |
| `check_duration_ms`, `login_duration_ms`, `verify_duration_ms`, `cycle_duration_ms`, `duration_ms` | Timing in milliseconds. |
| `error_code` | Stable classified error (`timeout`, `network_error`, `tls_error`, `cross_host_redirect`, `invalid_credentials`, `captcha_required`, `http_error`, `ssid_lookup_failed`, `not_on_target_network`, `status_write`, `login_failed`, ...). |
| `reason` | Safe finer-grained reason (`dns`, `connection_refused`, `connection_reset`, `network_unreachable`, `tls_certificate`, `tls_hostname`, `http_4xx`, `http_5xx`, `portal_rejected_credentials`, `captcha_or_otp`, `unexpected_verify_status`, `unexpected_check_status`, `permission_denied`, `disk_full`, `file_locked`, `io_error`, ...). |
| `http_status` | HTTP status number when known; response body is never logged. |
| `portal_host`, `location_host` | Host names only; URL query/fragment/body are not logged. `logs --export` can anonymize hosts. |
| `current_ssid`, `target_ssid` | Optional SSID filter details; `target_ssid_filter` shows whether filtering is active. Runtime logs may contain SSID; use `logs --export` for sharing. |
| `on_target_network`, `internet_online`, `running`, `check_interval_seconds`, `check_interval_ms` | Runtime/network state. |
| `backoff_multiplier`, `failures`, `delay_ms`, `next_check_at` | Retry/backoff scheduling. |
| `last_error`, `reason`, `verify_status`, `check_status`, `error_code` | Final problem localization. |

## What happens on common problems

| Problem | What to look for | Typical fix |
| :--- | :--- | :--- |
| `invalid_credentials` / `reason=portal_rejected_credentials` | `phase=login`, `http_status=401/403`, `portal_host` | Check `GSBWIFI_TC_KIMLIK`, `GSBWIFI_SIFRE`, `settings show`, re-save `settings set`; never share `.env`. |
| `captcha_required` / `reason=captcha_or_otp` | `phase=login`, `check_status=portal_login_needed`, backoff | Open portal manually; complete CAPTCHA/OTP; no auto-solving. Do not retry aggressively. |
| `timeout` | `phase`, `check_duration_ms`, `login_duration_ms`, `verify_duration_ms`, `reason=timeout` | Check Wi-Fi/router, test_url + portal reachability, portal slowness; check `check_interval`. |
| `network_error` | `reason=dns|connection_refused|connection_reset|network_unreachable|connection_closed`, `phase`, `check_status` | DNS/router, IPv4/IPv6, VPN/proxy, captive portal interception, portal host. |
| `tls_error` | `reason=tls_certificate|tls_hostname`, `portal_host` | System clock, certificate chain, hostname, corporate TLS inspection. Never disable TLS verification. |
| `cross_host_redirect` | `location_host`, `portal_host`, `login_url`, `test_url` | Correct `login_url` to configured portal host; investigate redirects; cross-host redirects are not followed. |
| `http_error` | `http_status`, `reason=http_4xx|http_5xx`, `phase`, `check_status`, `location_host` | Compare portal/test URLs in browser; inspect server/portal status; invalid portal responses. |
| `login_failed` + `verify_status` | `phase=verify`, `verify_status`, `verify_error_code`, `verify_reason`, `location_host`, `error_code`, `reason=unexpected_verify_status` | Login POST may be accepted but internet check still portal/disconnected; verify portal session, success_text, captive portal. |
| `not_on_target_network` | `on_target_network=false`, `current_ssid`, `target_ssid`, `reason`, `ssid_error` | Correct `target_ssid`, Wi-Fi permission, SSID name; or remove `target_ssid`. Portal detection does not require SSID. |
| `status_write` | `phase=status_write`, `reason=permission_denied|disk_full|file_locked|io_error`, `state_path` | Check `paths`, directory permissions, disk, antivirus/locks. |
| `disconnected` | `check_status`, `check_stage`, `reason`, `on_target_network`, `internet_online` | Determine offline vs portal vs filter; run `check`. |
| `captive portal detected` | `check_status=portal_login_needed`, `portal_host`, `location_host`, `cycle_id` | Follow `phase=login` + `phase=verify`. |

## Diagnostic command

```bash
# Local rotated logs
gsbwifi-alive logs inspect

# Friend-supplied file
gsbwifi-alive logs inspect --file /path/to/gsbwifi-alive.log
gsbwifi-alive logs inspect --file /path/to/friend.log --json

# Filters
gsbwifi-alive logs inspect --component daemon
gsbwifi-alive logs inspect --phase login
gsbwifi-alive logs inspect --error-code invalid_credentials
gsbwifi-alive logs inspect --level WARN
gsbwifi-alive logs inspect --recent 50
gsbwifi-alive logs inspect --max-bytes 10000000
```

`logs inspect` prints:

- time range
- levels, components, phases, states, error codes, reasons
- **problem localization** (`component`, `phase`, `cycle_id`, `error_code`, `reason`, `state`, `msg`)
- recent problems
- top repeated values
- recommendations

If a friend sends only `gsbwifi-alive.log`, include rotated `.1`...`.5` when the problem may have rotated. If `--file` points to `gsbwifi-alive.log`, rotated siblings are included. A single custom `.log` file is read alone.

## Safe sharing

1. Prefer:

```bash
gsbwifi-alive logs inspect
gsbwifi-alive logs inspect --json
gsbwifi-alive logs inspect --file gsbwifi-alive.log
```

2. For a sanitized support bundle:

```bash
gsbwifi-alive logs --export --redact-level standard
gsbwifi-alive logs --export --redact-level strict
```

`logs inspect` removes obvious passwords/tokens/cookies/authorization values and checksum-valid T.C. Kimlik No values. `logs --export` additionally applies strict/standard anonymization for SSID/BSSID/MAC/IP/email/hostname/user/local literals + known secrets. **Do not send `.env`, `config.yaml` secrets, screenshots of credentials, raw portal responses, or raw logs if leakage is suspected.**

## What is never logged

- `GSBWIFI_TC_KIMLIK`, `GSBWIFI_SIFRE`, portal password, generated form bodies, session cookies, `JSESSIONID`, `Authorization`, tokens, API keys, private keys.
- Portal response bodies; login/logout response bodies; CAPTCHA/OTP challenges are detected, not printed or solved.
- Checksum-valid T.C. Kimlik No values are masked. Obvious `password`, `sifre`, `secret`, `token`, `authorization`, `cookie`, `jsessionid`, `sessionid`, `api_key`, `private_key`, `GSBWIFI_SIFRE`, `GSBWIFI_TC_KIMLIK` key=value forms are redacted in `logs inspect`.
- Application logs do not print raw `portal.Error.Err`; they print classified `error_code`, `reason`, `http_status`, `phase`, host-only fields.

## Source pointers

- `internal/logx/logger.go`, `secret.go`, `rotate.go`, `export.go`
- `internal/logx/analyze.go`, `internal/cli/logs.go`, `internal/cli/logs_inspect.go`
- `internal/daemon/daemon.go`
- `internal/portal/portal.go`, `reason.go`
- `internal/cli/check.go`, `once.go`, `run.go`, `logout.go`, `config_*.go`
