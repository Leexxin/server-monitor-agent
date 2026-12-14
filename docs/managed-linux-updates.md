# Linux 中心下发更新

此组件只运行在 Linux。本轮 Windows Agent、发布通道与安装包不变。

## 支持范围与初始化

首期受管更新支持 Debian/Ubuntu 的 systemd + DEB（amd64/arm64）。其他 Linux 安装、采集和主动上报保持原有能力，中心显示更新组件未就绪，不下发不兼容包。

先以原有可信安装入口安装带 `sma-update-worker` 的包。由管理员通过可信通道核对中心的 Ed25519 公钥、已接入节点 ID，初始化一次：

```sh
sudo /opt/sma/bin/sma-update-worker init --center http://CENTER:8080 --public-key TRUSTED_PUBLIC_KEY --node-id ACCEPTED_RESOURCE_UUID --health http://127.0.0.1:9108
sudo systemctl enable --now sma-update-worker.timer
```

策略 `/etc/sma/update-policy.json` 必须 root:root 0600。禁止从未经核对的 HTTP 响应自动信任公钥。更新不会修改 Agent 监听地址、防火墙或既有代理。

## 更新流程

中心 SMA Agent 页上传内部候选 DEB，选择版本、架构及节点，发起任务。更新包不是 GitHub 正式发布。节点轮询任务，验证 Ed25519 签名、节点、时间、架构、版本、长度和 SHA-256，然后核验 DEB 产品名、版本、架构。仅调用固定 dpkg 命令，不支持远程 shell。

主进程继续使用 sma 用户。独立 root worker 安装包，备份并恢复原配置、身份及 Token，重启原 SMA 服务，实际 `/version` 等于目标版本后才报告成功。进度与固定文本日志回传中心；原始安装器输出不上传，避免泄露凭据。任务与进度落盘 `/var/lib/sma-updates`（root 0700），中断后不会盲目重复 dpkg。失败需查看节点本地包管理器和服务日志；不自动降级。

```sh
sudo journalctl -u sma-update-worker.service -n 80 --no-pager
sudo systemctl status sma.service sma-update-worker.timer
```

成功状态必须同时满足实际运行版本、服务健康、配置保留。中心失联会保留结果并重试上报，不能把失联当成功。卸载保留根策略与受保护历史以供审计；重新接入不同中心必须由管理员重新配置。

下载完整性检查覆盖截断、多余字节、内容篡改和超出上限；任何失败都在 dpkg 执行前中止。
