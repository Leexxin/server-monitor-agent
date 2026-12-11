# Windows v0.3.2-rc.1 候选

新增每机受保护配置驱动的主机快照主动推送。安装脚本支持相邻 `sma-center.json` 或 `-CenterConfigPath`；不改变默认本机监听、不上传 Agent 拉取 Token。中心先进入通知，由所有者决定是否生成资源和卡片。

此文档是开发候选说明，不表示标签、Release 或生产部署已完成。构建脚本默认版本升为 0.3.2-rc.1，避免新代码冒用旧预览版本。Windows runner 增加真实 MSI + 侧边配置 + 原生指标主动推送验证；用户 Windows 10/11 实机仍需验收。

安装配置与时效、重试见 [主动上报中心](../center-push.md)。保留旧配置、Token 和上报配置；新版 MSI 仍为未签名预览包。
