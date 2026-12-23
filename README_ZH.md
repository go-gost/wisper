# 🪄 Wisper

**静入 · 静出** / **Silent in · Silent out.**

[English](README.md) | 简体中文

Wisper 是一款轻量、自托管的隧道与私有组网管理工具，底层基于 [GOST](https://github.com/go-gost/gost) 网络构建。通过简洁的浏览器控制台以及覆盖桌面、移动端与 Chrome 的全平台客户端，你可以在不配置路由器端口映射和防火墙的前提下，将本地服务快速暴露到公网，或搭建基于公钥鉴权的私有 P2P 隧道与虚拟局域网，并随时掌握实时流量与连接状态。

<p align="center">
  <a href="https://chromewebstore.google.com/detail/wisper-tunnel/ahlnngkgaoapogmejamomgjelgiekpgf">
    <img src="./chrome.png" alt="Available in the Chrome Web Store" width="206">
  </a>
</p>

![Wisper 控制台演示](./wisper.gif)

*浏览器端控制台：一站式创建、启停与监控公网隧道、私有 P2P 通道与虚拟网络。*

## 核心特色

### 1. 公网穿透与私有 P2P 一体化
无论你是想快速把本地服务分享给他人预览，还是希望在不暴露任何公网地址的情况下私密互联设备，Wisper 都能在同一界面下轻松搞定：
- **一键公网穿透**：将本地目录（File，支持上传与基础认证）、Web 服务（HTTP，支持自定义域名与 Host 改写）或原生 TCP / UDP 端口通过 GOST 网络暴露到公网，无需公网 IP 或防火墙配置。
- **无公网地址的私有 P2P**：仅凭**公钥**即可通过 DERP 中继与 STUN 打洞直连对端服务；支持 IPv4 / IPv6 与 KCP / QUIC 传输，优先建立 P2P 直连，打洞不通时自动无感回退至中继。
- **白名单优先的访问控制**：每条 P2P 隧道独立维护允许接入的公钥白名单，支持对端别名、一键启停，以及「请求接入」待审队列，随时批准或忽略敲门的对端。

### 2. 开箱即用的私有组网与分流 VPN
不止于单端口转发，Wisper 内置了完整的三层虚拟网络（TUN）能力：
- **自托管 TUN Hub 组网**：无需公网端口，即可把任意主机变成私有虚拟网络的中心节点；支持为每个对端分配独立虚拟 IP、开启成员间按需 P2P 直连（Mesh），以及**局域网子网共享**（自动优先内核 NAT，不可用时自动降级为用户态 TCP/UDP 转发）。
- **按规则分流的 TUN-Go 入口**：只让匹配规则清单的目标流量走隧道，其余流量直连本地网络；支持保存多组命名规则并**动态切换当前规则组**，切换与编辑都无需断开重连、原地热生效，并内置「最近请求」视图直观查看流量走向。

### 3. 承袭自 GOST 的可观测性与内置排障
基于成熟的 **[GOST](https://github.com/go-gost/gost)** 网络引擎，Wisper 兼顾了连接稳定性与开箱即用的排障体验：
- **实时流量与持久化事件**：实时展示各隧道的上下行速率、连接数并支持重置统计基线；隧道启停、配置变更与 P2P 传输切换事件均持久保存，重启不丢失。
- **内置 P2P 诊断与实时日志**：在设置页即可一键测试 DERP 中继与 STUN 公网映射，生成纯文本 P2P 诊断报告（Doctor），并支持在线查看日志与运行时动态调整日志级别。
- **HTTP / WebSocket 流量审查**：在设置中接入外部 [GOST Inspector](https://github.com/go-gost/inspector) 服务后，即可在隧道详情页直接回看 HTTP 与 WebSocket 请求记录。

### 4. 全平台原生覆盖
- **极简单文件（~15 MB）**：Go 后端内嵌 Lit Web 界面（支持自动浅/深色主题与中英双语），自动持久化状态并在重启后恢复运行中的隧道。
- **桌面端与移动端原生应用**：提供基于 Tauri 2 构建的 Linux（`.deb` / `.AppImage`）、macOS（`.dmg`）、Windows（`.exe`）安装包，以及集成系统 `VpnService` 的 **Android APK**。
- **免安装 Chrome 扩展**：在浏览器中安装 [Wisper Tunnel 扩展](https://chromewebstore.google.com/detail/wisper-tunnel/ahlnngkgaoapogmejamomgjelgiekpgf)，无需命令行即可一键分享本地 HTTP 服务。

## 1 分钟快速上手

Wisper 无需外部数据库，首次启动会自动生成默认配置，开箱即用。

### 方式一：桌面应用、Android 或 Chrome 扩展

- **桌面端与 Android**：前往 [GitHub Releases](https://github.com/go-gost/wisper/releases) 下载对应系统的安装包（Linux `.deb` / `.AppImage`、macOS `.dmg`、Windows `.exe`、Android `.apk`）。
- **Chrome 扩展**：前往 [Chrome 应用商店](https://chromewebstore.google.com/detail/wisper-tunnel/ahlnngkgaoapogmejamomgjelgiekpgf) 安装，一键暴露本地 HTTP 服务。

### 方式二：Docker 运行（推荐用于服务器）

```bash
docker run -d --name wisper \
  -p 8900:8900 \
  -v ~/.config/wisper:/root/.config/wisper \
  gogost/wisper:latest
```

镜像默认将日志输出到 `stderr`，启动后可直接通过 `docker logs -f wisper` 查看日志。

### 方式三：下载预编译程序

1. 前往 [GitHub Releases](https://github.com/go-gost/wisper/releases) 下载对应平台的压缩包并解压。
2. 启动 Wisper，随后在浏览器打开 **`http://localhost:8900`**：

```bash
./wisper
```

如需自定义监听端口：

```bash
./wisper -addr :9000
```

## 支持的隧道与入口

### 隧道（将本地服务暴露给公网或对端）

| 类型 | 用途说明 | 访问方式 |
| --- | --- | --- |
| **File** | 通过 HTTPS 共享本地目录（可选文件上传与基础认证） | `https://<hash>.gost.run` |
| **HTTP** | 通过 HTTPS 暴露本地 HTTP 服务 | `https://<hash>.gost.run` |
| **TCP** | 转发原生 TCP 连接 | `tcp://<hash>.gost.run:<port>` |
| **UDP** | 转发原生 UDP 连接 | `udp://<hash>.gost.run:<port>` |
| **P2P** | 按公钥向白名单对端私密开放本地服务 | 经 DERP / P2P 直连拨号，无公网地址 |
| **TUN** | 搭建私有虚拟网络中心（Hub），支持局域网子网共享 | 对端按公钥经 P2P 接入（需管理员权限） |

### 入口（将远端隧道映射到本地）

| 类型 | 用途说明 |
| --- | --- |
| **TCP** | 在本地监听 TCP 端口并转发至目标 GOST 隧道 |
| **UDP** | 在本地监听 UDP 端口并转发至目标 GOST 隧道（支持 Keepalive 与 TTL） |
| **P2P** | 将本地 TCP 或 UDP 端口流量按公钥转发到远端对端 |
| **TUN** | 通过本地 TUN 设备加入对端搭建的虚拟网络（支持按需直连与屏蔽指定对端） |
| **TUN-Go** | 按规则分流的本地 VPN 入口：仅规则内目标走隧道，其余直连，支持原地热更新规则 |

## 常用配置与使用提示

- **配置与日志路径**：默认配置文件位于 `~/.config/wisper/wisper.yaml`（损坏时自动从 `.bak` 备份恢复），日志位于 `~/.config/wisper/logs/wisper.log`（JSON 格式，单文件 10 MB 轮转，保留 7 天）。
- **启用 P2P 模式**：在控制台 **设置 → P2P** 中配置 DERP 中继地址，并复制本机公钥分享给对端。本机所有 P2P 隧道、入口与 TUN Hub 共用同一个 P2P 主机身份。
- **TUN 设备权限**：在 Linux / macOS 上创建 TUN 设备需要 `root` 或 `CAP_NET_ADMIN` 权限，在 Windows 上需要管理员权限；Android 端由系统 `VpnService` 自动托管。
- **临时覆盖日志设置**：排查问题时可通过命令行参数或环境变量临时生效（不会回写配置文件）：`wisper -log.output stderr -log.level debug` 或 `WISPER_LOG_LEVEL=debug wisper`。

## 进阶文档与源码构建

- **完整技术与 API 参考**（YAML 配置项、P2P/QUIC 调优、REST API、`Wisper-Id` 链路关联、全平台构建与架构说明）：见 [docs/reference.md](docs/reference.md)
- **网络与 TUN 术语说明**：见 [CONTEXT.md](CONTEXT.md)
- **从源码构建**（需要 Go 1.26+ 与 Node.js 22+）：

```bash
make web
go build -o wisper .
./wisper
```

## 许可证

MIT
