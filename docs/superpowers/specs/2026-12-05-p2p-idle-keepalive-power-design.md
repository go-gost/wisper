# p2p 空闲保活省电设计（QUIC 15s/45s）

- 日期：2026-12-05
- 状态：已确认（2026-12-05），待实现计划
- 范围：`p2p` + `wisper` 两个仓库；不涉及 `x/`、`core/`
- 目标机：Pixel 9（QUIC 传输），hub 为 pi 上的 wisper 镜像

## 背景

手机侧开着 p2p 隧道但当前没有业务流量时，仍有一串固定节奏的保活包，
把蜂窝/Wi-Fi 射频持续叫醒：

| 机制 | 现状 | 代码 |
|---|---|---|
| QUIC keepalive（用户当前使用） | **5s**；idle **15s** | `p2p/internal/host/apply.go:58-59`，`wisper/tunnel/p2p.go:258-259` |
| 直连 underlay heartbeat | **3s**；静默 **6s** 判死 | `p2p/internal/host/directunderlay.go:35`，`relaykcp.go:139` |
| KCP smux keepalive（仅 KCP 传输） | 3s / 15s | `p2p/internal/host/engine.go:2466-2467` |
| KCP 判死窗口 | 写死 6s = 2×3s | `relaykcp.go:193-198`，`engine.go:4097-4103` |

QUIC 的 keepalive PING 是 ack-eliciting 的，一次 PING 会带来对端一个 ACK，
所以约 **2 个包 / 5 秒**。直连路径上，QUIC PING 之外还有 3 秒一次且带
echo 的 underlay heartbeat——**只改 QUIC keepalive 不会降低直连路径的唤醒**，
必须同时把 underlay heartbeat 的节奏拉长。

另外，KCP 侧暴露给设置页的 `timeouts.smux.interval` 目前**不能安全调大**：
`applyTimeouts` 只改 interval，不改 `relayIdleWindow` / `relayLiveWindow` /
`directUnderlayIdle`（全部写死 6s，按 2×3s 设计），interval > 3s 时健康空闲
链路会被误判为空闲/死亡。这个 bug 与本次改动同源，一并修。

## 目标

1. 手机在 p2p 隧道空闲时，QUIC 保活包从每 5 秒降到每 15 秒，直连 heartbeat
   从每 3 秒降到每 15 秒；蜂窝/Wi-Fi 射频有真正的空闲窗口。
2. 判死窗口随保活间隔推导，不再写死 6 秒；设置页调大 interval 不再破坏链路。
3. 不改协议线格式，不改数据面吞吐路径，不改 Android 侧任何逻辑。
4. 用真机 `batterystats` 做 5/15 vs 15/45 的 A/B，有数字再决定是否继续加大。

## 非目标

- 不做自定义 keepalive 帧、不做自适应（空闲/有流量切换 interval）。
- 不改 KCP 的 `SetNoDelay(1,10,2,nc)`、窗口、MTU 等数据面调参
  （`relaykcp.go:100-125` 明确写了"deliberately not configurable"）。
- 不改 gost 侧 p2p 的默认值（5s/15s）。
- 不在 Android 侧加 wakelock，也不恢复 Doze 豁免（2026-10-19 已决定移除）。
- 不做 P1（空闲停服务）。

## 约束

- **两端必须同版本**：QUIC keepalive/idle 是每端自己配置的；一端 15s、另一端
  仍是 idle 15s 时，15s 的 PING 正好踩在对方 idle 超时上，必须同时升级
  （wisper 本来就有 hub/spoke 同版本的要求）。
- 传输是 host-wide 且 KCP/QUIC 互斥（`resolveTransport`）；本设计按单一
  传输配置推导全局窗口。
- `p2p` 是共享库，gost 也在用；**默认值只在 wisper 侧改**，p2p 只修窗口
  推导逻辑与默认 3s 的兼容性。
- 15s 的 NOP 对"老对端 15s timeout"没有丢包余量（一次丢包即 20s 静默）；
  KCP 默认因此不动，见方案 3。

## 方案（已选 A：固定长保活）

### 1. QUIC 默认 15s / 45s，只改 wisper 的有效配置

关键事实：wisper 的 `P2PQUICConfig` 在 QUIC 块未设置时返回 `nil`
（`tunnel/p2p.go:279-286`），p2p 于是用库默认 5s/15s。**只改 wisper 的
`defaultQUICKeepAlive` 常量不会生效**。

改法：

- `wisper/tunnel/p2p.go`
  - `defaultQUICKeepAlive = 15s`，`defaultQUICIdle = 45s`（校验用同一组值）。
  - `P2PQUICConfig` 始终返回显式 `KeepAlive: 15s, Idle: 45s`，用户设置的字段
    覆盖它们；不再因空块返回 nil。这样 wisper 的两端（手机 + hub）都拿到
    15/45，而 gost 仍走 p2p 的 5/15。
- `p2p` 库默认值不变（`apply.go:58-59`）。
- **基线怎么测**：并行对比的基线（QUIC 5/15 + heartbeat 3/6）用**升级前的
  构建**跑，升级后再测 15/45；不给生产代码加 heartbeat override 开关。
  若升级后还要复测 5/15，用把常量改回旧值的临时 dev 构建，不把测试旋钮
  留在发布版里。
- `wisper/web-src/src/pages/settings-page.ts`
  - `effKeepAlive = keepAlive || 15`，`effIdle = idle || 45`（第 394-395 行附近）。
  - 输入框占位符/i18n 示例文案从 5s/15s 改为 15s/45s（`i18n/en.ts:215-216`，
    `i18n/zh.ts:208-209`）。
- `tunnel/p2p_test.go:650-655` 的 "未设置返回 nil" 断言改为断言 15/45。
- `p2pQUICSig` 仍渲染存储值：进程升级时会重启，签名不需要包含 effective
  default；如果用户显式改了值，签名照旧触发 host 重建。

### 2. 直连 underlay watchdog 从 keepalive 推导

`directHeartbeatInterval` 与 `directUnderlayIdle` 是进程级变量
（`directunderlay.go:35`，`relaykcp.go:139`），KCP 与 QUIC 的直连路径共用。

改法（p2p）：新增一个内部 helper（例如 `applyDirectWatchdog(interval)`），
把 `directHeartbeatInterval = interval`、`directUnderlayIdle = 2×interval`
写进原子变量；在传输配置应用时调用：

- QUIC：`applyDirectWatchdog(resolved.KeepAlive)` → **15s heartbeat / 30s idle**。
- KCP：`applyDirectWatchdog(resolved smux interval)` → 3s/6s（与现状一致）。
- 调用顺序：`host.New` 先 `applyTimeouts`（KCP 值），后 `resolveQUICSettings`；
  QUIC 分支再覆盖，保证 15/30 生效。

heartbeat 的语义**不改成"收到过东西就不发"**：它同时是对端回程路径的
探针（`lastHbRecv`），不能因为收到了对端的 QUIC PING 就跳过。只把周期从
3s 拉到 15s，代价是直连静默判死从 ~6s 变成 ~30s。

### 3. KCP 窗口推导（修 bug，不默认改值）

p2p `applyTimeouts` 在应用 smux interval 时，同步推导：

- `relayIdleWindow = relayLiveWindow = max(6s, 2×interval)`
- `directUnderlayIdle = max(6s, 2×interval)`
- `directHeartbeatInterval = interval`

这样 interval=3s 时数值完全不变（现有测试与 gost 行为不受影响），调到
10s 时窗口自动变 20s，设置页不再"能调但会坏"。

注意 `timeout` 的现有语义不变：`resolveSmuxTimeouts` 仍要求
`timeout >= 2×interval`（`apply.go:210-240`），UI 的
`effTimeout < 2 × effInterval` 校验也保留。所以把 interval 调到 10s 时，
**timeout 必须同时调到 ≥20s（建议 45s）**；只填 interval 会被服务端和
前端一起拒绝。本次不自动推导 timeout：timeout 要覆盖的是对端的发包节奏，
用户显式给值比按本端 interval 猜更安全。

**KCP 默认仍是 3s/15s**（`P2PTimeouts` 不变）。理由：用户当前走 QUIC；
15s NOP 对仍在使用 15s timeout 的旧对端没有丢包余量；gost 的 p2p 用户不应
被这次移动端优化改变默认。要 KCP 也默认 15/60 的话，需要另做一次显式决定
（见"开放问题"）。

### 4. 主机重建与生效路径

- 设置保存 → `p2pHostSig` 变化 → `teardownLocked` → 下次 acquire 用新值重建
  host（`tunnel/p2p_host.go:455-520`）。
- QUIC 15/45 是 host 级，重建后现有 pair 用新配置重连一次；这是设置保存已有
  的行为，不新增切换逻辑。
- hub 的 `wisper.yaml` 若已经存了显式 `keep_alive: 5s` / `idle: 15s`，默认值
  不会覆盖它；升级后必须在 hub 设置页确认/改成 15s/45s（或清空）。

## 风险与代价

- **空闲判死变慢**：直连静默 6s→30s；QUIC relay-only 的 idle 15s→45s。
  半死/抖动场景的恢复会晚 2–4 倍。需用 24h 真机空闲与断流场景验证。
- **直连回退变慢**：直连死掉后要 ~30s 才回 relay；在此期间 QUIC 会在死路径上
  重传。若真机观察明显，整档退到 heartbeat 10s / idle 20s（不要只把 idle
  改成 20s：一次丢包就会误杀健康直连）。
- **跨版本**：两端必须同版本；只升手机不升 hub 会互相踩 idle 超时。
- **hub 显式配置**：升级不会改已存的值，必须手动确认。
- 15s 周期在 LTE RRC tail（约 10s）边缘，射频可能仍有大部分时间处于
  connected；15s 是"有收益但不牺牲太多检测"的折中，不是理论最优。

## 验证

1. **单元/包内**：p2p `go test ./...`（含 `direct_heartbeat_test`、
   `relay_watchdog_test`、`quic_failure_test`）；wisper `tunnel` 包测试 +
   `web` typecheck/build。
2. **真机 A/B**（同一手机、同一位置、屏幕熄灭、隧道空闲、无其它流量）：
   - 基线：**升级前的构建**，QUIC 5s/15s + heartbeat 3s/6s；
   - 新值：QUIC 15s/45s + heartbeat 15s/30s；
   - 每次 ≥1h，`dumpsys batterystats --reset` 前后对比
     `Mobile radio active`、UID 功耗、`dumpsys netstats detail` 的包数；
     预期保活包数约降到 1/3（PING+ACK 从 ~24/min 降到 ~8/min），
     heartbeat 从 20/min 降到 4/min。
3. **存活**：24h 空闲不出现 `relay path silent`/session rebuild 刷屏；
   直连/relay 路径不反复降级；亮屏发一次流量（HTTP + 大文件）正常；
   手机通知（FCM 等）在空闲时仍能到达。
4. **回退门槛**：若 24h 内出现断流/重连回归，把 QUIC 降到 10s/30s（KCP 默认仍是 3s/15s，窗口推导已保证调大安全），再观察。

## 发布顺序

1. p2p：窗口推导 + 测试，打 tag。
2. wisper：bump p2p、QUIC 默认/UI/测试，tag → docker 镜像 + APK。
3. **先在手机和 hub 两端停掉所有 p2p 隧道/入口点**：QUIC pair 只在有消费者
   时存在，停掉后升级两端再启动，就不会出现新端 15s PING 撞旧端 15s idle
   的窗口。若必须保持隧道在线，接受升级期间的一次超时重连/黑洞，不要两端
   分几天升级。
4. pi hub 更新镜像；检查 hub 的 QUIC 配置是否为 15/45。
5. 手机装 APK；先在旧构建上跑 5/15 基线（若之前没测），再切 15/45，
   按上面的 A/B 测。
6. 稳定后再讨论是否升到 30s/90s 或把 KCP 默认也改掉。

## 实施拆分

- Task 1（p2p）：`applyDirectWatchdog` + KCP 窗口推导 + 相关测试更新；
  确保 interval=3s 时所有默认值/测试不变。
- Task 2（wisper）：QUIC 有效默认 15/45、`P2PQUICConfig` 始终显式、
  设置页校验/占位符/i18n、测试更新。
- Task 3（验证/发布）：p2p tag → wisper bump → hub/APK → 真机 A/B 记录。

## 已决定（2026-12-05）

1. **KCP 默认值**：保持 3s/15s，只修窗口推导。wisper 的 KCP 默认不动
   （用户当前走 QUIC；15s NOP 对旧对端 15s timeout 无丢包余量）。需要时由
   用户在设置页显式调到 10s 并同时把 timeout 调到 ≥20s（建议 45s）。
2. **直连判死窗口**：heartbeat 15s / idle 30s（严格 2×，一次丢包不误判）。
   不接受 ~30s 回退延迟的替代是整档退到 10s/20s，而不是单独把 idle 改成
   20s（15s heartbeat + 20s idle 一丢包就误杀健康直连）。
