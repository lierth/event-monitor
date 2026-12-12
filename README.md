# Event Monitor

Event Monitor 是一个运行在 macOS 菜单栏与小窗口中的本地事件监控工具。用户导入本地脚本或事件包，程序负责定时调度、保存状态与运行日志、加密管理密钥，并在目标状态达成时通过 Telegram / Bark 发送通知。

## 核心能力

- **事件导入与导出**：支持 `.zip` 事件包、本地事件目录和单个脚本文件导入；导入时复制到应用数据目录，移动或删除源文件不影响运行；支持一键导出干净的事件包（不含密钥）。
- **调度与容错**：支持一次性执行、按秒固定间隔循环、手动立即运行（不打乱原有计划）、试运行测试脚本；支持超时终止子进程树、同事件防重叠、全局并发限制；支持匹配后停止/继续、失败后继续/重试/达到阈值自动暂停。
- **持久化与恢复**：基于 SQLite 本地存储事件、运行状态、历史记录和通知投递队列，重启应用后自动恢复监控与未完成投递。
- **通知与去重**：内置 Telegram、Bark 通知渠道与测试通知，独立投递互不阻塞，支持 `first_match` / `on_change` / `every_match` 去重、冷却时间和退避重试队列。
- **代理与配置管理**：支持跟随 macOS 系统代理（默认）、关闭代理、自定义 HTTP/SOCKS5 代理；通知和代理配置直接保存在本机应用数据目录，运行日志与报错自动脱敏，导出事件包不含密钥。
- **macOS 桌面体验**：单击菜单栏图标查看状态、打开主窗口、导入事件、批量暂停或恢复、打开设置、检查更新或退出，右键显示或隐藏窗口、单实例保护、登录自启、浅色/深色主题与 Reduce Motion 适配。
- **自动检查与一键更新**：直接检查 GitHub Releases 最新版本，支持在应用内一键下载、SHA-256 校验、验签替换并自动重启；配合 GitHub Actions，推送 `v*.*.*` 标签即可自动构建并发布 Release。

## 文档

- 监控脚本协议：[docs/script-protocol.md](docs/script-protocol.md)
- 示例事件包：[examples/hello-monitor](examples/hello-monitor)
- 本地私人监控脚本目录：`monitors/`（已加入 `.gitignore`，不会提交到 Git）
- macOS 打包与发布指南：[docs/packaging.md](docs/packaging.md)

## 开发与打包

```bash
# 重新生成 Go -> TypeScript 绑定
bun run generate

# 运行前端类型检查与构建
bun run build:web

# 运行后端竞态单元测试
bun run test:go

# 启动开发模式
bun run dev

# 一键测试并打包 macOS .app / .dmg / .zip（默认 darwin/arm64）
bun run package

# 打包通用二进制（Apple Silicon + Intel）
bun run package:universal

# 校验并打包本地监控事件包（输出可直接导入的 .zip）
bun run pack:monitor -- --all
```

打包脚本位于 [scripts/package.sh](scripts/package.sh)，支持 `--platform`、`--version`、`--sign`、`--skip-tests`、`--skip-dmg`、`--skip-zip` 等参数，详情见 [docs/packaging.md](docs/packaging.md)。
