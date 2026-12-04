# tungo 上游可配置（relay + 可选传输 + 可选 p2p）Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the `tungo` entrypoint's upstream configurable — with no `peer` it dials an arbitrary gost relay server over `tcp|tls|ws|wss`, with a `peer` it keeps today's `relay + tcp` p2p behavior byte for byte.

**Architecture:** The entrypoint already terminates flows with `x/handler/tungo` and dials them through a one-node gost chain. Today `init()` hardcodes that node (`relay` connector, `tcp` dialer, p2p metadata). This plan moves the node's shape into a `tunnel.UpstreamOptions` value carried on `tunnel.Options`, assembles the node from it, gates every p2p touch on `peer != ""`, and carries the value through config, API, and UI. `x/` does not change.

**Tech Stack:** Go (wisper module, `go-gost/x v0.34.1`), `gopkg.in/yaml.v3`, Lit + TypeScript web UI (Vite). No new dependencies.

**Spec:** `wisper/docs/superpowers/specs/2026-12-04-wisper-tungo-upstream-design.md`

## Global Constraints

- Only the `relay` connector. Transports are exactly `tcp`, `tls`, `ws`, `wss`; empty means `tcp`.
- `peer != ""` means `relay + tcp` and nothing else: any other transport, `addr`, `server_name`, `path` or credentials in that mode is a validation error, never silently ignored.
- `peer == ""` must not touch the p2p host: no `AcquireP2PHost`, no provider registration, no punch.
- Existing p2p configs (`peer` only) must assemble byte-identical to today; `Endpoint()` keeps returning the peer key.
- `insecure` defaults to `false`, which must map to `TLSConfig.Secure = true` (gost's own default is the opposite).
- A peerless entrypoint never receives the `tungoDefaultDNS` value `192.168.100.100`.
- `x/` stays untouched; wisper `go.mod` stays on `github.com/go-gost/x v0.34.1`.
- Code comments are English only; UI copy goes through `t()` with `en.ts`/`zh.ts` key parity; `web/` is a tracked build artifact and must be rebuilt with `make web-force`.
- Tests: `cd /root/code/go-gost/wisper && go test ./tunnel/... ./config/... ./api/...`. `GOWORK=off` is valid here only because `x/` is unchanged.
- Commit after every task, with that task's Implementation record in this file. Commit only; never push.

## Review Focus

- A tungo with neither `peer` nor `upstream.addr` (a hand-edited config or an old form) must fail with a clear error instead of starting a device that can dial nothing.
- A `PUT /api/entrypoints/{id}` that omits `upstream` must keep the old upstream (and a peerless one must keep its `addr`), because the UI GET→edit→PUT cycle never resends what it was not given.
- An upstream `password` must survive that same GET→edit→PUT cycle: the response never echoes it, so an omitted password means "keep", not "clear".
- Switching an existing p2p tungo to a direct upstream must succeed — carried-forward `direct`/`blocked_peers` from the old object must not turn the save into a validation error.
- A typo in `transport`, or `transport: tls` together with a `peer`, must be rejected before a device is armed.

---

### Task 1: `tunnel.UpstreamOptions` — shape, defaults, validation

**Files:**
- Create: `tunnel/upstream.go`
- Modify: `tunnel/tunnel.go` (add `Upstream` to `Options`, add `UpstreamOption`)
- Test: `tunnel/upstream_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces:
  - `const ( UpstreamTransportTCP = "tcp"; UpstreamTransportTLS = "tls"; UpstreamTransportWS = "ws"; UpstreamTransportWSS = "wss"; DefaultUpstreamTransport = UpstreamTransportTCP; DefaultUpstreamWSPath = "/ws" )`
  - `type UpstreamOptions struct { Addr, Transport, ServerName string; Insecure bool; Path, Username, Password string }`
  - `func (o *UpstreamOptions) Normalize()`
  - `func (o UpstreamOptions) Validate(hasPeer bool) error`
  - `func (o UpstreamOptions) IsZero() bool`
  - `func UpstreamOption(u *UpstreamOptions) Option`
  - `tunnel.Options.Upstream *UpstreamOptions`

Behavior:
- `Normalize`: trim `Addr`/`ServerName`/`Username`; `Transport == ""` -> `tcp`; for `ws`/`wss`, `Path == ""` -> `/ws`; for `tcp`/`tls`, leave `Path` untouched.
- `IsZero` (after `Normalize`): true when `Addr`, `ServerName`, `Path`, `Username`, `Password` are all empty, `Insecure` is false, and `Transport` is `""` or `tcp`.
- `Validate(true)`: `!IsZero()` -> `upstream is fixed to relay+tcp over p2p: leave upstream empty`.
- `Validate(false)`: empty `Addr` -> `upstream.addr is required without a peer`; `net.SplitHostPort(Addr)` error -> `upstream.addr must be host:port`; unknown transport -> `upstream.transport %q is not one of tcp|tls|ws|wss`; `Path` not empty and not starting with `/` -> `upstream.path must start with /`.
- `UpstreamOption` stores a copy of the struct, never the caller's pointer.
- `Validate` has a value receiver and must not mutate the caller's value; persisting the defaults is the caller's job (`Normalize` before storing/assembling).

- [ ] **Step 1: Write the failing test**

`tunnel/upstream_test.go`:

```go
func TestUpstreamNormalize(t *testing.T)      // "" transport -> tcp; ws/wss "" path -> /ws; tcp path untouched; fields trimmed
func TestUpstreamValidate(t *testing.T)       // table: hasPeer zero / hasPeer with transport tls / no peer no addr / no peer bad addr / bad transport / bad path / valid tcp / valid wss
func TestUpstreamIsZero(t *testing.T)         // zero struct and {Transport:"tcp"} are zero; any addr/credential/server_name/path/insecure is not
func TestUpstreamOptionCopies(t *testing.T)   // mutating the caller's struct after UpstreamOption does not change Options.Upstream
```

Each error case asserts the exact message string above.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /root/code/go-gost/wisper && go test ./tunnel/ -run 'TestUpstream' -v`
Expected: FAIL — `undefined: UpstreamOptions`.

- [ ] **Step 3: Implement `tunnel/upstream.go` and the `Options` field**

Signatures exactly as in Interfaces; no other behavior.

- [ ] **Step 4: Run test to verify it passes**

Run: `cd /root/code/go-gost/wisper && go test ./tunnel/ -run 'TestUpstream' -v`
Expected: PASS.

- [ ] **Step 5: Run the package tests**

Run: `cd /root/code/go-gost/wisper && go test ./tunnel/`
Expected: PASS (the new `Options` field is additive; existing tests must be untouched).

- [ ] **Step 6: Commit**

```bash
cd /root/code/go-gost/wisper
git add tunnel/upstream.go tunnel/tunnel.go tunnel/upstream_test.go docs/superpowers/plans/2026-12-04-wisper-tungo-upstream.md
git commit -m "feat(tunnel): add UpstreamOptions for tungo upstream"
```

Append the Implementation record for Task 1 to this plan before committing (record format at the end of this file).

---

### Task 2: Assemble the chain node from the upstream (and keep the p2p shape)

**Files:**
- Modify: `tunnel/entrypoint/tungo.go` (node assembly in `init`, blank imports)
- Test: `tunnel/entrypoint/tungo_upstream_test.go` (new)

**Interfaces:**
- Consumes: `tunnel.UpstreamOptions`, `tunnel.UpstreamTransport*`, `tunnel.DefaultUpstreamWSPath` (Task 1).
- Produces: `func applyUpstream(node *xconfig.NodeConfig, peerKey, provider string, up *tunnel.UpstreamOptions)` — package-level, owns `Addr`, `Connector`, `Dialer`, `Connector.Auth`, `Dialer.TLS` and the `p2p`/`ws.*` metadata. `init()` calls it and then keeps only its existing hop/`Bypasses` work.

Behavior table (this is the test's assertion list):

| peerKey | up | node |
|---|---|---|
| non-empty | zero | `Addr=peerKey`, `Connector.Type="relay"`, `Connector.Auth=nil`, `Dialer.Type="tcp"`, `Dialer.TLS=nil`, `Metadata["p2p"]=provider`, no `ws.host`/`ws.path` |
| "" | `{Addr, tcp}` | `Addr=up.Addr`, relay, `Dialer.Type="tcp"`, `Dialer.TLS=nil`, no `Metadata["p2p"]` |
| "" | `{Addr, tls}` | `Dialer.Type="tls"`, `Dialer.TLS.Secure=true` by default, `ServerName=up.ServerName` |
| "" | `{Addr, tls, Insecure:true}` | `Dialer.TLS.Secure=false` |
| "" | `{Addr, ws}` | `Dialer.Type="ws"`, `Metadata["ws.path"]="/ws"`, `Metadata["ws.host"]` only when `ServerName != ""` |
| "" | `{Addr, wss}` | `Dialer.Type="wss"`, `Dialer.TLS.Secure=true`, `Metadata["ws.path"]="/ws"` |
| "" | `{Addr, tcp, Username, Password}` | `Connector.Auth = &xconfig.AuthConfig{Username, Password}` |

Also: `Metadata["tunnel.id"]` and `Metadata["record.mode"]` from `tunnel.ChainConfig` survive (the existing test pins this for the p2p path).

- [ ] **Step 1: Write the failing test**

`tunnel/entrypoint/tungo_upstream_test.go`:

```go
func TestApplyUpstreamP2PKeepsTodayShape(t *testing.T)   // row 1 + tunnel.id/record.mode survive
func TestApplyUpstreamDirectMatrix(t *testing.T)          // rows 2-7, table-driven
func TestTungoInitRequiresPeerOrUpstream(t *testing.T)    // NewTungoEntryPoint with neither -> init() returns "upstream.addr is required without a peer" (same message as Task 1)
func TestTungoInitRejectsTransportWithPeer(t *testing.T)  // peer + Transport: "tls" -> init() returns "upstream is fixed to relay+tcp over p2p: leave upstream empty"
```

Build the node with `tunnel.ChainConfig(id, name, "off").Hops[0].Nodes[0]` so the test exercises the real seed metadata, then call `applyUpstream`.

- [ ] **Step 2: Run test to verify it fails**

Run: `cd /root/code/go-gost/wisper && go test ./tunnel/entrypoint/ -run 'TestApplyUpstream|TestTungoInit' -v`
Expected: FAIL — `undefined: applyUpstream`.

- [ ] **Step 3: Implement `applyUpstream` and call it from `init`**

Replace the block in `tungo.go:200-228` (the `nodeMD` merge, `node.Addr`, `node.Connector`, `node.Dialer` assignments) with a call to `applyUpstream(node, s.peer, s.provider, s.opts.Upstream)`. Keep the `hop.Bypasses` line and everything else.

**Both peer checks become upstream validation.** `init()` currently returns `errors.New("tungo entrypoint requires a peer public key")` when `s.peer == ""` (around `tungo.go:160`), and `RunContext` repeats it (around `tungo.go:373`). Replace both with the same rule: build a local `UpstreamOptions` value from `s.opts.Upstream` (zero value when nil), call `Normalize()` then `Validate(s.peer != "")`, and return that error. Update `TestTungoEntryPointRequiresPeer` in `tungo_test.go` accordingly — its expected message becomes the upstream error from Task 1.

Add blank imports: `_ "github.com/go-gost/x/dialer/tls"`, `_ "github.com/go-gost/x/dialer/ws"` (the ws package also registers `wss`).

- [ ] **Step 4: Run test to verify it passes**

Run: `cd /root/code/go-gost/wisper && go test ./tunnel/entrypoint/ -run 'TestApplyUpstream|TestTungoInit' -v`
Expected: PASS.

- [ ] **Step 5: Run the existing tungo tests**

Run: `cd /root/code/go-gost/wisper && go test ./tunnel/entrypoint/`
Expected: PASS — `TestTungoEntryPointServiceConfig` must still see `relay` + `tcp` + `metadata.p2p`.

- [ ] **Step 6: Commit**

```bash
cd /root/code/go-gost/wisper
git add tunnel/entrypoint/tungo.go tunnel/entrypoint/tungo_upstream_test.go docs/superpowers/plans/2026-12-04-wisper-tungo-upstream.md
git commit -m "feat(tungo): assemble the chain node from the upstream"
```

---

### Task 3: Gate every p2p touch on `peer != ""`

**Files:**
- Modify: `tunnel/entrypoint/tungo.go` (seam var + conditionals in `RunContext`/`Close`)
- Modify: `tunnel/entrypoint/entrypoint.go` (`RestartP2PRunning` predicate)
- Test: `tunnel/entrypoint/tungo_upstream_test.go`, `tunnel/entrypoint/restart_p2p_test.go`

**Interfaces:**
- Consumes: `tunnel.Options.Peer`, and the existing device seams (`newDeviceListener`, `useDeviceListener`, `failingDeviceListener`).
- Produces:
  - `var acquireP2PHost = tunnel.AcquireP2PHost` (package var, so a test can count calls)
  - `func consumesP2PHost(ep EntryPoint) bool` (in `entrypoint.go`), used by `RestartP2PRunning`.

Behavior:
- `RunContext`: when `s.peer == ""`, skip `acquireP2PHost`, `registry.P2PRegistry().Register`, and the punch goroutine. `acquired` stays false, so `Close` releases nothing.
- `Close`: unchanged code is fine once `acquired`/provider registration are conditional — verify by test.
- `consumesP2PHost`: true for `P2PEntryPoint`, `TunEntryPoint`, and `TungoEntryPoint` with `Options().Peer != ""`; false for everything else, including a peerless tungo.

- [ ] **Step 1: Write the failing tests**

In `tunnel/entrypoint/tungo_upstream_test.go`:

```go
func TestTungoPeerlessRunSkipsP2PHost(t *testing.T) {
    // upstream-only tungo + failingDeviceListener; swap acquireP2PHost for a counter.
    // RunContext must return the device error, the counter must stay 0,
    // and registry.P2PRegistry().IsRegistered("tungo-ep-"+id) must be false.
}
func TestTungoP2PRunAcquiresHost(t *testing.T) {
    // same swap, peer set: counter must be 1 after a RunContext that reaches the device step.
}
```

In `tunnel/entrypoint/restart_p2p_test.go` (extend the existing fake with a `peer string` field returned from `Options()`):

```go
func TestConsumesP2PHost(t *testing.T) {
    // p2p -> true; tun -> true; tungo with peer -> true;
    // tungo without peer -> false; tcp -> false; udp -> false
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /root/code/go-gost/wisper && go test ./tunnel/entrypoint/ -run 'TestTungoPeerlessRunSkipsP2PHost|TestTungoP2PRunAcquiresHost|TestConsumesP2PHost' -v`
Expected: FAIL — `undefined: acquireP2PHost` / `undefined: consumesP2PHost`.

- [ ] **Step 3: Implement the seam, the conditionals and the predicate**

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /root/code/go-gost/wisper && go test ./tunnel/entrypoint/ -run 'TestTungoPeerlessRunSkipsP2PHost|TestTungoP2PRunAcquiresHost|TestConsumesP2PHost' -v`
Expected: PASS.

- [ ] **Step 5: Run the whole entrypoint package**

Run: `cd /root/code/go-gost/wisper && go test ./tunnel/entrypoint/`
Expected: PASS, including the pre-existing `TestRestartP2PRunningSkipsOtherEntrypoints`.

- [ ] **Step 6: Commit**

```bash
cd /root/code/go-gost/wisper
git add tunnel/entrypoint/tungo.go tunnel/entrypoint/entrypoint.go tunnel/entrypoint/tungo_upstream_test.go tunnel/entrypoint/restart_p2p_test.go docs/superpowers/plans/2026-12-04-wisper-tungo-upstream.md
git commit -m "feat(tungo): gate p2p host use on a configured peer"
```

---

### Task 4: Persist the upstream and report it as the endpoint

**Files:**
- Modify: `config/config.go` (add `config.Upstream`, `Tunnel.Upstream`)
- Modify: `tunnel/upstream.go` (`UpstreamFromConfig`, `ToConfig`)
- Modify: `tunnel/entrypoint/entrypoint.go` (`LoadConfig`, `SaveConfig` literals)
- Modify: `tunnel/tunnel.go` (`LoadConfig`, `SaveConfig`, `restartTunnels` literal — symmetry only)
- Modify: `tunnel/entrypoint/tungo.go` (`Options()` copies the pointer; `Endpoint()` derives from the upstream)
- Test: `tunnel/upstream_test.go`, `tunnel/entrypoint/tungo_upstream_test.go`

**Interfaces:**
- Consumes: `tunnel.UpstreamOptions` (Task 1).
- Produces:
  - `type Upstream struct { Addr, Transport, ServerName string; Insecure bool; Path, Username, Password string }` in `config`, with `yaml:"addr,omitempty" json:"addr,omitempty"` style tags (`server_name`, `path`, `username`, `password` snake_case) and `Tunnel.Upstream *Upstream`.
  - `func UpstreamFromConfig(u *config.Upstream) *UpstreamOptions`
  - `func (o *UpstreamOptions) ToConfig() *config.Upstream`
  - `tungoEntryPoint.Endpoint()` returns `peer` when set, else `opts.Upstream.Addr`, else `""`.

Behavior:
- `LoadConfig` maps `cfg.Upstream` into `tunnel.Options.Upstream`; `SaveConfig` maps back. `nil` stays `nil` in both directions.
- `Options()` returns `opts` with `Upstream` deep-copied (same reason `Rules` is cloned: an API carry-forward must not mutate a live entrypoint).

- [ ] **Step 1: Write the failing tests**

```go
// config: YAML round-trip of a Tunnel with an upstream block (all fields, omitempty keeps an absent block absent)
func TestUpstreamConfigYAMLRoundTrip(t *testing.T)

// tunnel: nil <-> nil; full struct <-> full struct
func TestUpstreamConfigMapping(t *testing.T)

// entrypoint: build a peerless tungo with an upstream, Add + Close + SaveConfig,
// then read wisper.yaml and assert every upstream field; LoadConfig and assert
// Get(id).Options().Upstream matches; Endpoint() == upstream addr.
// Mirror TestTungoRulesRoundTrip's setup (t.Chdir, XDG_CONFIG_HOME, Delete loop).
func TestTungoUpstreamRoundTrip(t *testing.T)

// peer set: Endpoint() still returns the peer key (regression guard)
func TestTungoEndpointPrefersPeer(t *testing.T)
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /root/code/go-gost/wisper && go test ./config/ ./tunnel/ ./tunnel/entrypoint/ -run 'TestUpstreamConfig|TestTungoUpstreamRoundTrip|TestTungoEndpointPrefersPeer' -v`
Expected: FAIL — `undefined: Upstream` (config) / `undefined: UpstreamFromConfig`.

- [ ] **Step 3: Implement the config type, the mapping, the literals and `Endpoint()`**

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /root/code/go-gost/wisper && go test ./config/ ./tunnel/ ./tunnel/entrypoint/ -run 'TestUpstreamConfig|TestTungoUpstreamRoundTrip|TestTungoEndpointPrefersPeer' -v`
Expected: PASS.

- [ ] **Step 5: Run the three packages**

Run: `cd /root/code/go-gost/wisper && go test ./config/ ./tunnel/ ./tunnel/entrypoint/`
Expected: PASS — including `TestTungoRulesRoundTrip` (the Save/Load literals must not drop `Rules`).

- [ ] **Step 6: Commit**

```bash
cd /root/code/go-gost/wisper
git add config/config.go tunnel/upstream.go tunnel/tunnel.go tunnel/entrypoint/entrypoint.go tunnel/entrypoint/tungo.go tunnel/upstream_test.go tunnel/entrypoint/tungo_upstream_test.go docs/superpowers/plans/2026-12-04-wisper-tungo-upstream.md
git commit -m "feat(tungo): persist the upstream in the entrypoint config"
```

---

### Task 5: API — request, validation, PUT semantics, response

**Files:**
- Modify: `api/entrypoint_handler.go`
- Modify: `api/tunnel_handler.go`
- Test: `api/entrypoint_upstream_test.go` (new)

**Interfaces:**
- Consumes: `tunnel.UpstreamOptions`, `tunnel.UpstreamTransport*`, `UpstreamFromConfig`/`ToConfig` (Tasks 1, 4).
- Produces:
  - `type upstreamRequest struct { Addr, Transport, ServerName string; Insecure bool; Path, Username string; Password *string }` with JSON tags `addr`, `transport`, `server_name`, `insecure`, `path`, `username`, `password`
  - `entrypointCreateRequest.Upstream *upstreamRequest` (`json:"upstream,omitempty"`)
  - `func (r *entrypointCreateRequest) toOptions(oldUpstream *tunnel.UpstreamOptions) []tunnel.Option` (replaces the current `toOptions()`; create passes `nil`)
  - `func resolveUpdateRequest(oldOpts tunnel.Options, req *entrypointCreateRequest)` — applies every carry-forward rule in one place
  - `type upstreamJSON struct { Addr, Transport, ServerName string; Insecure bool; Path, Username string; HasPassword bool }` and `tunnelOptionsResp.Upstream *upstreamJSON` (`json:"upstream,omitempty"`)

Behavior:
- `resolveUpdateRequest`: carry `Rules` forward when `nil` (unchanged); carry `BlockedPeers`/`Direct` forward **only when `req.Peer != ""`**; resolve `req.Upstream`: `nil` block -> keep `oldOpts.Upstream`; non-nil block with `Password == nil` -> keep the old password when the old upstream exists; finally `Normalize()` the resolved value so the defaults (`tcp`, `/ws`) are what gets stored.
- `validateTungoEntryPoint`: exactly one of `peer`/`upstream.addr`; run `UpstreamOptions.Validate(peer != "")`; keep the device-field checks. For a peerless request, an explicitly provided `direct`/`blocked_peers`/non-empty `share_lan` is an error naming that field.
- `validateTungoSplit(r, hasPeer bool)`: the `tungoDefaultDNS` fill applies only when `hasPeer`.
- Response: never echo the password; `has_password` is `true` when the stored upstream has one.

- [ ] **Step 1: Write the failing tests**

`api/entrypoint_upstream_test.go`:

```go
func TestValidateEntryPointRequestUpstream(t *testing.T) {
    // table: no peer + no addr -> "peer or upstream.addr is required"; both -> mutually exclusive;
    // bad transport; peer + tls -> "upstream is fixed to relay+tcp over p2p: leave upstream empty";
    // path without "/"; peerless + direct=true -> error; peerless + blocked_peers -> error;
    // peerless valid upstream -> nil error and dns stays empty.
}
func TestResolveUpdateRequestCarryForward(t *testing.T) {
    // omitted upstream keeps the old block; nil password keeps the old password;
    // explicit "" clears it; switching to peerless drops carried direct/blocked_peers;
    // rules still carry forward.
}
func TestToOptionsMapsUpstream(t *testing.T) {
    // every field lands on tunnel.Options.Upstream; a nil block stays nil.
}
func TestEntrypointResponseUpstream(t *testing.T) {
    // a live peerless tungo object (constructed with entrypoint.NewTungoEntryPoint,
    // not through HTTP) -> options.upstream has has_password true and no password field.
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `cd /root/code/go-gost/wisper && go test ./api/ -run 'TestValidateEntryPointRequestUpstream|TestResolveUpdateRequestCarryForward|TestToOptionsMapsUpstream|TestEntrypointResponseUpstream' -v`
Expected: FAIL — `undefined: upstreamRequest` / `toOptions` arity mismatch.

- [ ] **Step 3: Implement the request/response types, validation and `resolveUpdateRequest`**

Wire `handleCreateEntrypoint` (`toOptions(nil)`) and `handleUpdateEntrypoint` (`resolveUpdateRequest(oldOpts, &req)` then `req.toOptions(oldOpts.Upstream)`).

- [ ] **Step 4: Run tests to verify they pass**

Run: `cd /root/code/go-gost/wisper && go test ./api/ -run 'TestValidateEntryPointRequestUpstream|TestResolveUpdateRequestCarryForward|TestToOptionsMapsUpstream|TestEntrypointResponseUpstream' -v`
Expected: PASS.

- [ ] **Step 5: Run the api package**

Run: `cd /root/code/go-gost/wisper && go test ./api/`
Expected: PASS.

- [ ] **Step 6: Commit**

```bash
cd /root/code/go-gost/wisper
git add api/entrypoint_handler.go api/tunnel_handler.go api/entrypoint_upstream_test.go docs/superpowers/plans/2026-12-04-wisper-tungo-upstream.md
git commit -m "feat(api): accept and validate a tungo upstream"
```

---

### Task 6: Prove the assembled chain actually dials (tcp, ws, UDP)

**Files:**
- Test: `tunnel/entrypoint/tungo_dial_smoke_test.go` (new)

**Interfaces:**
- Consumes: `applyUpstream` (Task 2), `tunnel.ChainConfig`, `tunnel.UpstreamOptions`.
- Produces: nothing (test only).

Test skeleton (exact pieces the implementer needs):

```go
// startRelayService starts a real gost relay service on a listener built by
// build(listener.Option...). It returns the address to dial.
func startRelayService(t *testing.T, build func(...listener.Option) listener.Listener) string
//   xlistener.NewListener / wslistener.NewListener + relayhandler.NewHandler(handler.LoggerOption(log))
//   + xservice.NewService("relay-smoke", ln, h, xservice.LoggerOption(log)); go svc.Serve(); t.Cleanup(svc.Close)

func TestTungoUpstreamDials(t *testing.T) {
    // destination: a TCP echo listener and a UDP echo server on 127.0.0.1:0
    // cases: {transport: "tcp", network: "tcp"}, {transport: "ws", network: "tcp"}, {transport: "tcp", network: "udp"}
}
```

Per case: build the node with `applyUpstream(node, "", provider, &tunnel.UpstreamOptions{Addr: relayAddr, Transport: tc.transport})`, wrap it in `tunnel.ChainConfig`'s chain, `chain_parser.ParseChain(chCfg, log)`, `ch.Dial(ctx, tc.network, echoAddr)`, write a payload and read it back with a deadline.

- [ ] **Step 1: Write the test**

As sketched; the ws and UDP cases are the ones that fail if `applyUpstream` still hardcodes `tcp`/relay-only wiring. This task is a verification task: the behavior it proves lands in Task 2, so the "fails first" evidence is produced by the forced revert in Step 3.

- [ ] **Step 2: Run test to verify it passes**

Run: `cd /root/code/go-gost/wisper && go test ./tunnel/entrypoint/ -run TestTungoUpstreamDials -v`
Expected: PASS.

- [ ] **Step 3: Force the regression check, then revert**

Temporarily change `applyUpstream` to always set `Dialer.Type = "tcp"` and run
`go test ./tunnel/entrypoint/ -run TestTungoUpstreamDials -v -count=1`.
Expected: the `ws` case fails (dial error or read timeout). Record the observed failure in the Implementation record, then revert the change and re-run to confirm PASS.

- [ ] **Step 4: Run the package**

Run: `cd /root/code/go-gost/wisper && go test ./tunnel/entrypoint/ -count=1`
Expected: PASS.

- [ ] **Step 5: Commit**

```bash
cd /root/code/go-gost/wisper
git add tunnel/entrypoint/tungo_dial_smoke_test.go docs/superpowers/plans/2026-12-04-wisper-tungo-upstream.md
git commit -m "test(tungo): dial a real relay service over tcp, ws and udp"
```

---

### Task 7: UI — upstream form, endpoint display, i18n, rebuilt assets

**Files:**
- Modify: `web-src/src/api/types.ts` (`EntrypointOptions.upstream?`)
- Modify: `web-src/src/pages/entrypoint-detail-page.ts` (state, load, save payload, render, peer/upstream totals)
- Modify: `web-src/src/pages/entrypoint-type-select-page.ts` (tungo description)
- Modify: `web-src/src/i18n/en.ts`, `web-src/src/i18n/zh.ts`
- Rebuild: `web/` (tracked)

**Interfaces:**
- Consumes: the API shape from Task 5 (`upstream: { addr, transport, server_name, insecure, path, username, has_password }`, `password` accepted on write only).
- Produces: nothing other tasks use.

Behavior:
- New state: `_upstreamAddr`, `_upstreamTransport` (`'tcp' | 'tls' | 'ws' | 'wss'`, default `tcp`), `_upstreamServerName`, `_upstreamInsecure`, `_upstreamPath`, `_upstreamUsername`, `_upstreamPassword`.
- Load from `ep.options.upstream`; a saved upstream with `has_password` shows a placeholder ("leave blank to keep"), not a value.
- Save payload: `upstream` is sent **only when the field set is non-empty**; `password` is included only when the operator typed one (otherwise omitted so the server keeps it). When `peer` is non-empty, `upstream` is omitted entirely.
- `_handleSave` validation: `peer` is no longer required for tungo — require *either* `_peer` or `_upstreamAddr`; mirror the server's transport/enum checks.
- Render: a "上游" card in the tungo form (address, transport segmented control, collapsible advanced: server name, insecure, path, username, password); when `_peer` is non-empty hide the whole card and show a read-only line stating `relay + tcp over p2p`. Detail view shows address + transport when no peer.
- Rules section: add a "全部流量" button that fills `0.0.0.0/0` and `::/0`.
- i18n: new keys in both files; the existing "empty means everything direct" hint stays.

- [ ] **Step 1: Add the `upstream` type and the form state**

`types.ts`: `upstream?: { addr?: string; transport?: string; server_name?: string; insecure?: boolean; path?: string; username?: string; has_password?: boolean }` on `EntrypointOptions`.

`entrypoint-detail-page.ts`: the seven `@state()` fields listed above, populated in the existing load path from `ep.options?.upstream`.

- [ ] **Step 2: Typecheck**

Run: `cd /root/code/go-gost/wisper/web-src && npx tsc --noEmit`
Expected: PASS.

- [ ] **Step 3: Wire the save payload and the form validation**

`_handleSave`: drop the "tungo requires a peer" rule (require `_peer || _upstreamAddr`), send `upstream` only when no peer and the block is non-empty, include `password` only when non-empty, and reject `peer && (upstream fields or transport !== 'tcp')` client-side.

- [ ] **Step 4: Render the card, the peer-mode note and the "全部流量" preset**

- [ ] **Step 5: Typecheck and check i18n key parity**

Run: `cd /root/code/go-gost/wisper/web-src && npx tsc --noEmit`
Then:
```bash
cd /root/code/go-gost/wisper/web-src/src/i18n
diff <(grep -oE "^  [A-Za-z0-9_]+:" en.ts | sort) <(grep -oE "^  [A-Za-z0-9_]+:" zh.ts | sort)
```
Expected: no output (both files carry the same keys).

- [ ] **Step 6: Rebuild the embedded assets and the binary**

Run: `cd /root/code/go-gost/wisper && make web-force && go build ./...`
Expected: `Web build complete`, then no build errors.

- [ ] **Step 7: Commit**

```bash
cd /root/code/go-gost/wisper
git add web-src/src web docs/superpowers/plans/2026-12-04-wisper-tungo-upstream.md
git commit -m "feat(ui): configure a tungo upstream from the entrypoint form"
```

---

## Implementation records

Each task appends its record here in the same commit as its code. Required fields:
date/status, repository + commit SHA, files actually changed, tests/commands and results,
review findings and fixes, deferred items/limitations.

### Task 1

- Status: complete (2026-12-04)
- Repo: `/root/code/go-gost/wisper` — commit `feat(tunnel): add UpstreamOptions for tungo upstream` (this task's commit; sha in the SDD ledger)
- Files changed: `tunnel/upstream.go` (new), `tunnel/tunnel.go` (`Options.Upstream`, `UpstreamOption`), `tunnel/upstream_test.go` (new)
- Tests: `go test ./tunnel/ -run 'TestUpstream' -v` RED (`undefined: UpstreamOptions`) → GREEN (4 tests / 25 subtests); `go test ./tunnel/ -count=1` → ok (44.8s)
- Review findings: none yet (whole-branch review pending)
- Deferred: none

### Task 2

- Status: complete (2026-12-04)
- Repo: `/root/code/go-gost/wisper` — commit `feat(tungo): assemble the chain node from the upstream` (the task's own commit; sha in the ledger)
- Files changed: `tunnel/entrypoint/tungo.go` (peer checks → upstream validation in `init`/`RunContext`, node assembly → `applyUpstream`, `upstream()` helper, blank imports `dialer/tls` + `dialer/ws`), `tunnel/entrypoint/tungo_upstream_test.go` (new)
- Tests: `go test ./tunnel/entrypoint/ -run 'TestApplyUpstream|TestTungoInit'` RED (`undefined: applyUpstream`) → GREEN; `go test ./tunnel/entrypoint/ -count=1` → ok (4.1s)
- Review findings: none yet
- Deferred: `TestTungoEntryPointRequiresPeer` needed no edit — its assertions are about behavior ("peer" in the message, no config, no bypass, no host), and the new message `upstream.addr is required without a peer` still satisfies them. Kept unchanged rather than rewritten.

### Task 3

- Status: complete (2026-12-04)
- Repo: `/root/code/go-gost/wisper` — commit `feat(tungo): gate p2p host use on a configured peer` (the task's own commit; sha in the ledger)
- Files changed: `tunnel/entrypoint/tungo.go` (`acquireP2PHost` seam, conditional acquire/register/punch/rollback/Close, `s.acquired = p2p`, `endpoint` import), `tunnel/entrypoint/entrypoint.go` (`consumesP2PHost`, `RestartP2PRunning`), `tunnel/entrypoint/tungo_upstream_test.go`, `tunnel/entrypoint/restart_p2p_test.go`
- Tests: `go test ./tunnel/entrypoint/ -run 'TestConsumesP2PHost\|TestTungoPeerlessRunSkipsP2PHost\|TestTungoP2PRunAcquiresHost'` RED (`undefined: acquireP2PHost`) → GREEN; `go test ./tunnel/entrypoint/ -count=1` → ok (4.1s)
- Review findings: none yet
- Deferred: none

### Task 4

- Status: complete (2026-12-04)
- Repo: `/root/code/go-gost/wisper` — commit `feat(tungo): persist the upstream in the entrypoint config` (the task's own commit; sha in the ledger)
- Files changed: `config/config.go` (`Upstream` type, `Tunnel.Upstream`), `tunnel/upstream.go` (`UpstreamFromConfig`, `ToConfig`), `tunnel/entrypoint/entrypoint.go` (Load/Save literals), `tunnel/tunnel.go` (Load/Save literals + `optionsOf`), `tunnel/entrypoint/tungo.go` (`Options()` copies the block, `Endpoint()` derives from it), `config/upstream_test.go` (new), `tunnel/upstream_test.go`, `tunnel/entrypoint/tungo_upstream_test.go`
- Tests: `go test ./config/ ./tunnel/ ./tunnel/entrypoint/ -run 'TestUpstreamConfig|TestTungoUpstreamRoundTrip|TestTungoEndpointPrefersPeer|TestTungoOptionsCopyUpstream'` RED (missing field/functions) → GREEN; full three packages `-count=1` → ok
- Review findings: the plan's file list named `restartTunnels`, but the path a restart actually takes is `optionsOf` in `tunnel/tunnel.go` (used by `Restart`/`restartRunning`); without `UpstreamOption(opts.Upstream)` there a device restart would silently drop the upstream. Added there, and the Load/Save literals for symmetry.
- Deferred: none

### Task 5

- Status: complete (2026-12-04)
- Repo: `/root/code/go-gost/wisper` — commit `feat(api): accept and validate a tungo upstream` (the task's own commit; sha in the ledger)
- Files changed: `api/entrypoint_handler.go` (`upstreamRequest`, `upstreamOptions`, `resolveUpdateRequest`, `resolveUpstreamRequest`, `validateTungoEntryPoint`, `validateTungoSplit(hasPeer)`), `api/tunnel_handler.go` (`upstreamJSON`, `tunnelOptionsResp.Upstream`, `newUpstreamJSON`), `api/entrypoint_upstream_test.go` (new)
- Tests: `go test ./api/ -run 'TestValidateEntryPointRequestUpstream|TestValidateTungoSplitDNSOnlyOverP2P|TestResolveUpdateRequestCarryForward|TestToOptionsMapsUpstream|TestEntrypointResponseUpstream'` RED (missing types) → GREEN; `go test ./api/ -count=1` → ok (131s)
- Review findings:
  - Ruling: the block is materialized in `resolveUpdateRequest` instead of a `toOptions(old)` parameter (plan §Task 5) — validation must judge the object that would be built, so it runs after the resolution and sees a complete request. Kept `toOptions()` arity unchanged.
  - Ruling: validation now runs *after* `resolveUpdateRequest` in `handleUpdateEntrypoint` (it ran before); otherwise a peerless PUT that omits `upstream` would be rejected before the stored block is filled in.
  - Gate scope: the first cut carried `direct`/`blocked_peers` only when `req.Peer != ""`, which broke the existing `TestEntrypointFullPutPreservesDirect` (a tcp entrypoint with a synthetic `direct: true`). Narrowed the ruling to "not inherited when the request switches this entrypoint to a peerless tungo" — every other type keeps today's carry-forward.
  - `TestTungoSplit`'s p2p cases needed a well-formed peer key (`base64 rawurl of 32 bytes`); the placeholder string they started with fails `ValidPeerKey`.
- Deferred: none

### Task 6

- Status: complete (2026-12-04)
- Repo: `/root/code/go-gost/wisper` — commit `test(tungo): dial a real relay service over tcp, ws and udp` (the task's own commit; sha in the ledger)
- Files changed: `tunnel/entrypoint/tungo_dial_smoke_test.go` (new)
- Tests: `go test ./tunnel/entrypoint/ -run TestTungoUpstreamDials -v` — 3/3 PASS (tcp/stream, ws/stream, tcp/datagram). Regression check: forcing `node.Dialer.Type = "tcp"` in `applyUpstream` made the ws case fail (`read: bad version` — the ws listener refuses a plain relay request), then reverted; package green again (`-count=1`, 4.1s).
- Review findings:
  - The plan's sketch used `ch.Dial`; `chain.Chainer` has no `Dial` — the smoke test uses the same `xchain.NewRouter(...)` the handler uses.
  - Two x-side requirements surfaced: the relay handler needs `handler.RouterOption(...)` (a nil router panics), and the chain's transport dialer needs a process default logger (`logger.Default()` is nil in a test binary until set; `logger.SetDefault` panics on a nil restore, so the cleanup restores only a non-nil previous value).
  - Transports covered: `tcp` and `ws` dial for real; `tls`/`wss` are pinned by the assembly matrix (Task 2) — a TLS smoke test would exercise gost's TLS listener + certificate plumbing, not this change's assembly. This is the spec's §6.7 wording, updated alongside the plan.
- Deferred: none

### Task 7

- Status: complete (2026-12-04)
- Repo: `/root/code/go-gost/wisper` — commit `feat(ui): configure a tungo upstream from the entrypoint form` (the task's own commit; sha in the ledger)
- Files changed: `web-src/src/api/types.ts` (`UpstreamOptions`), `web-src/src/pages/entrypoint-detail-page.ts` (upstream state/load/save/render, peer no longer required for tungo, transport select, auth+TLS disclosure, "全部流量" preset, view row), `web-src/src/i18n/{en,zh}.ts` (16 keys + tungo type description), rebuilt `web/` assets
- Tests/commands: `npx tsc --noEmit` PASS; en/zh key-parity diff empty; `make web-force` → `Web build complete`; `go build ./...` PASS; `go vet ./...` clean; `go test ./... -count=1` → all 7 packages ok (api 132s, tunnel 45s)
- Review findings:
  - Used the existing `switch-row`/`switch` control for "skip verification" and a plain `select.form-input` for the transport: the page has no segmented/checkbox styles, and adding CSS for two controls was not worth it.
  - The spec document was still untracked (Task 1's commit listed only code files); it ships in this task's commit. Ledgered rather than rewriting history.
- Deferred: no browser verification of the new form (no Playwright run in this plan); the API contract and the typebuild are what the tests cover.

---

## Final review (2026-12-04)

One fresh-context reviewer read the whole range `227cd69..24e7950` (skipping the
rebuilt `web/assets`). Verdict: **with fixes** — two Important findings, both
real; no Critical.

### Fixed

1. **A direct tungo could not be switched back to p2p.** `resolveUpstreamRequest`
   materialised the stored upstream whenever a PUT omitted the block, so a PUT
   that set `peer` was rejected as "peer and upstream.addr are mutually
   exclusive"; the UI hid the card but kept the address in state and refused the
   save locally. Fix: `resolveUpdateRequest` drops a block it *carried* when the
   request sets a peer (an explicitly supplied block is still a validation
   error), and `_setPeer` clears the upstream state when a peer is typed.
   Tests: `TestResolveUpdateRequestCarryForward/{switching_a_direct_entrypoint_back_to_p2p_drops_the_stored_upstream,an_explicitly_supplied_upstream_still_conflicts_with_a_peer}` RED→GREEN.
2. **`ws.path` / `ws.host` never reached the ws dialer.** They were written to
   the node's metadata, but `x` parses dialers from `dialCfg.Metadata`, so a
   custom path or virtual host was silently ignored (default `/ws` hid it).
   Fix: `applyUpstream` writes them onto `node.Dialer.Metadata`. Test: the smoke
   test gained a `ws` case with a listener on `/custom` — RED (`websocket: bad
   handshake`) → GREEN; the matrix test now asserts the dialer's metadata and
   that the node's carries no `ws.*`.
3. **Doc comment misattachment** (raised as Minor, fixed as a defect in what this
   branch added): the `Tunnel holds …` comment had been left above the new
   `Upstream` type; `Upstream` and `Tunnel` each carry their own comment again.

### Deferred (Minor)

- No read-only "exit is relay + tcp over p2p" note in the *view* page (the form
  gained one while fixing #1).
- The new behaviours are pinned by `validateEntryPointRequest`/`resolveUpdateRequest`
  unit tests, not by `httptest` PUT sequences. A handler-level direct→p2p→direct
  round-trip test would be worth adding when the entrypoint API tests next grow.
- No browser/Playwright run of the new form (unchanged from Task 7).

### Result

`go build ./...` clean, `go vet ./...` clean, `go test ./... -count=1` green
(7 packages; api 135s, tunnel 45s). Branch left on `main` per this repo's
trunk-based convention — no merge or push step remains.

---

## Follow-up: p2p switch (2026-12-04, after v1.12.0)

The mutual exclusion was expressed by typing/clearing a peer key, which read as
"no peer means broken" rather than "two exits". The tungo form now opens with an
explicit **"Use a p2p peer"** switch:

- off by default for a new split (the direct relay fields are what shows), on
  when a saved object carries a `peer`;
- on: only the peer key (relay over tcp through the tunnel, stated as a hint);
  off: only the relay server + transport + TLS/auth;
- `tun` and `p2p` entrypoints always ride a peer and show no switch;
- save sends `peer` only in p2p mode and `upstream` only in direct mode, which is
  the API's clear signal for the other mode; the view page shows the peer row or
  the relay row, never an empty key row.

No API, config or wire change. Verified: `npx tsc --noEmit`, i18n key parity,
`make web-force`, `go build ./...`, `go test ./... -count=1` (7 packages green).
Removed the now-unused `upstreamOrPeerHint`, `upstreamOrPeerRequired`,
`upstreamP2PFixed` keys from both locales.
