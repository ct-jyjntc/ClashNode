# ClashNode

一个安静、清晰的 mihomo 桌面客户端，使用 **Go + Wails v3 + 系统 WebView** 构建。界面不依赖 Electron、Chromium 或 Node.js 运行时，安装包只携带当前平台所需的一份 mihomo 内核。

当前版本：`0.2.0`

## 技术栈

- **桌面壳**：Go 1.26 + Wails v3
- **渲染层**：macOS WKWebView / Windows WebView2
- **前端**：原生 HTML、CSS、JavaScript，无打包器、无前端运行时依赖
- **代理内核**：mihomo 1.19.28
- **数据交换**：Wails 内置静态服务器上的轻量 JSON API

## 功能

- 启动、停止、重启和热重载 mihomo
- 远程订阅、本地 YAML、订阅自动更新与流量信息解析
- Base64 订阅及常见分享链接（SS、SSR、VMess、VLESS、Trojan、Hysteria、TUIC）转换
- 配置合并：端口、DNS、TUN、规则、自定义节点和策略组
- 策略组展开、节点选择、全量 / 分组 / 单节点延迟测试、排序、筛选与当前节点定位
- 订阅拖拽排序、剪贴板导入、YAML 编辑、扩展规则 / 节点 / 策略组、复制、批量更新与自动更新
- 实时上下行流量、连接详情、关闭记录、排序，以及规则和节点提供者管理
- 实时 mihomo 日志、暂停、搜索和级别筛选
- Geo 关键数据自动补齐、资源下载、DNS / Fake-IP 缓存清理
- macOS 系统代理、TUN 管理员授权、登录时启动、全局快捷键、本地 ZIP 备份与恢复
- 菜单栏常驻、实时速率、模式 / 策略组 / TUN / 系统代理快捷菜单
- 运行时配置查看、GitHub 正式版更新检查、深浅色系统外观、中文界面、窄屏与侧栏收起布局

## 构建

环境要求：

- Go 1.26+
- macOS 12+ 与 Xcode Command Line Tools（构建 macOS 版）
- Windows 10/11 与 WebView2（运行 Windows 版）

```bash
make test       # Go 单元测试
make app        # 构建 dist/ClashNode.app
make dmg        # 构建 DMG
make dev        # 直接运行
make windows    # 交叉编译 Windows x64 GUI 程序
make windows WINDOWS_ARCH=arm64
```

`Makefile` 会通过构建标签只嵌入当前目标架构的一份 mihomo：

- macOS arm64：`mihomo-darwin-arm64`
- macOS x64：`mihomo-darwin-amd64`
- Windows x64 / arm64：对应的 `mihomo-windows-*.exe`

不再把 macOS、Windows 和多个架构的内核同时塞进每个安装包。

当前 Apple Silicon 构建实测：

| 产物 | 旧 Electron 版本 | Go / Wails 版本 |
|---|---:|---:|
| `.app` | 约 532 MB | 约 52 MB |
| `.dmg` | 约 195 MB | 约 20 MB |

安装包变小的主要原因是改用 macOS 自带 WKWebView，不再携带 Chromium 和
Node.js；同时每个构建只嵌入一份 mihomo，而不是把多平台、多架构内核一起
打包。当前 DMG 使用 ad-hoc 签名，未做 Apple 公证；如果从网络下载，首次
打开仍需 Gatekeeper 放行或使用本地构建。

## 数据目录

与旧版保持兼容：

| 平台 | 路径 |
|---|---|
| macOS | `~/Library/Application Support/clashnode/` |
| Windows | `%APPDATA%/clashnode/` |

主要文件：

```text
settings.json
profiles.json
profiles/*.yaml
config.yaml
secret.txt
bin/mihomo
```

首次启动会把内置 mihomo 原子释放到 `bin/`。订阅和配置以 `0600` 权限写入。
如果缺少关键的 Geo 数据，启动内核前会先尝试补齐，失败时记录日志并继续。

## 架构

```text
main.go
  └─ internal/gui        Wails 窗口、托盘、JSON API、静态资源
       ├─ internal/store 设置、订阅、Geo 资源
       ├─ internal/mihomo 配置合并、内核生命周期、控制器客户端
       └─ internal/system 系统代理与 TUN 授权

internal/gui/assets     原生前端（HTML / CSS / JS）
resources/bin           构建时嵌入的内核资源
packaging/darwin        macOS Info.plist
```

详细说明见 [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md)。

## 当前迁移边界

Go/Wails 版本已经覆盖日常使用主链路，但以下旧 Electron 功能尚未迁移或只完成了基础实现：

- Windows TUN 服务（旧 Rust Helper 服务尚未接入新架构）
- Windows 系统代理目前为基础注册表 / WinHTTP 实现，尚未覆盖 RAS 拨号连接
- WebDAV 备份、脚本覆盖
- 旧版 Electron/React 实现已归档到 `legacy-electron/`，不参与当前构建

Windows 目前只产出可直接运行的 `exe`，没有安装器、服务安装和实机验收。

这些能力不会在界面里假装可用；后续实现时应继续遵守同样的数据兼容和真实路径验证要求。

## 内核与许可

mihomo 由其项目自身许可约束。ClashNode 只负责配置管理、进程生命周期和桌面交互。
