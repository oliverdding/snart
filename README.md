# Snart

Snart 是一个用 Go 和 [MyGo](https://github.com/egoist/mygo)（`github.com/egoist/mygo/cmd/mygo@v1.0.0-beta.13`，原生 UI）实现的跨平台桌面划词处理助手：在任意应用中选中文本，按全局快捷键，在光标附近弹出动作面板；可以对选中文本翻译、解释、润色、总结，也可以把文本通过 HTTP Webhook、URL Scheme 或本机命令发送到第三方系统/本机应用。

支持 macOS、Windows、Linux（Wayland 与 X11）桌面端。全部全局快捷键统一由 MyGo 内置的 `GlobalShortcut` 注册：Linux 下 MyGo 在 Wayland 使用 XDG GlobalShortcuts Portal，在 X11 使用 X11 按键抓取（XGrabKey）；macOS 使用 Carbon 热键，Windows 使用 `RegisterHotKey`。划词/粘贴的按键模拟在 macOS 使用 CoreGraphics、Windows 使用 `SendInput`、Linux X11 使用 XTest，Linux Wayland 无 MyGo 注入 API，自动降级为剪贴板模式。运行时驻留系统托盘（菜单栏），设置、动作面板和结果弹窗都是 MyGo 原生 UI（纯 Go，不使用 WebView / Bun）。

## 功能

- **全局快捷键划词**：默认 `CmdOrCtrl+Alt+S`（macOS 显示为 `⌥⌘S`，Windows/Linux 为 `Ctrl+Alt+S`），可在设置中录制修改；统一通过 MyGo `GlobalShortcut.RegisterWith` 注册，Linux Wayland 自动走 GlobalShortcuts Portal，X11 走按键抓取。
- **动作面板**：主快捷键读取当前选中文本后，在鼠标指针附近弹出面板；`↑↓` 选择、`Enter` 执行、数字键 `1-9` 直接执行对应技能、`Esc` 关闭；输出方式为“粘贴回”的技能也可绑定**独立快捷键**直接执行。
- **主快捷键开关面板**：面板（动作/结果/提示）显示时，再按一次主快捷键会取消当前处理并收起面板。
- **结果展示**：结果面板流式渲染 Markdown，可复制、粘贴回原处、重试/停止生成、关闭；推理模型的思考阶段会显示“思考中…”。
- **输出方式**：`popup` 弹窗显示、`paste` 自动粘贴替换原选区（可关，可粘贴后恢复原剪贴板）、`clipboard` 仅复制到剪贴板、`none` 静默执行（直接外发的技能配合使用）。
- **可扩展技能（Skills）**：JSON 配置化；内置翻译、解释、润色、总结、浏览器搜索；可新建任意技能，自定义提示词模板、模型覆盖、输出方式和可选外发动作。
- **外发动作（Delivery）**：HTTP Webhook（自定义方法/请求头/请求体模板）、打开 URL / 本机 URL Scheme、执行本机命令（直接执行或经 Shell，支持参数模板和环境变量）。
- **LLM 协议**：OpenAI Chat Completions 兼容（覆盖 OpenAI、DeepSeek、通义千问、Kimi、智谱、SiliconFlow、OpenRouter、Ollama、LM Studio 等）、OpenAI Responses API、Anthropic Messages、Google Gemini；均支持 SSE 流式输出和思考内容识别。
- **模型服务管理**：设置中增删改、设为默认、测试连接；每个技能可覆盖模型服务与模型名。
- **历史记录**：本地保存最近的处理历史（默认 100 条，可展开查看全文），可复制结果、单条删除、清空；仅保留在本地。
- **设置界面**：通用 / 模型服务 / 技能 / 历史 / 关于 五个标签页。
- **其他**：开机自启、网络代理（跟随系统环境变量 / 不使用 / 自定义 HTTP/HTTPS/SOCKS5）、中英双语界面实时切换、配置导入导出（导出不含 API Key，导入时同 ID 服务保留本机已有 Key）、macOS 辅助功能权限检查/请求/系统设置引导。
- **自动更新**：接入 MyGo 官方 `plugins/updater`（发布签名更新后可用，见下文“自动更新”）。

## 目录结构

```
main.go                    应用入口、托盘图标/菜单、窗口生命周期、快捷键注册
app.go                     App 状态与信号（models）、默认服务接线、配置/历史加载
controller.go              划词捕获 → 动作面板 → 技能执行（LLM 流式、外发、粘贴回、历史）
panel_view.go              原生 UI：悬浮动作/结果/提示面板
settings_view.go           原生 UI：设置窗口（通用/模型服务/技能/历史/关于）
settings_actions.go        设置页交互逻辑、配置提交、快捷键注册与回滚、导入导出
shortcuts_actions.go       快捷键录制器回调
shortcuts_backend.go       全局快捷键批量注册后端（MyGo GlobalShortcut.RegisterWith，含失败回滚）
permission_*.go            macOS 辅助功能权限（permissionflow 插件）与其它平台桩
updates.go                 更新检查入口（MyGo updater 插件）
resources/icon.png         应用图标
internal/
  config/                  配置结构、默认值/内置技能、校验、原子读写、导入导出
  i18n/                    中英双语文案
  llm/                     四种 LLM 协议的流式客户端、代理 HTTP Client
  skills/                  提示词与模板渲染、Webhook/URL/命令外发
  selection/               模拟复制划词、剪贴板降级、模拟粘贴
                            - macOS: CoreGraphics (purego)；Windows: SendInput
                            - Linux X11: XTest (purego libX11/libXtst)；Linux Wayland: 自动降级剪贴板
  history/                 历史记录存储
```

## 开发与构建

要求 Go 1.27+（项目使用 `go.mod` 中固定的 MyGo CLI 工具，无需额外安装）：

```sh
go test ./...              # 单元测试 + 原生 UI 交互测试
go tool mygo vet .         # MyGo 原生 UI 静态检查
go tool mygo dev           # 开发模式运行
go tool mygo build         # 打包当前平台应用（macOS 产出 .app 与 .dmg）
```

已构建的 macOS 产物位于 `build/darwin-arm64/Snart.app` 和 `build/darwin-arm64/snart-0.1.0-arm64.dmg`。

三端（桌面）编译检查：

```sh
GOOS=linux   GOARCH=amd64 CGO_ENABLED=0 go build -o snart-linux-amd64 .
GOOS=linux   GOARCH=arm64 CGO_ENABLED=0 go build -o snart-linux-arm64 .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o snart-windows-amd64.exe .
GOOS=windows GOARCH=arm64 CGO_ENABLED=0 go build -o snart-windows-arm64.exe .
```

需要安装包/签名时使用 `go tool mygo build -platform darwin/universal,windows/amd64,windows/arm64,linux/amd64,linux/arm64`（签名、公证、安装包等平台步骤见 MyGo 文档）。

### 配置位置

- Windows / Linux / macOS 均使用 MyGo 的 `PathUserData`：`config.json`（权限 0600）、`history.json` 位于该目录（macOS 通常为 `~/Library/Application Support/Snart`）。
- 开发或便携运行可用环境变量 `SNART_CONFIG_DIR=/some/dir` 覆盖配置与历史目录。
- 首次启动会生成默认配置：一个 OpenAI 兼容服务占位（Base URL `https://api.openai.com/v1`，模型 `gpt-4o-mini`，API Key 为空）与内置技能，并自动打开设置窗口。填入 API Key/Base URL/模型后即可使用。

## 使用说明

1. 启动 Snart 后驻留托盘；首次启动会打开设置。
2. 在“模型服务”填写服务的协议格式、Base URL、API Key 和模型（也可测试连接）。
3. 在任意应用选中文本，按 `CmdOrCtrl+Alt+S`，动作面板弹出：选择“翻译 / 解释 / 润色 / 总结 / …”。
4. 结果面板中可“复制”“粘贴”“重试”“关闭”；“润色”默认在完成后自动隐藏面板并把结果粘贴回原选区（可在“通用”关闭“自动粘贴替换原选区”，关闭后降级为复制到剪贴板）。
5. 托盘菜单：划词处理、设置…、开机自启、检查更新…、退出。
6. 在“技能”中可给技能录制独立快捷键（例如给“润色”绑定快捷键后按下即捕获并处理，无需先打开动作面板）。

### 划词与粘贴回的实现与权限

- **获取选区**：写入探测标记到剪贴板 → 模拟 `Cmd+C`（macOS）/ `Ctrl+C`（Windows/Linux）→ 轮询剪贴板读取新文本 → 恢复原剪贴板。失败或超时且开启了“模拟复制失败时读取剪贴板”时，读取当前剪贴板文本作为选中文本（面板会标注“来自剪贴板”）；关闭该开关则提示没有选中文本。
- **粘贴回**：结果写入剪贴板 → 隐藏面板等待焦点回到原应用 → 模拟 `Cmd+V` / `Ctrl+V` → 如开启“粘贴后恢复原剪贴板”则稍后恢复原剪贴板。自动粘贴不可用时保留结果在剪贴板，并重新显示结果面板提示手动粘贴。
- **macOS 激活策略与菜单栏**：应用平时是 `Accessory`（仅托盘、无 Dock 图标、无自身全局菜单栏；划词/结果面板不会抢走当前前台应用的菜单栏）。打开设置窗口时切换为 `Regular`：出现 Dock 图标与左上角 Snart 自己的全局菜单（默认包含 Snart/Edit/Window 等）；关闭设置后恢复 `Accessory` 并回到仅托盘驻留。若安装 Thaw、Ice、Bartender 等菜单栏管理工具，新出现的托盘图标可能被移入其“隐藏 / Always Hidden”分区（托盘项本身已创建且可见），请在工具的菜单栏布局中把 Snart 移到可见分区。
- **macOS**：模拟按键需要辅助功能权限。请在“设置 → 关于 → 辅助功能权限”点击“请求授权”或“打开系统设置”，在“隐私与安全性 → 辅助功能”中允许 Snart。未授权时按上述降级逻辑运行。使用 `go tool mygo dev` / `go run` 运行时，系统授权对象是开发构建/终端，正式使用请授权 `Snart.app`。
- **Windows**：使用 `SendInput` 注入按键。目标窗口以管理员身份运行时（UIPI），普通权限的 Snart 无法向其注入按键，会自动降级为剪贴板并提示。
- **Linux（Wayland 与 X11）**：
  - 全局快捷键：完全使用 MyGo 内置 `GlobalShortcut`（`GlobalShortcut.RegisterWith`，带稳定 `ID`、`Description`、`OnKeys` 回调）。Wayland 下 MyGo 通过 `org.freedesktop.portal.GlobalShortcuts` 创建并绑定会话（优先检测 XWayland + 门户可用性），桌面首次会弹出确认/绑定窗口，用户可确认、拒绝或改键，之后桌面按确认的绑定触发；需要应用已安装并带对应 `.desktop`（MyGo 的 deb/rpm/PKGbuild 或 `install.sh` 会安装 `snart.desktop`），GNOME / KDE 支持较完整，部分 wlroots 合成器暴露门户但可能需在合成器配置中另行绑定。X11 下 MyGo 使用 `XGrabKey` 抓取全局快捷键。若桌面拒绝绑定，MyGo 的 `OnKeys` 会收到空键并在日志中记录。
  - 划词/粘贴：X11 下通过运行时加载 `libX11.so.6` / `libXtst.so.6` 使用 XTest 注入 `Ctrl+C` / `Ctrl+V` 并恢复剪贴板；Wayland 下 MyGo 没有键盘注入 API，因此自动模拟不可用，捕获/粘贴自动降级为剪贴板模式（先在原应用手动复制文本，再按快捷键并启用“模拟复制失败时读取剪贴板”；或关闭“自动粘贴”只把结果复制到剪贴板供手动粘贴）。
### LLM 协议与 Base URL

支持的 `protocol`：

| 协议 | 默认 Base URL（留空时） | 请求路径 | 认证 |
| --- | --- | --- | --- |
| `openai-chat` | `https://api.openai.com/v1` | `{base}/chat/completions` | `Authorization: Bearer <key>` |
| `openai-responses` | `https://api.openai.com/v1` | `{base}/responses` | `Authorization: Bearer <key>` |
| `anthropic` | `https://api.anthropic.com/v1` | `{base}/messages` | `x-api-key: <key>` + `anthropic-version: 2023-06-01` |
| `gemini` | `https://generativelanguage.googleapis.com/v1beta` | `{base}/models/{model}:streamGenerateContent?alt=sse` | `x-goog-api-key: <key>` |

- 已有 Base URL 可包含版本路径或完整端点（如 `https://tokenlink.woa.com/openapi/v1` 会请求 `/chat/completions`；`.../v1/chat/completions` 则原样使用）。服务端点只填到域名时自动补 `/v1`（Gemini 补 `/v1beta`）。
- 流式请求发送 `stream: true`，解析 SSE；若服务端忽略流式参数返回普通 JSON，也会正确解析。
- OpenAI Chat 兼容层会识别 `delta.content`（回答）、`delta.reasoning_content` / `delta.reasoning`（思考中，不计入结果）；Responses / Anthropic / Gemini 同理识别各自的思考增量。
- 兼容性说明：HTTP Transport 限制为经典 ECDHE 曲线（不发送 Go 默认的 ML-KEM 后量子密钥共享），避免部分企业网关/旧中间盒因 ClientHello 过大而返回明文错误（`server gave HTTP response to HTTPS client`）。
- “测试连接”发送一条最短请求，收到任意回答/思考增量或正常结束即视为成功。

### 代理

“设置 → 通用 → 网络代理”支持三种模式：

- `system`：跟随环境变量 `HTTP_PROXY` / `HTTPS_PROXY` / `NO_PROXY`。
- `none`：不使用代理。
- `custom`：`http://`、`https://` 或 `socks5://`（可带用户名密码）URL；代理配置对 LLM 请求与 Webhook 外发生效。

## 技能（Skills）配置说明

技能保存在 `config.json` 的 `skills` 数组中，可在“设置 → 技能”中编辑并保存。字段：

| 字段 | 说明 |
| --- | --- |
| `id` / `name` / `description` | 标识（不可重复，`main` 保留）/ 显示名 / 简介 |
| `enabled` | 是否启用（禁用后不在动作面板出现，也不注册独立快捷键） |
| `kind` | `llm` 调用模型处理；`direct` 直接外发（不调用模型，必须配置 `delivery`） |
| `systemPrompt` | 系统提示词，可使用模板变量 |
| `prompt` | 用户提示词模板；留空等价于 `{{text}}` |
| `provider` / `model` | 可选：覆盖默认模型服务 ID / 模型名 |
| `output` | `popup` 结果弹窗、`paste` 自动粘贴回原选区、`clipboard` 复制到剪贴板、`none` 静默执行 |
| `shortcut` | 可选独立全局快捷键（如 `CmdOrCtrl+Alt+P`） |
| `delivery` | 可选外发动作，见下文 |

模板变量（`systemPrompt`、`prompt`、`delivery` 的 URL/Headers/Body/Command/Args 均可用）：

| 变量 | 值 |
| --- | --- |
| `{{text}}` | 选中的原文 |
| `{{result}}` | 模型输出结果（`direct` 技能为空） |
| `{{skill}}` | 技能显示名 |
| `{{textJSON}}` / `{{resultJSON}}` | JSON 字符串内容转义（不含两侧引号，可安全放进 JSON 双引号中） |
| `{{textURL}}` / `{{resultURL}}` | URL 查询参数编码 |

未知占位符保持原样。URL 模板使用 `{{textURL}}` 编码，例如内置“浏览器搜索”：`https://www.bing.com/search?q={{textURL}}`。

### 外发动作（delivery）

```json
{
  "type": "webhook",
  "method": "POST",
  "url": "https://example.com/hook/{{skill}}",
  "headers": { "Authorization": "Bearer xxx", "X-Skill": "{{skill}}" },
  "body": "{\"text\":\"{{textJSON}}\",\"result\":\"{{resultJSON}}\"}"
}
```

- `webhook`：`method` 默认 `POST`（支持 GET/POST/PUT/PATCH/DELETE/HEAD）；`url` 必须为 http(s)；未指定 `Content-Type` 且带请求体时默认 `application/json`；非 2xx 响应会显示状态码与响应片段。
- `open-url`：打开 `url`（支持 `http(s)` 和本机应用自定义 Scheme，例如 `snart-note://new?title={{textURL}}`）。
- `command`：`command` 为可执行文件，`args` 为参数数组（逐项模板渲染）；设置 `shell: true` 时 `command` 作为 Shell 命令行经 `sh -c`（Windows 为 `cmd /C`）执行，`args` 拼接在命令行末尾。子进程环境变量额外提供 `SNART_TEXT`、`SNART_RESULT`、`SNART_SKILL`。命令默认超时 30 秒；Windows 下以无窗口方式启动。命令以当前用户权限运行，请只配置可信技能。

示例（可直接写入 `config.json` 的 `skills`）：

```json
{
  "id": "feishu-hook",
  "name": "发送到机器人",
  "description": "把内容 POST 到群机器人 Webhook",
  "enabled": true,
  "kind": "direct",
  "output": "popup",
  "delivery": {
    "type": "webhook",
    "url": "https://open.feishu.cn/open-apis/bot/v2/hook/xxxx",
    "body": "{\"msg_type\":\"text\",\"content\":{\"text\":\"{{textJSON}}\"}}"
  }
}
```

```json
{
  "id": "mac-say",
  "name": "朗读",
  "description": "用系统语音朗读选中文本",
  "enabled": true,
  "kind": "direct",
  "output": "none",
  "delivery": {
    "type": "command",
    "command": "say",
    "args": ["{{text}}"]
  }
}
```

内置技能在“设置 → 技能”中点击“恢复内置技能”可重置（自定义技能保留）。

## 历史记录

- 默认保留最近 100 条（`historyLimit`，最大 1000），保存于配置目录的 `history.json`（原子写、0600 权限）。
- 每条包含时间、技能、模型服务/模型、输入、结果、外发详情、错误信息；取消的流式请求不记录。
- 设置“历史”页可展开查看完整内容、复制结果、单条删除、清空历史（删除/清空需要二次点击确认）。

## 配置导入导出

“设置 → 关于”提供“导出配置”“导入配置”：

- 导出为 JSON，**不包含任何 API Key**（`apiKey` 置空）。
- 导入会完整校验并应用配置；同 `id` 的模型服务在导入文件里 `apiKey` 为空时保留本机已有 Key。非法配置会报错并保持原配置不变。
- 快捷键冲突、无效快捷键、原生快捷键注册被其它应用占用时会回滚到原配置与原快捷键注册状态。

## 自动更新

已接入 MyGo 官方 updater 插件：

- 启动时注册 `updater.New(updater.Options{Language: 配置语言, OfferRelaunch: true})`，有更新源时后台按插件默认周期检查，发现新版本会显示更新窗口（发布说明、安装更新、稍后提醒、跳过此版本、自动安装选项）。
- “设置 → 关于 → 检查更新”和托盘菜单“检查更新…”会打开更新窗口。
- **发布前配置**（当前仓库未包含发布密钥/更新源，未配置时检查更新会由插件提示无法更新）：
  1. `go tool mygo keygen` 生成签名密钥（私钥妥善保管在 CI Secrets）。
  2. 在 `mygo.json` 的 `updates` 中配置 `publicKey` 与 `github` 或 `url`。
  3. 构建时设置 `MYGO_UPDATER_PRIVATE_KEY` 或 `updates.privateKey`，发布带签名的 release 与更新清单。
  4. 详见 MyGo 文档 `docs/updates.md` 与 `docs/plugins/updater.md`。

## 测试

```sh
go test ./...
CGO_ENABLED=0 go test ./...
go tool mygo vet .
```

覆盖内容：

- `internal/config`：默认/内置技能校验、各类非法配置、归一化、损坏文件备份恢复、0600 权限、导入导出与 Key 保留、深拷贝。
- `internal/llm`：四种协议的真实请求形状（路径/请求头/请求体）、SSE 流式增量、思考增量、非流式 JSON 回退、HTTP/流内错误、取消、端点拼接、代理客户端（含 SOCKS5）、环境代理绕过。
- `internal/skills`：模板变量与 JSON/URL 转义、提示词构建、Webhook（成功/失败/GET 无请求体/请求头与模板）、打开 URL、命令执行（直接/Shell/参数/环境变量/失败/超时）。
- `internal/selection`：模拟复制与剪贴板恢复、超时/权限/不可用降级、上下文取消、粘贴与恢复剪贴板、粘贴失败保留结果。
- `internal/history`：上限裁剪、顺序、持久化、删除/清空、损坏备份。
- 根包快捷键层：基于 MyGo `GlobalShortcut` 的批量注册后端在集合不变时不重复注册、原生注册被占用时回滚旧集合；应用配置提交/录制器在快捷键被占用时回滚配置与输入框并恢复旧快捷键。
- 根包：主快捷键捕获、剪贴板降级、无选区/无权限提示、面板动作执行、流式 LLM 与历史、自动粘贴/关闭自动粘贴/粘贴失败降级、手动复制粘贴、重试、LLM 错误、缺少模型服务、Webhook/打开链接/直接外发失败、独立快捷键、快捷键冲突回滚、录制器暂停/恢复、更新快捷键、历史操作、通用设置、权限请求、导入导出、取消生成（异步队列路径）、原生 UI Tester 的交互测试（面板动作/键盘导航/提示与错误视图；设置五个标签页、开关持久化、语言切换、新建/删除模型服务、新建/编辑技能、历史展开复制、关于页权限与检查更新）。

真实 API 验证（使用 `.env`，不要提交密钥）：

```sh
set -a && . ./.env && set +a
SNART_LIVE_TEST=1 go test ./internal/llm -run TestLive -v
SNART_LIVE_TEST=1 go test . -run TestLive -v
```

其中 `.env` 需要 `LLM_API`（OpenAI Chat 兼容 Base URL，如 `https://tokenlink.woa.com/openapi/v1`）、`API_KEY`、`LLM_MODEL`。未设置 `SNART_LIVE_TEST=1` 时真实 API 测试自动跳过。

### 验证范围与限制

- 当前环境为 macOS arm64：已完成 macOS 真机启动冒烟（进程存活、配置生成、托盘/快捷键初始化无报错、退出干净）、macOS `.app`/`.dmg` 打包，以及针对真实 OpenAI 兼容接口（`.env` 中 `hy4` 模型）的 LLM 与完整应用流程验证（成功流式输出中文译文并记录历史）。
- Windows 与 Linux 已通过 `CGO_ENABLED=0` 交叉编译（amd64/arm64，Linux 下 MyGo 自带 Wayland 门户/X11 抓键实现与 XTest 平台代码）与平台逻辑单元测试，但当前 macOS 环境未在真实 Windows/Linux（Wayland 与 X11）桌面上运行 GUI 做端到端验证；不同 Wayland 合成器的 GlobalShortcuts 门户支持与确认流程差异请以目标机器实测为准。
- Linux 同时支持 Wayland 与 X11：X11 可自动模拟复制/粘贴；Wayland 下 MyGo 未提供键盘注入 API，自动模拟按设计降级为剪贴板模式，全局快捷键仍经 MyGo 的 GlobalShortcuts Portal 正常工作。
- 已移除 go-wlportal 及 godbus 依赖，Linux 全局快捷键完全由 MyGo 内置实现。
- 未做 Windows 代码签名与 macOS 公证（本机构建为 ad-hoc 签名）；对外分发前请按 MyGo 分发文档配置签名/公证。

## 安全与隐私

- API Key 与配置保存在仅当前用户可读写的 `config.json`（0600）；不会发送到除你配置的模型服务端点之外的地址（除非技能配置了 Webhook/URL/命令）。
- 历史记录只保存在本地 `history.json`；可将 `historyLimit` 调小或使用“清空历史”。
- 外发命令以当前用户权限执行；`open-url` 允许本机自定义 Scheme 是为了集成第三方便捷入口，请只添加可信技能。
- `.env` 已加入 `.gitignore`，请勿提交真实 API Key。