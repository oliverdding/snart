# Snart

A native, cross-platform selection assistant built with Go and [MyGo](https://github.com/egoist/mygo) — no WebView, no Electron.

[中文](#中文) · [English](#english)

## 中文

Snart 常驻系统托盘 / 菜单栏。在任意应用中选中文本，按下全局快捷键，就能在光标附近弹出原生动作面板：翻译、解释、润色、总结、浏览器搜索，或通过 HTTP Webhook、URL Scheme、本机命令把内容发送到其他系统。

### 功能

- **全局快捷键**：默认 `CmdOrCtrl+Alt+S`（macOS 显示为 `⌥⌘S`）；可修改，也可为单个技能绑定独立快捷键。
- **原生动作面板**：`↑↓` 选择、`Enter` 执行、`1-9` 快速执行、`Esc` 关闭；支持流式 Markdown 结果、复制、粘贴回原处、重试与停止。
- **技能（Skills）**：JSON 配置；内置翻译、解释、润色、总结、浏览器搜索。支持自定义提示词、模型/模型服务覆盖、输出方式（弹窗、粘贴回、仅剪贴板、静默）以及外发动作（Webhook、打开 URL、执行命令）。
- **模型服务**：OpenAI Chat Completions 兼容、OpenAI Responses、Anthropic Messages、Google Gemini，均支持 SSE 流式输出与思考内容识别。
- **本地设置与历史**：系统设置风格的侧边栏界面，支持中英文实时切换、代理、开机自启、配置导入导出（不包含 API Key）、本地历史记录与自动更新（需配置签名更新源）。

### 平台说明

- **macOS**：模拟复制/粘贴需要“辅助功能”权限，可在“设置 → 关于”中请求授权。关闭设置窗口后应用回到仅菜单栏模式。
- **Windows**：使用 `SendInput` 注入按键；目标窗口以管理员身份运行时自动降级为剪贴板模式。
- **Linux**：全局快捷键由 MyGo 处理（Wayland 通过 GlobalShortcuts Portal，X11 使用按键抓取）。X11 下可自动模拟复制/粘贴；Wayland 下通过 `wl-clipboard` 的 `wl-paste` 读取 Primary Selection，无法读取时降级为普通剪贴板。

### 配置位置

- 默认使用 MyGo 用户数据目录：`config.json`（权限 0600）与 `history.json`。macOS 为 `~/Library/Application Support/Snart`。
- 设置环境变量 `SNART_CONFIG_DIR` 可覆盖配置与历史目录。
- 首次启动会生成默认配置并打开设置窗口；填入 API Key、Base URL 和模型即可使用。

### 开发与构建

要求 Go 1.27+，MyGo 版本由 `go.mod` 中的工具版本固定。

```sh
go test ./...                  # 单元测试与原生 UI 交互测试
CGO_ENABLED=0 go test ./...
go tool mygo vet .             # MyGo 原生 UI 静态检查
go tool mygo dev               # 开发模式运行
go tool mygo build             # 打包当前平台（macOS 生成 .app 与 .dmg）
```

当前 macOS 产物位于 `build/darwin-arm64/Snart.app` 与 `build/darwin-arm64/snart-0.1.0-arm64.dmg`。跨平台编译示例：

```sh
GOOS=linux   GOARCH=amd64 CGO_ENABLED=0 go build -o snart-linux-amd64 .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o snart-windows-amd64.exe .
```

真实 LLM 测试使用 `.env` 中的 `LLM_API`、`API_KEY`、`LLM_MODEL`，并需设置 `SNART_LIVE_TEST=1`。请勿提交真实密钥。

### 安全与隐私

- API Key 仅保存在本机 `config.json`（0600）；导出配置不包含 API Key，导入时若导入文件的 Key 为空则保留本机已有 Key。
- 历史记录仅保存在本机；可调整保留数量或清空。
- 外发命令以当前用户权限执行；请只添加可信的技能与外发配置。

## English

Snart is a selection assistant that lives in your system tray / menu bar. Select text in any app and press the global shortcut to open a native action panel near the pointer — translate, explain, polish, summarize, search the web, or send text to other systems via HTTP webhook, URL scheme, or a local command.

### Features

- **Global shortcuts**: defaults to `CmdOrCtrl+Alt+S`; customizable, with optional dedicated shortcuts for individual skills.
- **Native action panel**: `↑↓` to choose, `Enter` to run, `1-9` for quick runs, `Esc` to close. Streaming Markdown results with copy, paste-back, retry, and stop.
- **Skills**: JSON-configured skills with built-in translate, explain, polish, summarize, and web search. Custom system/user prompts, provider and model overrides, output modes (popup, paste-back, clipboard only, silent), and delivery actions (webhook, open URL, run command).
- **Providers**: OpenAI Chat Completions compatible, OpenAI Responses, Anthropic Messages, and Google Gemini, all supporting SSE streaming and reasoning output.
- **Local settings and history**: System Settings-style sidebar UI, live Chinese/English switching, proxy modes, launch at login, config import/export (API keys excluded), local history, and auto-updates (requires a signed update feed).

### Platform notes

- **macOS**: Simulated copy/paste requires Accessibility permission, which can be requested from Settings → About. Closing Settings returns the app to menu-bar-only mode.
- **Windows**: Uses `SendInput`; falls back to clipboard mode when the target app runs elevated.
- **Linux**: Global shortcuts use MyGo (GlobalShortcuts Portal on Wayland, key grabs on X11). X11 supports simulated copy/paste; Wayland reads the Primary Selection through `wl-clipboard`'s `wl-paste`, falling back to the ordinary clipboard when unavailable.

### Configuration

- Config lives in MyGo's user data directory as `config.json` (mode 0600) and `history.json`. On macOS this is `~/Library/Application Support/Snart`.
- Set `SNART_CONFIG_DIR` to override the config and history directory.
- On first launch Snart creates a default config and opens Settings; fill in an API key, base URL, and model to get started.

### Development & build

Requires Go 1.27+; the MyGo tool version is pinned in `go.mod`.

```sh
go test ./...                  # unit and native UI interaction tests
CGO_ENABLED=0 go test ./...
go tool mygo vet .             # MyGo UI static checks
go tool mygo dev               # run in development mode
go tool mygo build             # package for the current platform (.app and .dmg on macOS)
```

Current macOS artifacts are in `build/darwin-arm64/Snart.app` and `build/darwin-arm64/snart-0.1.0-arm64.dmg`. Cross-compile examples:

```sh
GOOS=linux   GOARCH=amd64 CGO_ENABLED=0 go build -o snart-linux-amd64 .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o snart-windows-amd64.exe .
```

Live LLM tests read `LLM_API`, `API_KEY`, and `LLM_MODEL` from `.env` when `SNART_LIVE_TEST=1` is set. Never commit real keys.

### Security & privacy

- API keys stay in local `config.json` (0600). Exports omit API keys; imports keep an existing local key when the imported one is empty.
- History stays local; adjust its limit or clear it at any time.
- Delivery commands run with your user privileges; only add skills and delivery targets you trust.
