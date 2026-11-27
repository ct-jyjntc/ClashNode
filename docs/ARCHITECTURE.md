# ClashNode 架构

## 目标

新架构使用与 Magpie 相同的关键路线：

- Go 编译为单一桌面二进制
- Wails v3 托管系统 WebView
- 静态前端资源通过 `embed.FS` 编译进二进制
- 页面和 Go 后端通过本地 JSON API 通信
- 不依赖 Electron、Chromium、Node.js 或前端构建工具

## 进程结构

```text
ClashNode (Go)
  ├─ Wails application
  │   ├─ main window (WKWebView / WebView2)
  │   ├─ system tray
  │   └─ embedded HTTP handler
  ├─ mihomo supervisor
  │   ├─ config merger
  │   ├─ process lifecycle
  │   ├─ REST client
  │   └─ WebSocket traffic reader
  └─ stores
      ├─ settings.json
      ├─ profiles.json
      ├─ subscription decoder
      └─ Geo files
```

## 启动顺序

1. 解析并创建数据目录。
2. 读取设置和订阅状态。
3. 从二进制中释放当前架构的 mihomo 到 `bin/mihomo`。
4. 启动 Wails 窗口、定位托盘。
5. 前端请求 `GET /api/state`，之后每秒轮询状态与流量快照。
6. 用户启动内核时：
   - 检查并并行补齐 `geoip.metadb`、`GeoSite.dat`、`country.mmdb`；
   - 合并当前订阅和设置；
   - 执行 `mihomo -t` 校验；
   - 启动 `mihomo -d <home> -f config.yaml`；
   - 等待控制器 `/version` 可用；
   - 订阅 `/traffic` WebSocket；
   - 按需恢复节点选择并设置系统代理。

## 打包策略

Go 构建标签决定嵌入哪一份内核：

```text
embedded_mihomo_darwin_arm64.go
embedded_mihomo_darwin_amd64.go
embedded_mihomo_windows_amd64.go
embedded_mihomo_windows_arm64.go
```

每个构建只包含一个文件。旧 Electron 配置把所有平台的五个内核同时放进每个 DMG，这是上一版安装包异常增大的主要原因。

当前 Apple Silicon 产物体积为 `.app` 约 52 MB、`.dmg` 约 20 MB；旧
Electron 版本分别约为 532 MB 和 195 MB。系统 WebView 和单架构内核是
主要差异。

## HTTP API

所有 API 都只在 Wails 的 WebView 资源服务器中可达：

- `GET /api/state`：应用、内核、设置、订阅与流量快照
- `POST /api/core/{start|stop|restart|reload}`
- `GET /api/proxies`、`POST /api/proxies/select|delay`
- `GET /api/connections`、`DELETE /api/connections`
- `GET /api/rules`、`GET /api/providers`
- `GET /api/profiles` / `POST /api/profiles/*`
- `GET /api/geo` / `POST /api/geo/*`
- `GET /api/logs?after=<seq>`
- `PATCH /api/settings`

## 安全边界

- 订阅 URL 只作为 HTTP(S) 输入下载，不执行订阅中的 JavaScript。
- 分享链接订阅只解析为 mihomo 代理字段，再交给配置校验；不支持未知协议。
- YAML 解析为数据，随后对策略组引用做修复。
- mihomo 控制器默认绑定回环地址，使用独立随机 secret。
- 设置、订阅和运行配置以 `0600` 权限原子写入。
- TUN 授权通过系统管理员对话框完成，不携带明文命令字符串。
