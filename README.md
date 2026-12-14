# SMA — Server Monitor Agent

SMA 是轻量级服务器监控 Agent，通过 Prometheus 和 JSON 快照提供指标。Linux 直接读取 `/proc` 和 `statfs(2)`；Windows x64 预览版直接调用系统 API，提供 CPU、内存、固定卷容量及 I/O、运行时间。Windows 安装和对接见 [Windows 指南](docs/windows/README.md)。

除监控指标外，SMA 还提供外部触发的异步自动发现，可识别常见中间件、数据库和 SFTP/FTP 服务，并支持把发现结果上报到管理员预配置的固定地址。

## 快速开始

```bash
go test ./...
mkdir -p dist
go build -trimpath -o dist/sma ./cmd/sma
./dist/sma
```

默认监听 `127.0.0.1:9108`：

```bash
curl http://127.0.0.1:9108/healthz
curl http://127.0.0.1:9108/v1/snapshot
curl http://127.0.0.1:9108/metrics
```

生产环境远程访问示例：

```bash
./sma \
  --listen-address=0.0.0.0:9108 \
  --web.auth-token-file=/etc/sma/token
```

`/metrics` 和 `/v1/snapshot` 会要求 Bearer Token；`/healthz`、`/readyz` 和 `/version` 保持无鉴权，便于基础设施探测。

## 文档

Windows 推荐直接运行 MSI，安装完成打开“SMA 管理中心”。服务状态、Token、连接配置、日志、启停、自启、升级和卸载均提供图形入口，参见 [Windows 操作指南](docs/windows/README.md)。

- [统一文档目录](docs/README.md)
- [sma-center 无数据排障](docs/troubleshooting.md)
- [文档维护与发布规范](docs/maintenance.md)
- [版本变更记录](CHANGELOG.md)
- [开发设计](docs/server-monitor-agent-development.md)
- [接口对接](docs/api-integration.md)
- [sma-center 版本与指标解析](docs/sma-center-version-metrics.md)
- [安装与卸载](docs/installation.md)
- [自动安装](docs/automatic-installation.md)
- [安装到卸载：全生命周期操作](docs/lifecycle.md)
- [自动发现接口对接](docs/discovery-api-integration.md)

## 发布与制品

源码由 Git 管理，`dist/` 不进入源码提交。DEB、RPM、APK、通用安装包和 SHA-256 校验文件通过 GitHub Releases 发布。推送 `v*` 标签会触发 CI 自动测试、跨架构构建并上传全部制品。

## 支持范围

- 稳定平台：Linux；Windows x64 为预览版，实际验证范围见 Windows 指南
- 架构目标：amd64、arm64
- Go：1.23 或更高版本
- 部署方式：优先使用 systemd，也可运行于容器

- [安装后主动上报中心](docs/center-push.md)：逐机配置、通知确认、Linux/Windows 安装、时效与重试。

## 中心按节点更新（Linux）

Debian/Ubuntu 的签名任务、首次初始化、进度日志与失败处理见 [Linux 中心下发更新](docs/managed-linux-updates.md)。此能力不改变 Windows 安装与升级流程。
