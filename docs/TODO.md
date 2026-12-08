# TODO — gsbwifi-alive

> **Context Anchor:**
> `gsbwifi-alive` provides a secure cross-platform GSBWIFI captive-portal keep-alive CLI. The current milestone is modular `internal/cli`, robust logging/settings, double-click launchers, reproducible `dist/` builds, verification, and public release. Remaining live checks require real GSBWIFI credentials/network or external NerveDispatch/wifiSentinel installations.

---

## 1. Developer Quick Inbox

*Empty.*

---

## 2. Active Sprint

*Empty. Current milestone verified; see `docs/TODO.DONE.md`.*

---

## 3. High Priority

- [ ] **Live integration:** Run real GSBWIFI smoke test when network + credentials are available.
- [ ] **External integration:** Run NerveDispatch plugin load/action and wifiSentinel `portal_helper_status_cmd="gsbwifi-alive status --json"` checks when installed.
- [ ] **OS verification:** Run double-click launchers on Windows, macOS, and Linux desktop; verify unsigned-app guidance.

---

## 4. Backlog

- [ ] **Windows ACL:** Optionally apply `icacls` `/inheritance:r /grant:r "%USERNAME%:R,W"` automatically for `.env` when requested.
- [ ] **Signed releases:** Add code signing/notarization when certificates are available.

---

## 5. Rejected / Out of Scope

- ~~**CAPTCHA automation:**~~ Never auto-solve CAPTCHA/OTP; report `captcha_required`.
- ~~**Wi-Fi control:**~~ No adapter toggles, network priority, SSID switching, or failover; `wifiSentinel` owns those.
