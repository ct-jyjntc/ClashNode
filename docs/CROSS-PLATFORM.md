# 平台支持

## macOS

已实现：

- Go/Wails 桌面窗口与菜单栏
- 系统代理（`networksetup`）
- TUN 管理员授权（对运行时 mihomo 设置 setuid）
- 订阅、节点、连接、规则、日志和 Geo 资源
- ad-hoc 签名 `.app` 与 DMG

已在 Apple Silicon 实机验证真实订阅导入、内核启动、策略组/节点选择、
HTTP 代理链路、活动连接、日志和订阅更新。系统代理和 TUN 需要修改本机
网络权限，本次没有开启，因此实际系统级接管仍未验证。

## Windows

已实现：

- Go/Wails 源码路径和 WebView2 兼容
- 基础 WinINet 注册表系统代理与 WinHTTP 设置
- 当前架构的 mihomo 内核嵌入
- `make windows` 可交叉编译 x64 `exe`，`WINDOWS_ARCH=arm64` 可构建 arm64

尚未完成：

- Windows TUN Helper Service
- Wintun 安装与管理员服务生命周期
- RAS 拨号连接的系统代理覆盖
- Windows 安装器、签名与实机验收

在 Windows TUN、服务安装和签名流程完成前，不应把 Windows 包标记为与 macOS 同等可用。
