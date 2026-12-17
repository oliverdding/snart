# Changelog

本文档记录 Snart 的所有重要变更。

格式基于 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，
并且本项目遵循 [语义化版本](https://semver.org/lang/zh-CN/)。

## [Unreleased]

### Added

- 设置窗口新增原生侧边栏导航、隐藏内嵌标题栏与侧边栏 vibrancy 材质，并补充各分区的标题与说明。
- 浮动动作面板接入 `VibrancyPopover` 毛玻璃材质，新增阶段品牌图标、选中项强调色徽标与半透明卡片样式。
- 新增 `justfile`，提供格式化、静态检查、测试、真实 LLM 测试、开发运行、打包、跨平台编译与清理等常用命令。
- 新增 `CHANGELOG.md` 记录项目重要变更。
- 模型服务新增 Thinking、最大输出 Token 与温度设置，技能可单独覆盖 Thinking 开关（翻译技能默认关闭）。
- Linux Wayland 下通过 `wl-clipboard` 的 `wl-paste` 读取 Primary Selection，读取失败时降级为普通剪贴板。

### Changed

- **破坏性变更**：Go 模块路径由 `snart` 改为 `github.com/oliverdding/snart`，应用标识由 `com.snart.app` 改为 `snart.oliverdding.github`。
- 设置窗口由顶部标签页重构为系统设置风格的侧边栏布局；右侧内容区保持不透明以维持控件对比度，通用设置布局更紧凑。
- 服务商的“默认”标记移至编辑区标题旁，避免操作栏换行拥挤。
- 设置表单改用 MyGo 原生 `Form`、`Field`、`Fieldset` 控件，服务商与技能列表改用 `List` 控件。
- 设置界面按功能拆分为独立文件，并统一维护侧边栏与面板的线性图标，便于后续扩展。
- `README.md` 重写为中英双语精简版本，补充平台差异、配置位置、构建测试与隐私说明。
- 启动时在获取单实例锁前设置应用名，并统一配置目录解析；抽取配置生效与交付项重置逻辑，精简面板边界计算与重复状态更新。
- 更新中英文 README 与设置提示，说明 Wayland 下 Primary Selection 的读取方式及对 `wl-clipboard` 的依赖。

### Removed

- 移除设置窗口原有的顶部 `ui.Tabs` 标签页布局。
- 移除未使用的状态字段、辅助函数与样式定义。

