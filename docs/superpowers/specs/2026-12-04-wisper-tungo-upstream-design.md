# tungo 上游可配置：relay + 可选传输 + 可选 p2p — 设计

日期：2026-12-04
状态：待评审
范围：wisper（主）。x 不改代码，只多注册一个已有的 dialer。

## 1. 意图

今天的 `tungo` 入口点把「上游」写死成 **relay over p2p tcp**：`tungoEntryPoint.init()`
用一个 `peer` 公钥当链节点地址，`Connector=relay`、`Dialer=tcp`，再注入
`metadata.p2p`。它只能连另一个 wisper/gost 的 p2p 端点。

目标是让它成为一个通用的 **tun2socks 客户端**：设备里的每条流仍由用户态栈终结，出口
是 **任意 gost relay 服务**（普通 `tcp`、`tls`、`ws`、`wss` 都行），而 p2p 变成
**可选的底层** —— 打开时维持现状（固定 `relay + tcp`），不开时就直连那个 relay 服务。

只保留 `relay` 是刻意的：`http`/`socks5` 的「任意代理」能力会带来两套 UDP 语义
（标准 SOCKS5 的 `UDP ASSOCIATE` 必须另开一个绕过传输层的直连 socket），而 relay 是
gost 自家协议，TCP/UDP 天然在同一条流上。少一种协议，少一整类边界。

## 2. 目标 / 非目标 / 反目标

### 目标

1. `tungo` 的上游由配置决定：
   - **不开 p2p**：直连 `upstream.addr`（一个 gost relay 服务），传输可选
     `tcp | tls | ws | wss`，可带 relay 协议的用户名/密码；
   - **开 p2p**（`peer` 给出）：与今天完全一致 —— `relay` + `tcp`，传输选项不参与，
     也不允许指定成别的值。
2. `peer` 变为可选；不填时完全不初始化 p2p（不取 host、不注册 provider、不打洞）。
3. 现有配置（`peer` + 隐含 relay/tcp）**逐字节不变**。
4. 设备侧行为不变：同一个 `tun` 设备、同一个 `x/handler/tungo`、同一套白名单分流。

### 非目标

- `tun`（L3 原始 IP）入口点。它传的是 IP 数据报，语义上必须有对端 hub，维持 p2p-only。
- `http` / `socks5` 代理协议（已明确去掉）。上游必须是 **gost 的 relay 服务**。
- 每种上游一个入口点类型；不做 `proxy`/`tun2socks` 新类型（见 §4）。
- 传输层的国墙对抗（obfs/utls/mux 等 dialer 不开放）。
- ICMP / 组播 / 非 TCP/UDP 进上游。
- 桌面端体验的专门验证（类型可复用即可）。

### 反目标

- 让「不填 peer」的用户仍然付出 p2p 的启动成本（建 host、连 DERP、读 key 文件）。
- 把 gost 的 chain/hop/node YAML 暴露给手机用户。
- 为了通用化而改动 `tun` 的成熟路径（fd 交换、flap、liveness、route claim）。

## 3. 约束（已在代码里验证）

1. **p2p 在 x 里是 dialer 包装器**：`x/config/parsing/node/parse.go:529-544` 用
   `xp2p.NewTunnelDialer(d, provider, ...)` 把内层 dialer 的 base conn 换成隧道流，注释
   写明 “The inner dialer's protocol (tls/ws/mux) runs unchanged on top of the tunnel”。
   所以「p2p 之上再叠传输」在 x 里本来就能跑；**本期不开放是我们选的**（下一条），不是
   能力缺失 —— 将来要开放只需放宽 §5.5 的校验，组装结构不用动。
2. **地址即 peer key 时，传输层没有可用的默认主机名。** 包装后 `addr` 传给 tunnel 当
   peer，而 `ws` dialer 用 `opts.Addr`（或 `ws.host` metadata）拼 Host 头，`node` 解析器
   又用 `addr` 的 host 当 TLS `ServerName` 的默认值 —— peer key 会让两者都变成垃圾。
   技术上可以要求用户再填一个 `server_name` 补回来，但那是为一个已经端到端加密的隧道
   再套一层 TLS/WS，收益为零。**所以 p2p 下固定 `relay + tcp`。**
3. **TLS 默认是不校验。** `x/internal/util/tls` 里 `InsecureSkipVerify = !config.Secure`。
   对任意远端这是不可接受的默认值，wisper 侧必须显式 `Secure: true`（§5.3）。
4. **relay 支持 TCP 与 UDP**（`x/connector/relay` 的 `bind`/`relay` 特性），两者都在
   同一条流上，对 p2p/tls/ws 都成立。**只保留 relay 之后没有 UDP 缺口** —— DNS（UDP）
   可以照常进隧道。
5. **relay 协议自带用户认证**：`connector/relay/connector.go:90-94` 在有 `Auth` 时追加
   `relay.UserAuthFeature`。所以用户名/密码走 `Connector.Auth`，不需要新协议。
6. **`x/handler/tungo` 与协议无关**：`stack.go:343` 就是 `Router.Dial(ctx, "udp", dst)`，
   connector 是谁它不关心。handler 不需要改。
7. **wisper 只注册了 relay + tcp**：`tunnel/entrypoint/tungo.go:26-27`。要让 transport
   选 `tls`/`ws`/`wss`，得补 blank import（`dialer/tls`、`dialer/ws`；`ws` 包同时注册
   `wss`）。import 是按文件算的，不能在别处“已经导入过”就省。
8. **一个新字段要搬过四处字面量**（历史上的“三条腿”坑，实际数出来是四处）：入口点这条
   路径上，`entrypoint.LoadConfig`（`tunnel/entrypoint/entrypoint.go:382`）与
   `entrypoint.SaveConfig`（同文件 `:434`）都是逐字段字面量，另有构造侧的
   `tunnel.Options` 与 `api/entrypoint_handler.go` 的 `toOptions`。少任何一处都会出现
   「保存成功、重启后丢失」或「API 存了、启动时没带上」。
   （`tunnel/tunnel.go` 的 `LoadConfig`/`SaveConfig`/`restartTunnels` 是隧道那半边，
   `config.Tunnel` 两者共用，加字段时顺手保持对称，但本期只有入口点会用到。）

## 4. 方案比较（已选 A）

**A. 在 `tungo` 内加可选 `upstream` 块，`peer` 变可选**（选中）
改动集中在链节点组装 + 配置/API/UI；p2p 用户零感知；只有一个「tun 入口点」概念。
代价是同一个类型里要容纳两种运行模式，靠「有没有 peer」区分。

**B. 新增入口点类型（`proxy` / `tun2socks`）**
语义最干净，完全不碰 p2p 路径；代价是设备生命周期（约 700 行 Run/Close/device claim）
要抽公共基类，且用户要在两个几乎一样的类型里选。

**C. 直接接收一段 gost chain 配置**
后端最省事，但手机上写 YAML 不现实，且等于把 gost schema 变成公共 API。

选 A，因为需求就是「让 p2p 可选」而不是「再加一个功能」；B 的清晰度不足以抵掉一套重复的
生命周期代码，C 不成立。

## 5. 设计

### 5.1 两层 + 可选底层

```
tun 设备 → 用户态栈（x/handler/tungo）→ 每条流
                                          │
                           ┌──────────────┴──────────────┐
                           │  代理协议：relay（固定）     │
                           │  （在下面这条流上说话）      │
                           ├─────────────────────────────┤
                           │  传输 dialer                │  tcp | tls | ws | wss
                           │  （TLS/WS 握手在这里）       │
                           ├─────────────────────────────┤
                           │  底层                       │  直连 addr
                           │                             │  或 p2p(peer)：固定 relay+tcp
                           └─────────────────────────────┘
```

不开 p2p 时传输层四选一；开 p2p 时固定 `relay + tcp`，与今天逐字节一致。

### 5.2 配置形状

`config.Tunnel` / `tunnel.Options` / API JSON 新增一个可空的上游块：

```yaml
# 直连一个 gost relay 服务（wss 传输）
type: tungo
net: 10.10.0.2/24
upstream:
  addr: relay.example.com:443   # 必填（没有 peer 时）
  transport: wss                # tcp | tls | ws | wss，默认 tcp
  server_name: relay.example.com  # TLS SNI / WS Host；留空默认取 addr 的 host
  insecure: false               # false = 校验证书（默认），true = 跳过
  path: /ws                     # ws/wss 的请求路径，默认 /ws
  username: user                # 可选：relay 的 UserAuthFeature
  password: pass
rules:
  - 0.0.0.0/0
  - ::/0
```

```yaml
# 保持现状：relay over p2p tcp
type: tungo
net: 10.10.0.2/24
peer: <base64 公钥>
rules: [...]
```

要点：

- `peer` 与 `upstream.addr` **互斥**：填了 `peer` 时地址就是公钥，`upstream.addr` 不参与。
  同时给两个是配置错误，直接拒绝（见 §5.5）。
- **`peer` 给出时 `transport` 固定为 `tcp`**，写成别的值是配置错误（不是静默忽略：
  用户以为自己选了个传输层，实际没生效，比报错更难查）。`addr`、`server_name`、
  `path`、用户名/密码在有 `peer` 时同样视为无效字段。
- 用户名/密码放在 `upstream` 里，**不复用** `Options.Username/Password`（那两个是 wisper
  隧道服务器的登录凭据）。
- `server_name` 只在直连 + `tls/ws/wss` 时有意义，留空则取 `addr` 的 host。

### 5.3 节点组装规则

`init()` 里原来写死的四行换成两条：

| peer | transport | addr | dialer | 附加 |
|------|-----------|------|--------|------|
| 有 | 固定 tcp | peer key | tcp | `metadata.p2p=provider`（现状，逐字节不变） |
| 无 | tcp | upstream.addr | tcp | 无 |
| 无 | tls/ws/wss | upstream.addr | 对应 dialer | `Dialer.TLS{Secure:!insecure, ServerName:server_name 或空}` +（ws/wss）`ws.host`、`ws.path` |

固定项：

- `node.Connector.Type` 永远是 `relay`。
- `node.Connector.Auth = {Username, Password}`，仅当直连且上游给了凭据。
- `Dialer.TLS.Secure = !insecure`，**默认 true**（§3.3）。
- 直连时 `ServerName` 留空也行 —— node 解析器会取 addr 的 host；但显式给了就用给的。

### 5.4 p2p 的门控

`tungo` **本来就没有** `PeerList`、netview 控制通道和 LAN 路由 claim —— 那些只属于 `tun`
（`tun.go:97-98` 才声明那两个接口）。所以这一节只关掉 tungo 自己会碰 p2p 的地方。

没有 `peer` 时，以下全部不执行（不是「执行了但空转」）：

- `tunnel.AcquireP2PHost` / `ReleaseP2PHost`（这会建 host、读 key 文件、连 DERP/relay）
- `registry.P2PRegistry().Register` / `Unregister` 与 `node.Metadata["p2p"]` 注入
- `host.PunchContext`
- `entrypoint.RestartP2PRunning` 只重启「真的消费 p2p host」的 tungo（`peer != ""`），
  否则轮换身份时会把一个纯代理入口点白白打断
- `Close` 里对应的 Unregister/Release 按是否持有来走（现有 `acquired` 布尔量已够用）

设备、请求历史、统计、分流规则、sniffing 都不受影响。

### 5.5 校验（API 与入口点两层）

创建/更新入口点时：

1. 设备字段不变（`net` 必填、`routes`/`dns` 可解析）。
2. `peer` 与 `upstream.addr` **恰好有一个**：
   - 都没有 → `peer or upstream.addr is required`
   - 都有 → `peer and upstream.addr are mutually exclusive`
3. `transport ∈ {tcp, tls, ws, wss}`；空按 `tcp`。
4. **有 `peer` 时 `transport` 必须是 `tcp`**（或留空取默认）：写成别的值 →
   `p2p upstream is fixed to tcp`。
5. `path` 必须以 `/` 开头（仅 ws/wss 使用）。
6. 无 `peer` 时**请求显式携带** `share_lan`/`direct`/`blocked_peers`/`lan_allow` → 拒绝并
   点名（比静默丢弃好，和今天 `rules` 只属于 tungo 的处理一致）。反过来，更新时从旧对象
   继承来的值（`handleUpdateEntrypoint` 的 carry-forward）在切到无 peer 模式时**静默清掉** ——
   它们不是这次请求说的，用户只是在保存一个新模式。
7. `rules` 语义不变。
8. **`validateTungoSplit` 的 DNS 默认值只对 p2p 生效**：`192.168.100.100` 是 hub 的解析器
   （`api/entrypoint_handler.go:tungoDefaultDNS`），对任意代理毫无意义。无 `peer` 时
   `dns` 留空 = 用手机自己的解析器。

`RunContext` 里对同一组条件再判一次（配置文件和 API 之外的路径也要挡），失败要写
event（`fail()` 已有）。

### 5.6 分流规则语义（我的决定）

白名单语义**保持不变**（空 = 全部直连）。不为了通用代理去翻转默认值 —— 那会让现有
tungo 用户的行为在一次升级里反转。

作为补偿，UI 在规则编辑区加一个「全部流量」预设，一键填入 `0.0.0.0/0` 与 `::/0`；
提示文案说明「空 = 全部直连」。这样 tun2socks 用法是一次点击，而不是一次语义变更。

### 5.7 API 与 UI

#### PUT 语义（存在性与密码）

沿用主配置已经定下的那条约定（[[wisper-api-password-exposure]]）：

- `upstream` **缺席** = 沿用旧对象的上游（和 `Rules`/`BlockedPeers`/`Direct` 的
  carry-forward 同一套）；**出现** = 整体替换。`*upstreamRequest` 足以区分，因为
  `{}` 是一个非 nil 的空块，会被当作「填了但没填全」交给校验。
- `upstream.password` 是 `*string`：`nil` = 保留旧密码，`""` = 显式清空。响应里密码永不
  回显，只回 `has_password` 之类的布尔（与主配置 `keyUpdates` 的做法一致）。
- `peer` 在 PUT 上是**权威值**：空 = 切到直连，同一请求必须带 `upstream.addr`，否则
  400（§5.5.2）。换言之「整体替换」是 PUT 的语义，局部修改走专用端点
  （`PUT /api/entrypoints/{id}/rules` 已有先例）。
- `sameRunOptions` 是整体 `reflect.DeepEqual`，新字段自动被覆盖：`upstream` 改了就走
  重建路径，绝不可能被当成 rules-only 编辑吞掉。

#### 其余

- `entrypointCreateRequest` 增加 `upstream *upstreamRequest`（嵌套对象）。
- `tunnelResponse.options` 回显 `upstream`（密码按上面的约定）。
- `Endpoint()` 在无 `peer` 时返回 `upstream.addr`，否则保持返回 `peer`。这样列表和详情
  卡片有东西可显示（持久化不受影响：`entrypoint.SaveConfig` 写的是 `Entrypoint()`
  即设备网段，`Endpoint()` 是派生值）。
- `web-src/src/api/types.ts`：`EntrypointOptions.upstream?`。
- `entrypoint-detail-page.ts`：
  - 「上游」区块：地址、传输（tcp/tls/ws/wss）、折叠的高级项（server_name /
    insecure / path / 用户名 / 密码）。
  - `peer` 字段保留在 p2p 区块；两者互斥由前端联动（填了 peer 就禁用地址，反之亦然）。
  - 填了 `peer` 时整块「传输 / server_name / path / 认证」隐藏（固定 tcp，显示成一行
    只读说明），避免用户选了个不生效的值。
  - 没有 peer 时隐藏 peers / LAN / direct / blocked 这些区块。
- `entrypoint-type-select-page.ts` 的 tungo 描述改为「tun 分流 / tun2socks 客户端」。
- i18n：`en.ts` / `zh.ts` 同步加 key（两边必须一致，见 [[wisper-ui-i18n]]）。
- `web/assets` 是受跟踪产物，需要重新构建（`make web` 或等价命令）。

### 5.8 文件清单

后端：

- `tunnel/tunnel.go`：`UpstreamOptions` 类型 + `Options.Upstream` + 选项函数；
  隧道那半边的 `LoadConfig`/`SaveConfig`/`restartTunnels` 字面量保持对称。
- `tunnel/entrypoint/tungo.go`：节点组装、p2p 门控、校验、blank import
  （`dialer/tls`、`dialer/ws`）。
- `tunnel/entrypoint/entrypoint.go`：`LoadConfig`/`SaveConfig` 字面量补字段、
  `RestartP2PRunning` 的匹配条件。
- `config/config.go`：`Tunnel.Upstream`（并检查 `config.Write` 对嵌套结构的处理）。
- `api/entrypoint_handler.go`：请求体、校验、`toOptions`。
- `api/tunnel_handler.go`：`tunnelOptionsResp` 增加 upstream 回显。

前端：`web-src/src/api/types.ts`、`pages/entrypoint-detail-page.ts`、
`pages/entrypoint-type-select-page.ts`、`i18n/{en,zh}.ts`，重构建 `web/assets`。

x：**零改动**。

## 6. 测试

1. **组装矩阵**（表驱动，`tunnel/entrypoint`）：无 peer 时 transport(tcp/tls/ws/wss)，
   断言 `ChainConfig` 的 `Addr`、`Connector.Type == "relay"`、`Connector.Auth`、
   `Dialer.Type`、`Dialer.TLS.Secure/ServerName`、`ws.host/path`、以及
   `metadata.p2p` 的缺席；有 peer 时断言组装结果与今天逐字段相同（relay/tcp +
   `metadata.p2p`），且非 `tcp` 的 transport 被拒。
2. **兼容性**：只有 `peer` 的旧配置组装结果与今天逐字段相同。
3. **p2p 未启用**：`RunContext` 在无 peer 时不会调用 `AcquireP2PHost`（用 seam 替换）。
4. **p2p 门控**：无 peer 时不取/不还 host 引用；`RestartP2PRunning` 不重启它；
   `Close` 不会去 Unregister 一个从未注册的 provider。
5. **校验**：API 层覆盖 §5.5 的每一条（互斥、必填、枚举、p2p 固定 tcp、非 p2p 字段、
   DNS 默认值只在 p2p 时生效）。
6. **PUT 语义**：`upstream` 缺席沿用旧的；`{}` 走校验失败；`password` nil 保留 /
   `""` 清空；`peer` 清空 + 无 addr → 400；p2p → 直连的切换不会因为 carry-forward 的
   `direct`/`blocked_peers` 被拒绝；`upstream` 变更会走重建而不是 rules-only 快路径。
7. **拨号冒烟**：进程内起一个 gost `relay` 服务，用组装出的 chain 各拨一次 TCP 和一次
   UDP（`relay` 的 UDP 在同一条流上，正好覆盖 DNS 这类流），并对 `tcp` 与 `ws` 两种传输
   各跑一遍 —— 证明 transport 选择真的生效，不只是配置长得对。`tls`/`wss` 由组装矩阵断言
   dialer 类型与 TLS 字段：一个 TLS 冒烟测试主要验证的是 gost 的 TLS 监听与证书装配，
   与本改动的组装逻辑无关。
8. **回退验证**：至少第 7 条要在「把 transport 写死回 tcp」时真的失败（见
   [[gost-e2e-verification]] 的纪律）。

## 7. 我的决定（可以推翻，推翻成本都很低）

- **只保留 relay**，`http`/`socks5` 不做：省掉标准 SOCKS5 的 `UDP ASSOCIATE` 直连泄漏
  问题，也省掉两套 UDP 语义（§3.4）。
- **p2p 打开时固定 `relay + tcp`**，与今天逐字节一致；指定别的值是校验错误而不是静默
  忽略（§5.2、§5.5.4）。
- `insecure` 默认 **false（校验证书）**，与 gost 的默认相反，理由见 §3.3。
- 分流规则保持白名单语义，另加「全部流量」预设（§5.6）。
- 无 peer 时 `Endpoint()` 返回 `upstream.addr`；DNS 默认值不再套 hub 的解析器
  （§5.7、§5.5.8）。
- PUT 用「缺席 = 沿用 / 出现 = 整体替换」，密码用 `*string` 三态（§5.7）。
- 不做 `upstream` 的「测试连接」按钮（v1 靠 event/日志）。

## 8. 留给实现者

- `config.Write` 的字段顺序与 omitempty 细节。
- UI 表单的具体排布与文案；高级项默认折叠。
- `upstream` 的回显格式（`has_password` 之类的字段名）。
- 桌面端（linux/windows）自建设备的验证深度。
