# 变更记录

## 未发布

- Linux 增加独立 root 签名更新 worker，首次可信初始化后由中心按节点下发 DEB 更新任务；回传阶段、进度和固定文本日志，保留原配置和设备身份。本轮不更新 Windows Agent。详见 docs/managed-linux-updates.md。

- Linux/Windows 可通过受保护的每机配置主动上报主机指标；中心先通知，再由所有者选择接入。
- 重试、时效与身份去重，不向中心发送本机拉取 Token；原接口、默认监听和已有配置保留。

## v0.2.9

- Ubuntu/Debian DEB 包更名为 `server-monitor-agent`，避免发行版仓库的同名 `sma` 包通过更新替换监控代理。
- 一键安装仅迁移经 `/opt/sma/bin/sma` 文件归属验证的旧 `sma` 包；卸载命令也只卸载正确包，不会误删发行版的同名软件。
- 运行路径、服务名、指标接口和已有配置/Token 不变；RPM、APK 与通用包名称保持不变。

## v0.2.8

- 主机 JSON 快照和自动发现主动上报新增顶层 `agentVersion`，方便 sma-center 与接收系统直接记录 SMA 程序版本。
- 该字段不改变 `schemaVersion`、已有字段或 Bearer Token 格式；旧版 Agent 可能没有此字段。

## v0.2.7

- 修复 iStoreOS/OpenWrt 缺少 `od` 时无法生成 Bearer Token 的问题；使用安装器已要求的 `sha256sum` 处理 32 字节系统随机数。
- 增加无 `od` 的生命周期回归测试，并验证随机数读取长度。原有配置和 Token 不变，Agent API 不变。

## v0.2.6

- 修复 iStoreOS/OpenWrt 通用包安装依赖系统中可能不存在的 `install` 命令；一键安装器同步改为使用 BusyBox 常见命令。
- 通用包只在安装完成后写入版本标记；一键安装器遇到缺少程序、配置或服务脚本的同版本残缺安装时自动重装。
- 发布流程增加通用包安装、重装、Token 保留和卸载的 Linux 集成验证。Agent API 和 Token 格式不变。

## v0.2.5

- 一键安装入口固定在 GOFTP 分享根目录，自动从不可变 `v版本/` 目录获取该版本的校验清单、安装包和管理脚本。
- Release 增加可直接部署的 GOFTP 目录包；发布器回读校验所有文件，并在最后切换 `latest.txt`。
- `--version` 可直接选历史版本，无需根目录版本索引；对 SFTPGo 返回的 HTML 错误页给出明确错误。Agent API 与 Token 格式不变。

## v0.2.4

- Linux 通用包新增 iStoreOS/OpenWrt procd 服务脚本，自动安装支持自启、状态与完整管理命令。
- 在 OpenWrt 缺少账户管理命令时尝试通过 opkg 安装 shadow 工具；不改变现有 DEB/RPM/APK 服务文件归属。
- 补充 root 直接执行、架构、存储及实机验证边界说明。Agent API 和 Token 格式不变。

## Windows v0.3.1-rc.1

- 中文 MSI 向导、完成页和开始菜单，新增原生桌面管理中心，覆盖连接、Token、服务、日志、升级与卸载。
- GUI 按需运行，关闭不停止 Go 服务；保留旧配置和 Token，新增真实旧包升级及 GUI 渲染验证。
- 新版 GUI 依赖 Windows .NET Framework 4.7.2+，预览包未签名。

## Windows v0.3.0-rc.1

- Windows x64 原生指标、服务、MSI、完整验证 ZIP，附安装、诊断、Token、升级和卸载工具。
- 新增主机平台、系统盘、不支持字段，保持 v1 API；Linux 持续回归。
- Windows CI 验证，用户 Windows 10 LTSC 验收待完成，预览包未签名。

## v0.2.3

- 统一源码文档目录与维护约定，新增 sma-center 连通性排障和真实恢复案例。
- 所有包交付新增文档，Release 增加独立文档包及可追溯发布说明。
- 无 Agent API 和 Token 协议变更。

## v0.2.2

- 增加 sma-ctl 全生命周期管理和安装时自动配置 Bearer Token。
- 修复升级时 Token 文件属主被重置，以及手动恢复触发 systemd 启动频率限制的问题。
- 增加 Linux DEB 全生命周期验证。v0.2.1 发布验证未通过，未发布制品，由 v0.2.2 完成交付。

## v0.2.0

- 增加外部触发的服务发现及固定地址上报。
- 提供双架构 DEB、RPM、APK 和通用安装包。

## Managed installation development

- Fresh managed installs enable authenticated remote listening and create a per-device reporting identity; reinstallations preserve existing configuration.
- Windows adds a branded application/shortcut/tray icon, close-to-tray background operation, and GUI/CLI online upgrades through the configured center with package identity/hash checks.

## 未发布：服务器信息维度与资产对账

v1 可选增加系统名称/版本、内核或构建号、系统身份摘要、可读 SMBIOS UUID 和网卡 MAC/IP。不提升 Agent 权限，原指标和认证保持兼容。来宾容量与虚拟化分配容量明确区分；尚未发布或声明全平台部署。
