# SMA 文档目录

本目录随源码提交和发布标签维护。服务器上安装包附带的文档位于 `/opt/sma/docs/`，也可从 Release 下载独立文档包。

| 使用场景 | 文档 |
| --- | --- |
| Windows MSI、接口、完整生命周期及验收 | [Windows 指南](windows/README.md) |
| Windows 首版验证范围 | [Windows v0.3.0-rc.1](releases/windows-v0.3.0-rc.1.md) |
| Windows 图形管理与安装体验 | [Windows v0.3.1-rc.1](releases/windows-v0.3.1-rc.1.md) |
| 安装、Token、启停、自启、升级、卸载 | [全生命周期操作](lifecycle.md) |
| 从 GOFTP 自动选择版本和架构 | [自动安装](automatic-installation.md) |
| iStoreOS/OpenWrt 的 procd 安装与运维 | [自动安装](automatic-installation.md)、[全生命周期操作](lifecycle.md) |
| 原生 DEB/RPM/APK、通用包与监听配置 | [安装与卸载](installation.md) |
| sma-center 配置后无法获取数据 | [连通性与鉴权排障](troubleshooting.md) |
| CPU、内存、磁盘接口与鉴权 | [指标接口对接](api-integration.md) |
| sma-center 版本展示与指标卡片解析 | [sma-center 版本与指标解析](sma-center-version-metrics.md) |
| 中间件、数据库、SFTP 自动发现与上报 | [自动发现接口对接](discovery-api-integration.md) |
| 架构和开发设计 | [开发设计](server-monitor-agent-development.md) |
| 修改、验证、Git 提交与发布规范 | [文档维护与发布](maintenance.md) |
| 当前版本交付范围及验证边界 | [v0.2.3 发布说明](releases/v0.2.3.md) |
| procd 适配范围及验证边界 | [v0.2.4 发布说明](releases/v0.2.4.md) |
| GOFTP 版本目录与固定入口 | [v0.2.5 发布说明](releases/v0.2.5.md) |
| iStoreOS 安装兼容性修复 | [v0.2.6 发布说明](releases/v0.2.6.md) |
| iStoreOS Token 生成兼容性修复 | [v0.2.7 发布说明](releases/v0.2.7.md) |
| 快照与主动上报增加 Agent 版本 | [v0.2.8 发布说明](releases/v0.2.8.md) |
| Ubuntu/Debian 包名冲突修复 | [v0.2.9 发布说明](releases/v0.2.9.md) |

首次使用建议从全生命周期操作开始；遇到面板无数据时，先按照排障文档从调用方环境验证地址和鉴权。

- [安装后主动上报中心](center-push.md)：逐机配置、通知确认、Linux/Windows 安装、时效与重试。

- [Windows v0.3.2-rc.1 开发候选](releases/windows-v0.3.2-rc.1.md)。

- [Linux v0.2.10 受管理安装](releases/v0.2.10.md)。
- [Windows v0.3.3-rc.1 远程访问、在线升级及托盘](releases/windows-v0.3.3-rc.1.md)。

- [Linux 中心下发更新](managed-linux-updates.md)
