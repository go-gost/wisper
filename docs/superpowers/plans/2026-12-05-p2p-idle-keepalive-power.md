# p2p 空闲保活省电 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 把 p2p 隧道空闲时的保活唤醒降到 QUIC 15s/45s、直连 heartbeat 15s/30s，并让 KCP 的判死窗口随配置的 smux interval 推导，修掉“设置页调大 interval 就误判”的 bug。

**Architecture:** `p2p/internal/host` 新增一个纯函数 `keepaliveWindow`（2× interval，地板 6s）和 `applyDirectWatchdog`（写入 heartbeat/idle 两个原子变量）；KCP 在 `applyTimeouts` 里推导三套窗口，QUIC 在 `host.New` 的 QUIC 分支里用 resolved `KeepAlive` 覆盖。wisper 侧只在 `P2PQUICConfig` 里把未设置的 QUIC keepalive/idle 显式填成 15s/45s（gost 的 p2p 库默认值保持 5s/15s 不变），并同步设置页校验/占位符。

**Tech Stack:** Go 1.27（p2p 模块）、Kotlin/Android 无关（本次不动）、Lit/TypeScript（wisper 设置页）、p2p `internal/host` 单测 + wisper `tunnel` 单测。

**Spec:** `docs/superpowers/specs/2026-12-05-p2p-idle-keepalive-power-design.md`

## Global Constraints

- 只在 `p2p` 与 `wisper` 两个仓库改动；不碰 `x/`、`core/`。
- p2p 是共享库：**库默认值保持不变**（QUIC 5s/15s、smux 3s/15s）；wisper 通过显式配置拿到 15/45。
- KCP 默认仍 3s/15s；本次只让窗口随 interval 推导。
- `timeout >= 2×interval` 的现有校验不放松；interval 调大时 timeout 必须同时调大。
- 所有默认值改动必须有测试覆盖：未设置 vs 显式设置、interval=0/负值、一次丢包不误判（2× 窗口）。
- 提交规范：`type(scope): subject`；每个任务完成即提交；不 push/tag（除非用户明确要求）。
- p2p 的 `-race` 需要 `CGO_ENABLED=1`；本机按 memory `cgo-race-requirement` 处理。

## Review Focus

- **KCP interval 调到 10s 但 timeout 留空**：服务端 `resolveSmuxTimeouts` 与前端 `effTimeout < 2×effInterval` 都必须拒绝，不能静默接受。
- **interval=0 / 负值**：推导必须回落到 3s/6s，不能产生零值或负的 ticker/window。
- **显式 QUIC 5s/15s**：用户显式设置的值必须原样保留，不能被新的 15/45 默认覆盖。
- **QUIC 配置块缺失/全空**：有效值必须是 15/45，设置页校验与后端一致。
- **15s heartbeat / 30s idle 的直连**：静默 30s 内不得被误判为死；一次保活丢失（30s 静默）也不得误杀，2× 地板要由测试钉死。
- **老 hub 显式配置**：升级不会覆盖已存的 `keep_alive`/`idle`；发布任务必须检查 hub 配置。

---

### Task 1: p2p 保活窗口推导（direct watchdog + KCP windows）

**Files:**
- Modify: `p2p/internal/host/apply.go`（`keepaliveWindow`、`applyDirectWatchdog`、`applyTimeouts` 推导）
- Modify: `p2p/internal/host/engine.go:4097-4106`（`relayLiveWindow` 改为 `atomic.Int64`，注释说明推导来源）
- Modify: `p2p/internal/host/host.go:75-83`（QUIC 分支调用 `applyDirectWatchdog(quicCfg.KeepAlive)`）
- Modify: `p2p/internal/host/config_test.go`（`TestApplyTimeouts` 增加窗口断言与恢复）
- Modify: `p2p/internal/host/session_death_test.go:225`（`relayLiveWindow` 改 Load）
- Test: 新增 `p2p/internal/host/keepalive_window_test.go`

**Interfaces:**
- Produces:
  - `func keepaliveWindow(interval time.Duration) time.Duration`：返回 `max(2×interval, 6s)`；`interval <= 0` 时按 3s 计算（返回 6s）。
  - `func applyDirectWatchdog(interval time.Duration)`：`directHeartbeatInterval = interval`（`<=0` 时按 3s），`directUnderlayIdle = keepaliveWindow(interval)`。
  - `relayLiveWindow atomic.Int64`（读侧用 `time.Duration(relayLiveWindow.Load())`）。
  - `applyTimeouts` 在保存 smux interval/timeout 之后：`applyDirectWatchdog(relayInterval)`、`relayIdleWindow.Store(int64(keepaliveWindow(relayInterval)))`、`relayLiveWindow.Store(...)`。
  - `host.New` 的 QUIC 分支在 `resolveQUICSettings` 成功后调用 `applyDirectWatchdog(quicCfg.KeepAlive)`，覆盖 `applyTimeouts` 先写入的 KCP 值。
- Consumes: 现有 `smuxKeepAliveInterval`、`directUnderlayIdle`、`relayIdleWindow` 原子变量；`resolveQUICSettings`。

- [ ] **Step 1: 写失败的窗口推导测试**

新建 `p2p/internal/host/keepalive_window_test.go`：

```go
package host

import (
	"testing"
	"time"
)

func TestKeepaliveWindow(t *testing.T) {
	cases := []struct {
		in, want time.Duration
	}{
		{0, 6 * time.Second},
		{-time.Second, 6 * time.Second},
		{time.Second, 6 * time.Second},
		{3 * time.Second, 6 * time.Second},
		{5 * time.Second, 10 * time.Second},
		{7*time.Second + 500*time.Millisecond, 15 * time.Second},
		{15 * time.Second, 30 * time.Second},
	}
	for _, c := range cases {
		if got := keepaliveWindow(c.in); got != c.want {
			t.Fatalf("keepaliveWindow(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

func TestApplyDirectWatchdog(t *testing.T) {
	oldHb := directHeartbeatInterval.Load()
	oldIdle := directUnderlayIdle.Load()
	t.Cleanup(func() {
		directHeartbeatInterval.Store(oldHb)
		directUnderlayIdle.Store(oldIdle)
	})

	applyDirectWatchdog(15 * time.Second)
	if got := time.Duration(directHeartbeatInterval.Load()); got != 15*time.Second {
		t.Fatalf("heartbeat = %v, want 15s", got)
	}
	if got := time.Duration(directUnderlayIdle.Load()); got != 30*time.Second {
		t.Fatalf("idle = %v, want 30s", got)
	}

	applyDirectWatchdog(0)
	if got := time.Duration(directHeartbeatInterval.Load()); got != 3*time.Second {
		t.Fatalf("zero heartbeat = %v, want 3s", got)
	}
	if got := time.Duration(directUnderlayIdle.Load()); got != 6*time.Second {
		t.Fatalf("zero idle = %v, want 6s", got)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `cd /root/code/go-gost/p2p && go test ./internal/host/ -run 'TestKeepaliveWindow|TestApplyDirectWatchdog' -count=1`
Expected: FAIL — `undefined: keepaliveWindow` / `undefined: applyDirectWatchdog`。

- [ ] **Step 3: 实现 helper 与 KCP 推导**

在 `apply.go` 加：

```go
// keepaliveWindow is the silence a healthy idle link may show before it is
// judged dead: one probe per interval is expected, two intervals is the
// floor (the existing 3s keepalive -> 6s windows are the same rule).
func keepaliveWindow(interval time.Duration) time.Duration {
	if interval <= 0 {
		interval = 3 * time.Second
	}
	w := 2 * interval
	if w < 6*time.Second {
		w = 6 * time.Second
	}
	return w
}

// applyDirectWatchdog moves the direct underlay's heartbeat and silence
// window with the active transport's keepalive. A heartbeat is also the
// return-path probe, so its cadence is the transport's keepalive, not a
// second timer.
func applyDirectWatchdog(interval time.Duration) {
	if interval <= 0 {
		interval = 3 * time.Second
	}
	directHeartbeatInterval.Store(int64(interval))
	directUnderlayIdle.Store(int64(keepaliveWindow(interval)))
}
```

在 `applyTimeouts` 的末尾（保存 `smuxKeepAliveInterval` 等之后）追加：

```go
applyDirectWatchdog(relayInterval)
relayIdleWindow.Store(int64(keepaliveWindow(relayInterval)))
relayLiveWindow.Store(int64(keepaliveWindow(relayInterval)))
```

- [ ] **Step 4: `relayLiveWindow` 改为原子并用 Load 读取**

`engine.go`：

```go
// relayLiveWindow is how recently ... (keep the existing comment; add)
// It is derived from the active keepalive interval (see applyTimeouts /
// host.New) and atomic because a settings rebuild can re-apply it while
// another host's goroutine reads it.
var relayLiveWindow atomic.Int64

func init() { relayLiveWindow.Store(int64(6 * time.Second)) }
```

把 `engine.go:3291` 的 `<= relayLiveWindow` 改成
`<= time.Duration(relayLiveWindow.Load())`；`session_death_test.go:225` 的
`relayLiveWindow + time.Minute` 改成
`time.Duration(relayLiveWindow.Load()) + time.Minute`。

- [ ] **Step 5: QUIC 分支应用 direct watchdog**

`host.go` 的 `if transport == transportQUIC { ... }` 内，`resolveQUICSettings` 成功后：

```go
applyDirectWatchdog(quicCfg.KeepAlive)
```

不新增 QUIC 的 relay 窗口：QUIC 的 relay 生命周期由 quic-go 的 idle 超时管。

- [ ] **Step 6: 扩展 `TestApplyTimeouts`**

在 `config_test.go` 的 cleanup 里恢复 `directHeartbeatInterval`、
`directUnderlayIdle`、`relayIdleWindow`、`relayLiveWindow` 旧值。

在 valid 段（smux 5s/10s 断言之后）加：

```go
if got := time.Duration(directHeartbeatInterval.Load()); got != 5*time.Second {
	t.Fatalf("direct heartbeat = %v, want 5s", got)
}
if got := time.Duration(directUnderlayIdle.Load()); got != 10*time.Second {
	t.Fatalf("direct idle = %v, want 10s", got)
}
if got := time.Duration(relayIdleWindow.Load()); got != 10*time.Second {
	t.Fatalf("relay idle window = %v, want 10s", got)
}
if got := time.Duration(relayLiveWindow.Load()); got != 10*time.Second {
	t.Fatalf("relay live window = %v, want 10s", got)
}
```

并加一个负例：`Smux{Interval: 10s, Timeout: 19s}` 被拒后，上述四个窗口都不变（写断言）。

- [ ] **Step 7: 跑 p2p 测试**

Run: `cd /root/code/go-gost/p2p && go test ./internal/host/ -count=1`
Expected: PASS。

Run: `cd /root/code/go-gost/p2p && CGO_ENABLED=1 go test -race ./internal/host/ -count=1`
Expected: PASS（若本机 race 环境不可用，记录实际输出，不伪造）。

- [ ] **Step 8: 提交（p2p 仓库）**

```bash
cd /root/code/go-gost/p2p
git add internal/host/apply.go internal/host/engine.go internal/host/host.go \
        internal/host/config_test.go internal/host/session_death_test.go \
        internal/host/keepalive_window_test.go
git commit -m "perf: derive p2p watchdog windows from keepalive"
```

**Implementation record（完成后填写）**
- 日期/状态：2026-12-05 / 完成
- 仓库 + commit：p2p `0257f68`（perf: derive p2p watchdog windows from keepalive）
- 实际改动文件：`internal/host/apply.go`（`keepaliveWindow` / `applyDirectWatchdog` / `applyTimeouts`）、`internal/host/host.go`（QUIC 分支）、`internal/host/relaykcp.go`（init 与注释）、`internal/host/engine.go`（`relayLiveWindow` 原子化）、`internal/host/directunderlay.go`（注释）、`internal/host/config_test.go`、`internal/host/session_death_test.go`、`internal/host/keepalive_window_test.go`（新增）
- 测试/命令与结果：
  - `go test ./internal/host/ -run 'TestKeepaliveWindow|TestApplyDirectWatchdog|TestApplyTimeouts|TestDeathHandlerStandsDownOnStalePair' -count=1` → ok
  - `go test ./internal/host/ -count=1` → ok（353.765s）
  - `CGO_ENABLED=1 go test -race ./internal/host/ -count=1` → 首轮 FAIL：`TestQUICModeSinkSurvivesAdapterReplacement` 2s 内未收到 sink 投递（无 DATA RACE）；该测试单独 `-race -count=3` → ok（1.055s）；全包复跑 → ok（356.577s）。判定为 `-race` 负载下的 2s 投递窗口抖动，不是本次改动引入。
- review 发现与修复：`relayLiveWindow` 从普通 `time.Duration` 改为 `atomic.Int64`，读侧 `Load()`；`session_death_test` 同步；相关注释改成“跟随 keepalive”。
- 遗留/限制：p2p 库默认仍为 KCP 3s/15s、QUIC 5s/15s；wisper 的 15/45 由 Task 2 显式下传。同一进程多个 host 共享这些窗口（既有约束）。

---

### Task 2: wisper QUIC 有效默认 15s/45s + 设置页

**Files:**
- Modify: `wisper/tunnel/p2p.go:255-335`（`defaultQUICKeepAlive/Idle`、`P2PQUICConfig` 始终显式）
- Modify: `wisper/tunnel/p2p_test.go:650-681`（默认与显式覆盖断言）
- Modify: `wisper/web-src/src/pages/settings-page.ts:394-395`（`effKeepAlive`/`effIdle`）
- Modify: `wisper/web-src/src/i18n/en.ts:215-216`、`wisper/web-src/src/i18n/zh.ts:208-209`（示例值）

**Interfaces:**
- Produces: `P2PQUICConfig(nil)` / 空 P2P / 零 `QUICSettings` 返回
  `&p2p.QUICConfig{KeepAlive: 15s, Idle: 45s}`（其余字段为 0，交给 p2p 默认）；
  显式字段覆盖默认；`Idle <= KeepAlive` 仍报错。
- Consumes: `cfg.QUICSettings` 的字符串 duration 解析；`p2pQUICSig` 不变（仍渲染存储值）。

- [ ] **Step 1: 改测试，先让它失败**

`tunnel/p2p_test.go` 把现有的 `P2PQUICConfig(nil) == nil` / 未设置 == nil 两条改成：

```go
got, err := P2PQUICConfig(nil)
if err != nil || got == nil || got.KeepAlive != 15*time.Second || got.Idle != 45*time.Second {
	t.Fatalf("P2PQUICConfig(nil) = %+v, %v; want 15s/45s", got, err)
}
got, err = P2PQUICConfig(&cfg.Settings{P2P: &cfg.P2PSettings{}})
if err != nil || got == nil || got.KeepAlive != 15*time.Second || got.Idle != 45*time.Second {
	t.Fatalf("P2PQUICConfig(unset) = %+v, %v; want 15s/45s", got, err)
}
```

再加一条显式覆盖：

```go
got, err = P2PQUICConfig(&cfg.Settings{P2P: &cfg.P2PSettings{QUIC: &cfg.QUICSettings{
	KeepAlive: "5s", Idle: "15s",
}}})
if err != nil || got.KeepAlive != 5*time.Second || got.Idle != 15*time.Second {
	t.Fatalf("explicit QUIC = %+v, %v; want 5s/15s kept", got, err)
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `cd /root/code/go-gost/wisper && go test ./tunnel/ -run TestP2PTransportAndQUICConfig -count=1`
Expected: FAIL（当前未设置返回 nil）。

- [ ] **Step 3: 改常量与 `P2PQUICConfig`**

`p2p.go`：`defaultQUICKeepAlive = 15 * time.Second`，
`defaultQUICIdle = 45 * time.Second`。

`P2PQUICConfig` 改为：

```go
func P2PQUICConfig(s *cfg.Settings) (*p2p.QUICConfig, error) {
	conf := &p2p.QUICConfig{
		KeepAlive: defaultQUICKeepAlive,
		Idle:      defaultQUICIdle,
	}
	if s == nil || s.P2P == nil || s.P2P.QUIC == nil {
		return conf, nil
	}
	q := s.P2P.QUIC
	conf.MTU = q.MTU
	conf.RelayBatchBytes = q.RelayBatchBytes
	// parse RelayFlush/KeepAlive/Idle/HandshakeTimeout as before; only
	// non-zero parsed values overwrite the defaults.
	...
	if conf.KeepAlive == 0 {
		conf.KeepAlive = defaultQUICKeepAlive
	}
	if conf.Idle == 0 {
		conf.Idle = defaultQUICIdle
	}
	...validation unchanged...
	return conf, nil
}
```

注意保持“显式 0/空串 = 用默认”的现有语义（`parseOptionalDuration` 返回 0）；
不要让 `q == zero` 的早退把默认值丢掉。

- [ ] **Step 4: 跑 wisper 测试确认通过**

Run: `cd /root/code/go-gost/wisper && go test ./tunnel/ -run TestP2PTransportAndQUICConfig -count=1`
Expected: PASS。

Run: `cd /root/code/go-gost/wisper && go test ./tunnel/ -count=1`
Expected: PASS。

- [ ] **Step 5: 改设置页校验默认值**

`settings-page.ts`：

```ts
const effKeepAlive = keepAlive || 15;
const effIdle = idle || 45;
```

i18n 文案：

- `en.ts`：`settingsQUICKeepAlive: 'Keep-alive (e.g. 15s)'`，
  `settingsQUICIdle: 'Idle timeout (e.g. 45s)'`
- `zh.ts`：`settingsQUICKeepAlive: '保活（例如 15s）'`，
  `settingsQUICIdle: '空闲超时（例如 45s）'`

- [ ] **Step 6: 前端门禁**

Run: `cd /root/code/go-gost/wisper/web-src && npm run typecheck`
Expected: PASS。

（若本机没有 node/npm，记录实际命令与输出；本任务只改 TS 常量与字符串。）

- [ ] **Step 7: 提交（wisper 仓库）**

```bash
cd /root/code/go-gost/wisper
git add tunnel/p2p.go tunnel/p2p_test.go \
        web-src/src/pages/settings-page.ts web-src/src/i18n/en.ts web-src/src/i18n/zh.ts
git commit -m "perf(p2p): default QUIC keepalive to 15s/45s"
```

**Implementation record（完成后填写）**
- 日期/状态：2026-12-05 / 完成
- 仓库 + commit：wisper `0a1e684`（perf(p2p): default QUIC keepalive to 15s/45s）
- 实际改动文件：`tunnel/p2p.go`、`tunnel/p2p_test.go`、`web-src/src/pages/settings-page.ts`、`web-src/src/i18n/en.ts`、`web-src/src/i18n/zh.ts`、`web/`（Vite 重建的受跟踪产物）
- 测试/命令与结果：
  - `go test ./tunnel/ -run TestP2PTransportAndQUICConfig -count=1` → ok
  - `go test ./tunnel/ -count=1` → ok（44.796s）
  - `go test ./api/ ./config/ -count=1` → ok（130.873s / 0.141s）
  - `make typecheck` → ok
  - `make web-force` → built in 777ms
- review 发现与修复：`P2PQUICConfig` 不再对空块返回 nil；显式 5s/15s 仍保留；设置页校验默认值同步 15/45。
- 遗留/限制：wisper 依赖仍是 p2p v0.15.12；直连 15s/30s 要等 p2p tag + bump 后才在真机生效（Task 3）。

---

### Task 3: 联调、发布与真机 A/B（需要用户授权 push/tag）

**Files:**
- Modify: `wisper/go.mod`（p2p 依赖 bump 到 Task 1 的 tag）
- Update: 本计划两个 Task 的 `Implementation record`

**Interfaces:**
- Consumes: Task 1 的 p2p tag、Task 2 的 wisper commit。
- Produces: 可安装的 APK + 更新后的 hub 镜像；真机功耗对比记录。

- [ ] **Step 1: 在 p2p 仓库打 tag 并推送（仅用户明确要求时执行）**

```bash
cd /root/code/go-gost/p2p
git tag vX.Y.Z
git push origin main --tags
```

- [ ] **Step 2: wisper bump 并做本地联调**

```bash
cd /root/code/go-gost/wisper
go get github.com/go-gost/p2p@vX.Y.Z
go mod tidy
go test ./tunnel/ -count=1
```

在改 `go.mod` 之前可临时用
`go mod edit -replace github.com/go-gost/p2p=/root/code/go-gost/p2p`
跑联调，提交前删除 replace。

- [ ] **Step 3: 构建 APK（本机 runbook）**

```bash
cd /root/code/go-gost/wisper
DOCKER_BUILDKIT=1 docker build --network host \
  -f android/Dockerfile.apk \
  --build-arg TOOLCHAIN=gogost/wisper-android:latest \
  --target apk --output type=local,dest=dist/android .
```

Expected: `dist/android/app-debug.apk`。

- [ ] **Step 4: 升级顺序**

1. 手机与 hub 两端停掉所有 p2p 隧道/入口点；
2. hub 更新镜像；检查 hub 设置页的 QUIC keep-alive/idle 是否为 15s/45s
   （已存显式 5s/15s 的会被保留，需要手动改）；
3. 手机安装 APK；
4. 两端重新启动隧道。

- [ ] **Step 5: 真机 A/B**

基线（旧构建）：屏幕熄灭、隧道空闲 ≥1h：

```bash
adb shell dumpsys batterystats --reset
# ... 1h ...
adb shell dumpsys batterystats > /tmp/baseline.txt
adb shell dumpsys netstats detail > /tmp/baseline-net.txt
```

新值 15/45 重复同样步骤。对比 `Mobile radio active`、UID 功耗与保活包数；
预期 PING+ACK 约从 24/min 降到 8/min，heartbeat 从 20/min 降到 4/min。

- [ ] **Step 6: 存活检查**

24h 空闲后确认：`relay path silent` / session rebuild 不刷屏；直连/relay
不反复降级；亮屏一次 HTTP + 大文件正常；后台通知仍能到达。

- [ ] **Step 7: 记录结果并提交计划记录（wisper）**

把 A/B 数字、hub/手机版本、commit/tag 填进两个 Task 的 Implementation
record，提交：

```bash
cd /root/code/go-gost/wisper
git add go.mod go.sum docs/superpowers/plans/2026-12-05-p2p-idle-keepalive-power.md
git commit -m "chore: record p2p idle power verification"
```

**Implementation record（完成后填写）**
- 日期/状态：2026-12-05 / 部署完成；真机 A/B 未做（手机在活跃使用，干净基线需要两端回旧版）
- 仓库 + commit/tag：p2p `v0.15.13` @ `0257f68`（已 push）；wisper `93eb497` + `0ba271b` 已 push 到 origin/main
- 实际改动文件：`wisper/go.mod`、`wisper/go.sum`（p2p v0.15.12 → v0.15.13）；本地产物 `dist/android/app-debug.apk`（未跟踪）
- 部署/验证：
  - CI run `47513150048` 四项全绿，`gogost/wisper:latest` 已更新；hub `docker compose pull && up -d` 后 `/api/version` = `1.12.2-dev`
  - 手机：`192.168.100.8:38185` 无线 adb；本地 APK 用受信任 debug key 重签（`39C3DF…`），`adb install -r -d` 增量安装成功，保留 app 数据；版本 `1.12.1-dev.261205-1838`
  - 手机 `tungo` entrypoint 自动恢复为 running；`tun0=10.10.100.250/24`；两端 doctor `transport: quic`，peer `quic path: direct`、`state: up`
  - `go test ./tunnel/ -count=1` → ok（44.788s）；`go build ./...` → ok
  - `docker build --network host -f android/Dockerfile.apk --target apk ...` → APK 74MB（构建前）；首次拉 `node:22` metadata 超时，重试成功
- review 发现与修复：Gradle debug key 与设备信任 key 不同；按 `keys/wisper/README.md` 用 `sign-only.sh` 重签，install 才成功。
- 遗留/限制：**1h batterystats A/B 未做**——手机当时在跑真实流量（doctor 有 29 streams），且基线需要 hub+手机同时回旧版；建议在手机空闲窗口做，或先两端回滚到 `gogost/wisper` 旧 digest + 旧 APK 再测。24h 存活观察也待做。
