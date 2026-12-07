# 监控脚本协议

事件脚本由 Event Monitor 在本机启动。脚本从标准输入（`stdin`）读取一份 JSON，向标准输出（`stdout`）写入一份 JSON 结果。标准错误（`stderr`）用于诊断日志，应用会自动脱敏后保存到本地日志文件并在运行记录中展示摘要。

## 目录结构

完整事件包是一个目录或 `.zip` 压缩包；也支持直接导入单个脚本文件（应用会自动复制脚本并生成最小 `manifest.json`）：

```text
my-event/
├── manifest.json
├── monitor        # 入口脚本，由 runtime 决定执行方式
├── README.md      # 可选，在事件详情中展示
└── fixtures/      # 可选，本地样例或辅助文件（导入时会完整保留）
```

`manifest.json`：

```json
{
  "schema_version": 1,
  "name": "示例监控",
  "description": "检查目标状态是否就绪",
  "version": "1.0.0",
  "entry": "monitor",
  "runtime": "shell",
  "timeout_seconds": 30,
  "default_schedule": {
    "kind": "interval",
    "every_seconds": 300
  }
}
```

- `runtime` 支持 `shell` 或 `executable`：
  - `shell` 使用 `/bin/sh` 执行入口文件。
  - `executable` 直接执行入口文件（如 Python、Node、可执行二进制等），入口文件需自带 shebang 和可执行权限。
- `default_schedule` 可选，`kind` 支持 `interval` 或 `once`。

## 输入（stdin）

每次运行都会启动独立进程并传入以下 JSON：

```json
{
  "event_id": "事件 ID",
  "run_id": "本次运行 ID",
  "now": "2026-12-04T00:00:00Z",
  "previous_state": {},
  "config": {}
}
```

- `previous_state`：脚本上一次成功运行时返回的 `state`，适合保存游标、上次价格/库存等小型状态。
- `config`：用户在事件详情中填写的非敏感 JSON 配置。

## 输出（stdout）

```json
{
  "status": "matched",
  "summary": "库存达到目标",
  "state": { "stock": 3 },
  "data": { "url": "https://example.com/item" },
  "fingerprint": "stock:3"
}
```

`status` 只能是以下三个值之一：

- `matched`：达到目标状态。
- `not_matched`：本次检查正常完成，但目标状态尚未达到（不会触发匹配通知，仍保存运行记录与 `state`）。
- `error`：脚本发现业务错误。进程非零退出、超时或输出非法 JSON 也会统一归为错误。

应用根据事件配置决定匹配后停止还是继续，并负责 Telegram、Bark 通知、去重（`first_match` / `on_change` / `every_match`）、冷却时间与失败重试队列。脚本只需要返回事实。

## 环境变量与运行边界

- 应用会注入 `EVENT_MONITOR_EVENT_ID` 和 `EVENT_MONITOR_RUN_ID`。
- 网络代理：
  - 默认跟随 macOS 系统代理，并向脚本注入解析到的 `HTTP_PROXY`、`HTTPS_PROXY`、`ALL_PROXY`。
  - 切换为“自定义代理”时注入配置的 HTTP/SOCKS5 代理地址。
  - 切换为“关闭代理”时会移除上述代理环境变量。
  - 脚本是否读取代理环境变量由脚本自身决定。
- 超时后应用会终止整个子进程组，防止子进程残留。
- 同一事件不会重叠并发执行；全局并发数可在「设置」中配置。
- 配置的 Telegram Token、Bark Key 和代理密码会在写入运行日志和错误摘要前自动脱敏，导出事件包时也不会包含任何配置或密钥。

## 打包事件包

使用项目自带的打包工具 [scripts/pack-monitor.sh](../scripts/pack-monitor.sh) 校验 `manifest.json`、保留入口执行权限并打包成可直接导入 Event Monitor 的 `.zip`：

```bash
# 打包单个事件目录（默认输出到 monitors/dist/）
bun run pack:monitor monitors/my-monitor

# 先试运行校验脚本输出协议，再打包
./scripts/pack-monitor.sh --test examples/hello-monitor --out build/monitors

# 一键打包 monitors/ 下所有事件包
./scripts/pack-monitor.sh --all
```

