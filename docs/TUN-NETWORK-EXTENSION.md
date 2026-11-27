# TUN 与未来 Network Extension

## 当前 macOS 路径

ClashNode 沿用本地开发场景常见的 setuid 路线：

1. 把 mihomo 释放到 `~/Library/Application Support/clashnode/bin/mihomo`。
2. 用户开启 TUN 时，通过 macOS 管理员授权对话框执行 `chown root:admin` 和 `chmod +sx`。
3. mihomo 以提权后的二进制创建 utun 设备。
4. 内核就绪后，把当前默认网络服务的系统 DNS 指向可被 TUN 接管的上游地址；
   原 DNS 设置保存在 `tun-dns-backup.json` 中。
5. 关闭 TUN、停止内核、应用退出或内核异常退出时，恢复原系统 DNS 并清理备份。
6. 下次启动时如果发现遗留的 DNS 备份，会先恢复，避免崩溃后网络失联。

TUN 流量本身由 mihomo 的 `auto-route` 接管；系统 DNS 必须一并切换，否则
macOS 会继续向本地路由器查询，DNS 绕过 TUN 后会得到污染地址，表现为
代理已连接但 Google 等站点 TLS 握手失败。

这条路径依赖本机权限，不适合 Mac App Store，也不适合作为长期的分发级 Network Extension 方案。

## 生产方案

生产级实现需要：

- Apple Developer Program
- `com.apple.developer.networking.networkextension` entitlement
- App Group 与 XPC / 文件容器
- `NEPacketTunnelProvider` 扩展目标
- 扩展与应用分别签名、公证
- 用 `NETunnelProviderManager` 管理 VPN 配置

扩展应只负责隧道生命周期，不把密钥或订阅内容写入日志。

## Windows

旧 Electron 版本使用独立 Windows Service + Wintun。新 Go 架构尚未完成这部分迁移，因此 Windows TUN 在迁移完成前应保持不可用状态。
