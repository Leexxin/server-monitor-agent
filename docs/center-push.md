# 安装后主动上报 sma-center

新版 SMA 在 Linux 和 Windows 中使用相同的主机快照与上报循环。安装时放置每台机器独立的受保护配置，服务启动后立即尝试推送，此后每 30 秒一轮。首次上报在中心“通知”中等待所有者确认；只有确认才生成资源和卡片，忽略不会接入。

## 准备配置

由中心管理员签发单机 `sma-center.json`（详见 sma-center 的 `docs/agent-push.md`），内容格式：

```json
{
  "centerUrl": "http://CENTER_IP:8080",
  "enrollmentToken": "REPLACE_WITH_DEVICE_SCOPED_KEY",
  "agentUrl": "http://AGENT_IP"
}
```

`agentUrl` 是可选的资源入口资料，中心不会回连该地址；推送不包含 Agent 的拉取 Token，也不要求额外开放入站端口。每机配置不能共用，不能放进公开 MSI/ZIP、共享下载根目录、Git、安装日志或截图。使用受保护渠道传递；跨不可信网络使用 HTTPS，程序不绕过证书验证且不跟随重定向。

## Linux

先保护地放置配置再安装，可做到安装完成自动上报：

```sh
sudo sh scripts/configure-center.sh /protected/path/sma-center.json
sudo sh install-sma.sh
```

或在本次安装时提供侧边配置文件：

```sh
sudo env SMA_CENTER_CONFIG_SOURCE=/protected/path/sma-center.json sh install-sma.sh
```

安装器在最后启动前写入 `/opt/sma/config/center.json`，`sma:sma`、`0600`。原生包 postinstall 会修正预先放置的文件属主；升级保留此文件。已经运行时可单独执行 `configure-center.sh`，下一轮读取，无需重启。通用安装器也保留并修正既有配置的权限。

如使用其他目录，指定 `--center.config-file=/absolute/path/center.json` 或 `SMA_CENTER_CONFIG_FILE`。默认与 `--web.auth-token-file` 位于同目录；未指定鉴权文件时默认为 `/opt/sma/config/center.json`。该选项不包含密钥原文。

## Windows

管理员运行新版 `install-sma.ps1`：同目录放置单机 `sma-center.json`，或显式指定：

```powershell
.\install-sma.ps1 -MsiPath .\sma_VERSION_windows_amd64.msi -CenterConfigPath C:\Protected\sma-center.json
```

脚本安装 MSI 后，将配置写入 `%ProgramData%\SMA\center.json`，关闭继承并限制 SYSTEM/Administrators 访问。不改变已有监听、Token 或防火墙。仅推送时无需 `-ListenAddress` 或 `-AllowedSource`，默认本机监听即可。直接双击公共 MSI 时，需事先保护地放置上述 ProgramData 配置；公共 MSI 不内嵌私有配置。

需要使用包含本功能的新二进制，旧 MSI 无法识别推送配置。Windows 使用原生采集器，与 Linux 调用同一上报代码。Windows 原生 MSI 安装、权限和真实系统运行仍需 Windows 实机验收；交叉编译不等于 MSI 验收。

## 时效、重试和身份

- 首次立即尝试，成功通常每 30 秒；中心忽略后最多每 5 分钟再试。
- 网络或配置故障按 5/10/20/40/60 秒重试，恢复后继续。日志只写通用延迟提示，不输出 URL、Token、上游响应或主机快照。
- 丢失配置时上报关闭，本地指标和服务照常工作。配置错误不会使本地监控停止；每轮重新读取文件，支持修正和轮换。
- 没有离线历史队列，离线期间保留空缺，不将旧数据补成当前正常样本。
- 同一配置重装使用原设备 ID，不生成重复通知。更换配置可能变成新设备，轮换请由中心指定原资源 ID。
- 主机时钟需准确；中心拒绝超过 90 秒的旧样本、超前 30 秒或倒序样本。首次 CPU/I/O 没有差分基线时留空。
- 中心必须先完成 TOTP 绑定才能接收；上报凭据仅能发送该设备快照，不能批准接入或调用管理 API。

JSON API、Prometheus、旧中心拉取、服务发现、既有配置和 Token 的行为不变。新主机主动上报的通知目前只覆盖主机，不把服务发现结果冒充已接入数据库/中间件监控。

## 新安装自动登记（开发分支）

新安装为每台设备生成独立的受保护身份，默认中心 `http://192.168.33.124:8080`，发送到 `/api/agent-discovery`。无需事先手工签发配置；新机器仍先进入中心通知，确认后才生成卡片。Linux 安装阶段用 `sma --center.init-config` 初始化；可用 `SMA_CENTER_URL` 指定中心或 `off` 禁用首次初始化。Windows MSI 的 provision 阶段自动初始化 `%ProgramData%\SMA\center.json`。已有配置、Token 和中心身份保持，不会被重装覆盖。自动配置中的 `autoEnroll:true` 与手工签发方式兼容。

中心须显式启用 `SMA_CENTER_AGENT_AUTO_ENROLLMENT=true`，默认关闭新设备自登记。关闭后已登记身份仍可上报。新设备按来源限速，待确认最多 100 台；未确认不会建立监控资产。忽略不是永久撤销；撤销仍用中心管理 CLI。凭据只保存于本机受保护文件，中心保存摘要。HTTP 地址仅适用于可信内网，其他网络使用 HTTPS。
