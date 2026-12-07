# macOS 打包与发布指南

本项目使用 [scripts/package.sh](../scripts/package.sh) 统一完成测试、前端构建、Go 交叉/通用编译、签名验证以及 `.app` / `.dmg` / `.zip` / `SHA256SUMS.txt` 打包。

## 为什么提供独立打包脚本

1. **自动屏蔽 `GOROOT` 冲突**：若本机同时安装了 Homebrew Go 与 mise/asdf Go，脚本会自动 `unset GOROOT`，确保 `go` 工具链版本一致。
2. **外接磁盘与受限环境兼容**：`mygo build` 默认生成 `.dmg` 时会调用 `hdiutil attach` 挂载读写镜像，在外接卷（如 `/Volumes/...`）或受限权限下可能失败。打包脚本改用临时目录配合免挂载的 `diskutil image create from`（旧版 macOS 自动回退到 `hdiutil create -srcfolder`），稳定生成内含 `Applications` 快捷方式的压缩 `.dmg`。
3. **一次性产出完整分发包**：同时输出可直接双击运行的 `.app`、拖拽安装的 `.dmg`、适合归档或公证的 `.zip`，以及校验文件 `SHA256SUMS.txt`。

## 常用命令

```bash
# 默认：打包当前 Apple Silicon (darwin/arm64)
bun run package

# 打包通用二进制 (Apple Silicon + Intel)
bun run package:universal

# 指定版本号或跳过测试快速出包
./scripts/package.sh --version 0.2.0 --skip-tests

# 使用 Apple Developer ID 签名（对外分发）
./scripts/package.sh --platform darwin/universal --sign "Developer ID Application: Your Name (TEAMID)"

# 仅生成 .app（不生成 .dmg 和 .zip）
./scripts/package.sh --skip-dmg --skip-zip
```

## 打包产物说明

默认输出到 `build/` 目录（已被 `.gitignore` 忽略）：

```text
build/
├── darwin-arm64/
│   └── Event Monitor.app          # 已签名应用包（内嵌 libSqlitecore.dylib）
├── event-monitor-0.1.0-arm64.dmg  # 压缩磁盘镜像（含 Applications 快捷方式）
├── event-monitor-0.1.0-arm64.zip  # ditto 保留资源分支的压缩包
└── SHA256SUMS.txt                 # .dmg / .zip 的 SHA-256 校验值
```

## 参数列表

| 参数 | 默认值 | 说明 |
| --- | --- | --- |
| `--platform` | `darwin/arm64` | 目标平台：`darwin/arm64`、`darwin/amd64`、`darwin/universal` |
| `--version` | 读取 `mygo.config.ts` | 覆盖打包版本号 |
| `--sign` | `-`（ad-hoc 本地签名） | 传入证书名进行正式签名 |
| `--out` | `build` | 输出目录 |
| `--skip-tests` | 关闭 | 跳过 `go vet` 与 `go test -race` |
| `--skip-dmg` | 关闭 | 跳过 `.dmg` 镜像制作 |
| `--skip-zip` | 关闭 | 跳过 `.zip` 归档制作 |

## 通过 GitHub Actions 自动发布 Release

仓库内置了 [.github/workflows/release.yml](../.github/workflows/release.yml)，只要推送符合 `v*.*.*` 格式的标签，GitHub Actions 就会自动在 `macos-15` 上构建 Apple Silicon（`arm64`）与 Intel（`amd64`）双架构安装包并发布到 GitHub Releases：

```bash
# 1. 更新 mygo.config.ts 中的 version（可选，CI 也会按 tag 自动注入版本号）
# 2. 打标签并推送
git tag v0.2.0
git push origin v0.2.0
```

Release 会自动附带以下文件，客户端的「检查更新 / 一键更新」会直接读取最新 Release：

- `event-monitor-<version>-arm64.dmg` / `event-monitor-<version>-arm64.zip`
- `event-monitor-<version>-amd64.dmg` / `event-monitor-<version>-amd64.zip`
- `SHA256SUMS.txt`（客户端一键更新前自动校验完整性）

也可以在 GitHub 仓库的 **Actions → Release → Run workflow** 中手动触发一次构建验证产物。

