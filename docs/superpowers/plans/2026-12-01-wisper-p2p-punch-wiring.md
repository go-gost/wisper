# wisper p2p Punch Wiring Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Expose the released p2p Cone ↔ Random fallback (`p2p v0.15.12`, `p2p.PunchConfig`) through wisper's settings, host builder, and config API so the hub can be `spray`, the phone `sockets`, and a save rebuilds the p2p host — without touching the p2p wire or UI.

**Architecture:** wisper already carries `P2PSettings` (config), builds one process-wide p2p host from it (`p2pHostConfig`) and invalidates the host when its signature changes (`p2pHostSig`). This plan adds a `PunchSettings` block to `P2PSettings`, converts it to `p2p.PunchConfig` in `p2pHostConfig`, includes it in `p2pHostSig`, and mirrors it through the GET/PUT config API with validation. The UI is intentionally deferred; the hub uses YAML, the phone uses YAML/API.

**Tech Stack:** Go, wisper module, `gopkg.in/yaml.v3`, existing `p2p v0.15.12`; no new dependencies.

**Spec:** `p2p/docs/superpowers/specs/2026-11-28-p2p-cone-random-punch-design.md` (section 4.1 and the "wisper" bullet).

## Global Constraints

- wisper `go.mod` already pins `github.com/go-gost/p2p v0.15.12`; do not change the p2p version in this plan.
- `P2PSettings.Punch` nil, empty, or `mode: off` must reproduce today's behavior exactly: `p2pHostConfig` leaves `p2p.Config.Punch` nil and the host does not advertise the spray cap.
- Durations in `PunchSettings` are human-readable strings (`sprayEvery`, `socketWindow`, `seedGrace`), matching `QUICSettings`/`P2PTimeoutsSettings`; map them to `p2p.PunchConfig` `time.Duration`.
- Mode is `""`/`off`/`spray`/`sockets`; invalid modes and unparsable/negative durations are rejected before the host changes.
- `p2pHostSig` must include every field that affects the host: a change to any punch field triggers `p2pHost.rebuild`/recreate exactly like `IPv6`/`Transport`.
- No UI work (web-src); no gRPC/proto changes; no p2p wire changes.
- Code comments English only; tests use `GOWORK=off`; never push unless the release step explicitly says so.
- One task commit per task with its Implementation record; the record names the task commit SHA (follow-up docs commit if needed).

## Review Focus

- A `PUT /api/config` that adds `punch.mode: spray` rebuilds the host and old behavior is untouched when the block is absent.
- An invalid mode/duration is rejected without mutating the saved config or rebuilding the host.
- `p2pHostSig` changes for every punch field; a same-value save does not rebuild.
- The hub YAML and phone YAML/API produce the intended roles (`spray`/`sockets`) and the phone still works with the block omitted.
- A p2p `PunchConfig` error from `p2pHostConfig` surfaces through the config API and does not leave a half-built host.

---

### Task 1: `PunchSettings` config, parsing, and validation

**Files:**
- Modify: `config/config.go` (`P2PSettings`, add `PunchSettings`)
- Test: `config/config_test.go` (or a new `config/punch_test.go`)

**Interfaces:**
- `type PunchSettings struct { Mode string; AfterRounds int; SprayPorts int; Sockets int; SprayEvery, SocketWindow, SeedGrace string }` with `yaml:"mode"`/`json:"mode"` style tags and `omitempty` (the p2p design §4.1 includes `Sockets`; the YAML keys follow the p2p/PunchConfig camelCase, the JSON keys follow wisper snake_case)
- `func (p *PunchSettings) Validate() error`
- `func (p *PunchSettings) P2PConfig() (*p2p.PunchConfig, error)`
- `P2PSettings.Punch *PunchSettings` (`yaml:"punch,omitempty" json:"punch,omitempty"`)

Behavior:
- nil/zero/`off` -> `P2PConfig` returns `nil, nil`.
- `spray`/`sockets` accepted; other modes rejected.
- Empty duration strings -> `0` (p2p defaults); non-empty parsed by `time.ParseDuration`; negative rejected.
- Delegate the numeric clamps to p2p's resolver where possible; `Validate` rejects obviously bad values (negative counts, `sprayEvery < 1s`, `socketWindow > 60s`) so the API fails before rebuilding.
- YAML/JSON round-trip preserves the block; `omitempty` means an absent block stays absent.

- [x] **Step 1: Write the failing test**

`config/punch_test.go`:
```go
func TestPunchSettingsYAMLRoundTrip(t *testing.T) { /* unmarshal a p2p.punch block, assert every field, marshal back */ }
func TestPunchSettingsP2PConfig(t *testing.T) {
    // nil / off -> nil
    // spray with durations -> *p2p.PunchConfig{Mode:"spray", SprayEvery:2s, ...}
}
func TestPunchSettingsValidate(t *testing.T) {
    // sprayx, negative counts, sprayEvery 500ms, socketWindow 61s -> error
}
```

- [x] **Step 2: Run test to verify it fails**

Run: `GOWORK=off go test ./config -run 'TestPunchSettings' -count=1`
Expected: FAIL — `PunchSettings` undefined.

- [x] **Step 3: Implement `PunchSettings` and `P2PSettings.Punch`**

Add the type and methods in `config/config.go`; import `p2p` if not already imported for `Faults`; use `time.ParseDuration`; keep the p2p defaults by leaving zero fields zero.

- [x] **Step 4: Run tests to verify they pass**

Run: `GOWORK=off go test ./config -run 'TestPunchSettings' -count=1`
Expected: PASS.

- [x] **Step 5: Commit**

```bash
git add config/config.go config/punch_test.go docs/superpowers/plans/2026-12-01-wisper-p2p-punch-wiring.md
git commit -m "feat(config): add p2p punch settings"
```

**Implementation record**

- Date/status: 2026-12-01; complete.
- Repo/commit: wisper (`github.com/go-gost/wisper`), branch `feat/p2p-punch-wiring`; task subject `feat(config): add p2p punch settings` (this commit).
- Files changed: `config/config.go` (`P2PSettings.Punch`, `PunchSettings`, `Validate`, `P2PConfig`, private duration parser); `config/punch_test.go` (new YAML/JSON round-trip, conversion and validation tests); this plan (Task 1 record and checkboxes).
- Tests/commands and results: RED `GOWORK=off go test ./config -run 'TestPunchSettings' -count=1` failed to build with `PunchSettings`/`P2PSettings.Punch` undefined, as expected. GREEN same command passed (4 tests, 23 subtests) after implementation; `GOWORK=off go test ./config -count=1` passed; `gofmt -l config/config.go config/punch_test.go` produced no output. No full-repo suite run (task scope).
- Review findings and fixes: self-review confirmed nil/empty/`off` return `nil, nil`, empty durations stay zero for p2p defaults, parse/negative/boundary errors are rejected, and large numeric counts are left to p2p's clamps. `P2PConfig` calls `Validate` before building, so no invalid config escapes. No fixes were needed after GREEN.
- Deferred items/limitations: `Validate` duplicates p2p's numeric bounds (1s/60s) because p2p's resolver is internal; p2p still applies its own clamps and validation at host build. YAML keys use p2p's camelCase (`sprayEvery`), JSON keys use wisper's snake_case (`spray_every`); UI, host wiring and API exposure remain Tasks 2–4. No field verification performed.

---

### Task 2: Host builder and signature include the punch block

**Files:**
- Modify: `tunnel/p2p_host.go` (`p2pHostConfig`, `p2pHostSig`)
- Test: `tunnel/p2p_host_test.go`

**Interfaces:**
- `p2pHostConfig(settings *cfg.Settings, hexKey string) (*p2p.Config, error)` sets `conf.Punch` from `settings.P2P.Punch.P2PConfig()` and returns its error.
- `p2pHostSig(s *cfg.Settings) string` includes the punch block (nil/empty distinction and every field); a punch change rebuilds the host.

Behavior:
- `P2P.Punch == nil` -> `conf.Punch == nil`, signature unchanged from today for that block.
- A valid `spray`/`sockets` block -> `conf.Punch` populated; a change to any field changes the signature.
- An invalid block returns an error from `p2pHostConfig` before the host is replaced.

- [x] **Step 1: Write the failing test**

`tunnel/p2p_host_test.go`:
```go
func TestP2PHostConfigPunch(t *testing.T) {
    // nil -> conf.Punch nil
    // spray -> conf.Punch.Mode == "spray", SprayEvery == 2s
    // invalid mode -> error
}
func TestP2PHostSigIncludesPunch(t *testing.T) {
    // base == same; mode/duration change -> different; nil vs empty -> different
}
```

- [x] **Step 2: Run test to verify it fails**

Run: `GOWORK=off go test ./tunnel -run 'TestP2PHostConfigPunch|TestP2PHostSigIncludesPunch' -count=1`
Expected: FAIL — `conf.Punch` not set / sig identical.

- [x] **Step 3: Implement**

In `p2pHostConfig`, after the existing settings mapping, convert and assign `Punch`; return the error. In `p2pHostSig`, include the punch block exactly as the other p2p settings do (the existing signature code shows the pattern).

- [x] **Step 4: Run tests to verify they pass**

Run: `GOWORK=off go test ./tunnel -run 'TestP2PHostConfigPunch|TestP2PHostSigIncludesPunch' -count=1`
Expected: PASS.

- [x] **Step 5: Commit**

```bash
git add tunnel/p2p_host.go tunnel/p2p_host_test.go docs/superpowers/plans/2026-12-01-wisper-p2p-punch-wiring.md
git commit -m "feat(tunnel): build the p2p host with punch settings"
```

**Implementation record**

- Date/status: 2026-12-01; complete.
- Repo/commit: wisper (`github.com/go-gost/wisper`), branch `feat/p2p-punch-wiring`; task subject `feat(tunnel): build the p2p host with punch settings` (this commit).
- Files changed: `tunnel/p2p_host.go` (`p2pHostConfig` maps `settings.P2P.Punch.P2PConfig()` into `p2p.Config.Punch` and propagates its error; `acquire` builds/validates that config before tearing down a live host; `p2pHostSig` plus new `p2pPunchSig` cover every punch field and the absent-vs-empty distinction); `tunnel/p2p_host_test.go` (new config/signature tests and a live-host-preservation test); this plan (Task 2 checkboxes and record).
- Tests/commands and results: RED `GOWORK=off go test ./tunnel -run 'TestP2PHostConfigPunch|TestP2PHostSigIncludesPunch|TestP2PHostInvalidPunchKeepsLiveHost' -count=1` failed as expected (nil `conf.Punch`, invalid blocks accepted, all punch-field signatures identical, invalid block accepted by `acquire`). GREEN same command passed; `GOWORK=off go test ./tunnel -count=1` passed (44.771s); `GOWORK=off go build ./...` passed; `gofmt -l tunnel/p2p_host.go tunnel/p2p_host_test.go` produced no output. No whole-repo suite run (task scope).
- Review findings and fixes: self-review found the pre-existing `acquire` order could tear down a live host on a settings-signature change before config validation, so a bad punch block would leave consumers without a host; fixed by building the config before teardown and assigning the identity key afterwards. Also confirmed nil/empty/`off` leave `conf.Punch` nil, an absent punch component is empty and distinct from an explicit empty block, and no new dependencies were added. External review found one Important issue: `acquire` cancelled the zero-ref grace teardown before config validation, so a failed acquire with a pending timer stranded a live, unowned host holding its relay registration. Fixed by moving `cancelTeardownLocked()` to after a successful `p2pHostConfig` build; validation errors now leave the timer armed and the callback tears the host down after the error returns. `TestP2PHostAcquireFailureKeepsTeardownArmed` overrode the grace to 50ms (TestMain sets it to zero), watched the bug fail (host still live after 2s) and pass after the fix (host gone, refs 0, timer cleared). The review's Minor was fixed by asserting the documented `p2p punch config: ` prefix for the invalid-mode and unparsable-duration cases in `TestP2PHostConfigPunch`. Focused, full-package, build, gofmt and diff-check commands all pass; no other findings.
- Deferred items/limitations: the API/GET-PUT mirror and validation remain Task 3, docs remain Task 4, and UI remains out of scope. An explicit `off` block with extra fields still changes the signature (and rebuilds the host) even though `conf.Punch` is nil; this follows the requirement that every field participates in the signature. No field verification performed.

---

### Task 3: Config API round-trip, validation, and host rebuild

**Files:**
- Modify: `api/config_handler.go` (`P2PSettingsResp`, GET, PUT, `validateP2PSettings`, `p2pChanged`)
- Test: `api/config_handler_test.go` (or `api/p2p_test.go`)

**Interfaces:**
- `P2PSettingsResp.Punch *config.PunchSettings` (`json:"punch,omitempty"`)
- GET copies `cfg.Settings.P2P.Punch`; PUT maps it back and calls `Validate`/`P2PConfig` before saving.
- `p2pChanged` includes punch changes; a change triggers the existing `p2pHost` rebuild.
- Invalid punch -> HTTP 400 with the validation error; no save, no rebuild.

- [x] **Step 1: Write the failing test**

`api/config_handler_test.go`:
```go
func TestConfigP2PPunchRoundTrip(t *testing.T) {
    // GET -> no punch; PUT spray; GET -> spray + durations; host rebuild called
}
func TestConfigP2PPunchInvalid(t *testing.T) {
    // PUT mode "sprayx" / sprayEvery "500ms" -> 400; saved config unchanged
}
```

- [x] **Step 2: Run test to verify it fails**

Run: `GOWORK=off go test ./api -run 'TestConfigP2PPunch' -count=1`
Expected: FAIL — unknown field / no rebuild.

- [x] **Step 3: Implement**

Add `Punch` to the response/request mapping; validate with `PunchSettings.Validate()`; include it in the `p2pChanged` comparison and the `cfg.Settings.P2P` assignment; keep the existing rebuild path.

- [x] **Step 4: Run tests to verify they pass**

Run:
`GOWORK=off go test ./api -run 'TestConfigP2PPunch' -count=1`
`GOWORK=off go test ./config ./tunnel ./api -count=1`
Expected: PASS.

- [x] **Step 5: Commit**

```bash
git add api/config_handler.go api/config_handler_test.go docs/superpowers/plans/2026-12-01-wisper-p2p-punch-wiring.md
git commit -m "feat(api): expose p2p punch settings"
```

**Implementation record**

- Date/status: 2026-12-01; complete.
- Repo/commit: wisper (`github.com/go-gost/wisper`), branch `feat/p2p-punch-wiring`; task commit `e4989fa` (`feat(api): expose p2p punch settings`).
- Files changed: `api/config_handler.go` (`P2PSettingsResp.Punch`, GET/PUT mapping, `punchSettingsEqual` in the change gate, `PunchSettings.Validate` in `validateP2PSettings`); `api/config_handler_test.go` (new round-trip/rebuild and rejection tests); this plan (Task 3 record and checkboxes).
- Tests/commands and results: RED `GOWORK=off go test ./api -run 'TestConfigP2PPunch' -count=1 -v` failed for the intended reasons — punch missing from the PUT response, invalid mode/duration accepted with 200, and a punch-only change not rebuilding the running host consumer. GREEN the same command passed (2 tests, 2 subtests); `GOWORK=off go test ./config ./tunnel ./api -count=1` passed (0.216s / 45.084s / 134.742s); `GOWORK=off go build ./...` passed; `GOWORK=off go vet ./api` and `git diff --check` passed; `gofmt` applied to both Go files.
- Review findings and fixes: self-review confirmed validation runs before `cfg.Get()`/save, the fresh `config.P2PSettings` literal never mutates the shallow-copied previous `Punch` pointer, value comparison makes a punch-only edit change the host signature while an identical save does not, and GET omits `punch` for an unconfigured block. The first test draft failed for a non-feature reason (a non-UUID entrypoint ID); the fixture was corrected before the recorded RED run. No further findings after GREEN.
- Deferred items/limitations: `Punch.Validate` is called explicitly rather than `P2PConfig` (which validates again at host build); the API rejects bad values before saving, and p2p still clamps numeric budgets when the host is built. UI controls and documentation remain out of Task 3 (Task 4 handles docs; UI is out of scope). No field verification performed.

---

### Task 4: Hub/phone configuration, docs, and release handoff

**Files:**
- Modify: `docs/` or the repo's example config (`wisper.yaml` sample) and the release notes/plan
- Test: the YAML/API examples are loaded in a test or a documented `go test` fixture

**Interfaces:**
- Hub YAML: `p2p: { punch: { mode: spray } }`; phone YAML/API: `punch: { mode: sockets }`.
- The block is optional; omitting it preserves today's behavior.
- Document that the UI is not wired yet and the feature is field-unverified until Task 9 (real pi + Pixel 9).

- [x] **Step 1: Add the example and a load test**

Hub (`settings.p2p.punch.mode: spray`) and phone (`settings.p2p.punch.mode: sockets`) YAML plus the phone `PUT /api/config` JSON (`{"p2p":{"punch":{"mode":"sockets"}}}`) are in `README.md` and `docs/p2p-integration.md` (indexed in `docs/README.md`). `config/testdata/{punch-hub.yaml,punch-phone.yaml,punch-phone.json}` hold the exact examples; `config/punch_example_test.go` loads the YAML files through `Config.load()` and the JSON through `config.Settings`, then asserts the parsed mode and its `p2p.PunchConfig` conversion.

- [x] **Step 2: Run the load test**

Run: `GOWORK=off go test ./config -run 'TestPunchExample' -count=1`
Result: PASS (3 subtests: hub YAML, phone YAML, phone API JSON).

- [x] **Step 3: Update the plan/release notes**

Recorded the hub/phone settings, optional-field defaults/bounds, GET/PUT behavior (validate before save, reject with 400, rebuild on change), UI deferral, field-unverified warning, and the release handoff in `README.md`, `docs/p2p-integration.md`, and below.

- [x] **Step 4: Commit**

```bash
git add docs config api tunnel docs/superpowers/plans/2026-12-01-wisper-p2p-punch-wiring.md
git commit -m "docs(wisper): document the p2p punch wiring"
```

**Implementation record**

- Date/status: 2026-12-01; complete.
- Repo/commit: wisper (`github.com/go-gost/wisper`), branch `feat/p2p-punch-wiring`; task commit `docs(wisper): document the p2p punch wiring` (`b8596a5`), plus review-fix follow-up commit `docs(wisper): avoid a partial p2p PUT` (this commit).
- Files changed: `README.md` (user-facing opt-in punch config, hub/phone YAML and API examples, UI/field warnings); `docs/p2p-integration.md` (role semantics, exact hub/phone/API snippets, optional fields and defaults, validation/rebuild behavior, release handoff and field-verification checklist); `docs/README.md` (index description); `config/punch_example_test.go` (new `TestPunchExample`); `config/testdata/punch-hub.yaml`, `config/testdata/punch-phone.yaml`, `config/testdata/punch-phone.json` (new examples); this plan (Task 4 checkboxes, record, release note wording).
- Tests/commands and results: initial `GOWORK=off go test ./config -run 'TestPunchExample' -count=1 -v` PASS — hub YAML, phone YAML and phone API JSON subtests all passed (0.004s). After the review fixes, re-ran `GOWORK=off go test ./config -run 'TestPunchExample' -count=1 -v` → PASS (3 subtests, `ok github.com/go-gost/wisper/config 0.005s`), `GOWORK=off go build ./...` → PASS (no output), `gofmt -l .` → no output, `git diff --check` → no output. No whole-repo suite run (task scope). No RED phase: tasks 1–3 had already implemented the parsed fields, so the load test was written as a green documentation regression guard.
- Review findings and fixes: self-review caught that a bare `p2p:` snippet is not a valid `wisper.yaml` root, so all YAML examples use the real `settings.p2p.punch` nesting while the API body uses `p2p.punch`; the fixtures match the documented examples and are parsed by the production `Config.load()` / JSON settings paths. Confirmed no UI files, dependencies, p2p version, or runtime code changed, and that omission/`off` is documented as unchanged behavior. External review then found one Important issue: the README's copy-pasteable curl sent only `p2p.punch`, but `PUT /api/config` replaces the whole `p2p` object (`api/config_handler.go:161-176`), silently erasing `derp`, `stun`, `direct`, `transport`, etc. Fixed in the follow-up commit (this commit) by showing the full `p2p` object and an unmistakable merge warning beside the curl. Two Minors from the same review were also fixed: `docs/p2p-integration.md` now states that JSON/API durations are quoted `time.ParseDuration` strings (with examples and the HTTP 400 on numbers), and `config/punch_example_test.go`'s comment now says the JSON subtest uses the same JSON tags as `PUT /api/config` rather than claiming to exercise the API handler. Re-ran the load test, build, gofmt and diff check; see `task-4-report.md`. No behavior code changed.
- Deferred items/limitations: UI control remains unwired (YAML/API only); Task 9 real pi + Pixel 9 field verification is not done, so the feature stays field-unverified; APK build/release was not performed here (no Docker in this pod); no p2p wire/version changes.

---

## Release handoff (after the plan)

- Build/verify the hub image (`gogost/wisper:latest` from wisper `main`); deploy on the pi with `docker compose pull && docker compose up -d`; set hub `p2p.punch.mode: spray` in the hub YAML.
- Build the phone APK (requires Docker; this pod has none) or use the existing APK with the phone YAML/API `p2p.punch.mode: sockets`.
- Run Task 9 field verification: hub log `direct established ... peerAddr=39.144.43.x`, doctor `punch mode: spray`, and the `off` control stays on relay.
- Until then, release notes must say the feature is **field-unverified**. Suggested wording: "Optional cone ↔ random p2p punch fallback (`p2p.punch.mode`: `spray` on the hub, `sockets` on the phone); YAML/API only, no UI yet; field-unverified pending pi + Pixel 9 validation."

---

## Final whole-branch review fix wave

**Important — `Validate` missed p2p's `seedGrace` upper bound.** p2p's
`resolvePunch` rejects `seedGrace > 60s` at host build, but wisper accepted it,
so a PUT with `"seed_grace": "61s"` returned 200, saved the invalid config and
rebuilt the host before failing later in `p2pHostConfig`. Added the symmetric
60s check, with the same shared window helper used for `socketWindow`, plus
config and API regression cases. The docs now state that wisper enforces the
cap itself. Minors fixed in the same pass: production-entry-point `P2PConfig`
rejection rows for every invalid category, an independent expected snapshot in
the "saved config unchanged after 400" API test, and a complete (non-partial)
`p2p` object plus explicit warning in `docs/p2p-integration.md`'s API example.

**Implementation record**

- Date/status: 2026-12-01; complete.
- Repo/commit: wisper (`github.com/go-gost/wisper`), branch `feat/p2p-punch-wiring`; fix commit `164b592bce766f0bbb013e5b666dd5953850786a` (`fix(config): enforce the p2p seed grace bound`), followed by a docs-only commit inlining this SHA; the full report is a local gitignored SDD artifact.
- Files changed: `config/config.go` (`maxPunchWindow`, shared `checkWindow` bound used by both `socketWindow` and `seedGrace`); `config/punch_test.go` (`P2PConfig` rejection rows for unknown mode, negative counts, sub-second spray, >60s windows; `Validate` seedGrace row); `api/config_handler_test.go` (independent pre-PUT snapshot, full invalid-body table rows, 61s seedGrace 400 row); `README.md` and `docs/p2p-integration.md` (wisper-enforced cap, full API object and partial-PUT warning); this plan (this record).
- Tests/commands and results: RED `GOWORK=off go test ./config -run 'TestPunchSettings' -count=1` failed on `Validate()/P2PConfig() error = <nil>` for `seedGrace: "61s"`; RED `GOWORK=off go test ./api -run 'TestConfigP2PPunchInvalid' -count=1` failed with `PUT invalid punch = 200` for the same input. GREEN focused `GOWORK=off go test ./config -run 'TestPunchSettings' -count=1` and `GOWORK=off go test ./api -run 'TestConfigP2PPunch' -count=1` both passed. Full focused suites: `GOWORK=off go test ./config -count=1` ok (0.235s), `GOWORK=off go test ./api -count=1` ok (130.046s); `GOWORK=off go build ./...` passed; `gofmt -l .` and `git diff --check` produced no output. The 45s tunnel suite was skipped because no `tunnel/` code changed; the known-flaky full-repo suite was not run by instruction.
- Review findings and fixes: this is the fix for the final whole-branch review's one Important finding and its four Minors (three low-risk ones plus the optional helper). No new findings; no p2p version/wire change, no UI work, no release execution, no Task 9.
- Deferred items/limitations: UI remains unwired and Task 9 field verification is still outstanding; numeric budget clamps remain p2p's responsibility. Full report: `.superpowers/sdd/2026-12-01-wisper-p2p-punch-wiring/final-fix-report.md`.
