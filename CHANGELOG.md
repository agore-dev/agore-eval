# Changelog

本项目的全部显著变更记录于此。

格式遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循[语义化版本](https://semver.org/lang/zh-CN/)。

## [Unreleased]

### Added

- 四轴评测模型：`agent`、`model`、`skill`、`mcp` 按笛卡尔积展开，`Cell` 新增 `mcp` 字段与标签。
- 五种定义实体：`Evaluation`、`Benchmark`、`Agent`、`Model`、`MCP`。Skill 直接指向包含 `SKILL.md` 的目录，移除独立的 Provider 与 Skill 包装文件。
- `MCP` 定义：支持本地 stdio（`command` + `env`）与远端 HTTP（`url` + `headers`）Server，`lifecycle` 可选 `session` 或 `run`。
- `cli` Agent driver：以子进程运行外部命令行 Agent，支持单轮与多轮、命令与环境的逐轮模板渲染。
- 透明 LLM Proxy：接管 `cli` Agent 的 OpenAI、Anthropic 与 Google 请求，录制请求、响应、工具调用与 token 用量，检测 Skill 激活，并实时执行 `max_steps` 与 `max_usd` 熔断。
- LLM Proxy 的 `mock` 模型支持 OpenAI、Anthropic 与 Google 三种协议，并生成协议形状的流式 SSE。
- Model 轴的 `protocol: mock` 支持零 Key 评测：不运行 Agent 循环，按 `mock:` 脚本记录工具步骤并取最后一个 `final`。
- MCP 工具名归一化：`mcp__<server>__<tool>`、`<server>__<tool>` 与 `mcp.<server>.<tool>` 统一匹配 Gateway 的裸工具名，避免重复记录。
- 统一 MCP Gateway：托管 stdio 与 HTTP MCP Server，暴露本地标准 HTTP MCP 端点，跨轮次保活 stdio 进程，录制 `mcp:<server>/<tool>` 的调用与结果。
- `builtin` Agent 的 MCP 桥接：MCP 工具直接注册为内置 Agent 的可用工具。
- 六个核心 Scorer：`exact`、`regex`、`file`、`trajectory`、`llm_judge`、`command`。`file` 统一文件存在、包含、全等与正则检查。
- Scorer 自定义 `id`，`scorer.<id>` 可以作为一等指标出现在报告与 `ci gate` 中。
- `trajectory` 升级：参数默认子集匹配，支持 `$contains:`、`$regex:`、`forbidden` 与 MCP 工具名匹配。
- `command` 升级：接收 trajectory 与 usage，支持零 JSON 的退出码模式，非零退出判 fail 而不是框架 error。
- `llm_judge` 支持通过 `args.model` 或 `args.models` 选择 OpenAI、Anthropic、Google 协议模型。
- 指标：`pass@k`、`pass^k`、`error_rate` 与 `scorer.<id>`。
- 展示层统一为 100 分制：`mean_score` 与 Scorer 均值显示为 `0.0` 到 `100.0`，比率显示为百分数。JSON 与内部存储保持 `[0,1]`。
- `ci gate` 支持 `cell` 过滤、`pass@k`、`pass^k`、`scorer.<id>`，评分阈值同时接受 `[0,1]` 与 100 分制写法。
- `examples/mcp`：零 Key 的 stdio MCP 示例，跨两个轮次验证进程保活与状态保留。
- 文档站按四轴、双驱动、双网关、六个 Scorer 与 100 分制全面更新。

### Changed

- 执行路径由四个轴推导。`skill` 或 `mcp` 不是 `none` 时必须配置 Agent 轴，`builtin` Agent 必须有 model 轴。
- Model 的网关参数内联到 `kind: Model`，通过 `protocol`、`base_url`、`api_key_env` 与 `headers` 声明。私有网关不再需要独立 Provider 文件。
- Case 的 `setup` 由 runner 在 driver 前统一执行一次，覆盖 `builtin` 与 `cli`，并受 Case 超时约束。
- `driver.kind` 成为推荐字段，`builtin` 与 `cli` 是仅有的两种 Agent driver。
- Agent 的 `limits.timeout_s` 取代 `wall_clock_s`，`max_steps` 与 `max_usd` 在运行期生效。
- `inspect` 的矩阵摘要加入 `mcp` 维度。
- TUI 的维度列、过滤与 cell 详情加入 MCP。
- 报告与 CI 的评分展示改为 100 分制，聚合与 JSON 契约不变。
- TTY 下 `eval` 使用交互式 TUI。非 TTY 或 `--quiet` 时 stdout 保持静默，逐条进度与汇总以结构化日志写到 stderr。
- TTY 下 `report` 默认打开交互式报告屏。管道、`-o` 文件与 `html/json/junit` 格式保持非交互。
- `benchmark.lock.json` schema 为 `agore-eval.benchmark-lock/v1`，tinyMMLU 与 MathArena Apex 示例锁为 1.0.2 与 1.0.1。
- `report` 的 Markdown stdout 是摘要，`-o` 写出的文件是完整报告。
- 模型成本、token 与延迟统一进入 `usage`，报告与 TUI 使用同一份数据。

### Fixed

- 修复 TUI 列宽预算不足时渲染宽度超出容器、触发折行挤碎侧栏的问题。
- 运行存在错误时不再自动切换到 Failures。Failures 新增 REASON 列展示首个报错原因。
- case 详情的 Conversation 末尾以回答样式用红色展示完整错误信息与失败 Scorer 的判分理由。
- 窄终端隐藏右侧栏，避免 Logo 与信息面板挤压主内容。
- 修复暗色终端探测在 TUI 启动时阻塞读、吞掉首个按键的问题。Markdown 主题固定为 Tokyo Night，可由 `GLAMOUR_STYLE` 覆盖。
- 修复 eval 进度条不刷新、完成后残留状态栏、报告摘要被逐条详情淹没的问题。
- 修复 HTML 报告总计行与 CI 评论中的自定义 `scorer.<id>` 指标显示为 `-` 的问题。
- 修复 `scorer.<id>` 总计按未加权评测组合均值计算的问题，HTML、Markdown、CI 评论与 `ci gate` 统一按全部非 skipped 结果聚合。
- 修复 MCP 工具调用与结果未按当前轮次归属的问题。
- 修复 CLI 上报 `mcp__<server>__<tool>` 等命名空间工具名时，原始调用与 Gateway 记录重复导致 exact 轨迹失败的问题。
- 修复 `setup` 缺少超时、进程组清理与输出上限的问题，超时或失败时结果标记为 `error`。
- 修复 TUI Explorer 缺少 MCP 列与 MCP 过滤维度的问题。
- 修复 README 中 `./dx eval` 示例参数错误、无法直接执行的问题。

### Breaking

- 移除 `acp` Agent driver 与内置 Docker sandbox。外部 Agent 改由 `cli` driver 接入，隔离交给外部容器环境。
- 移除独立 `Provider` 定义与 `definitions.providers`。Model 直接声明网关字段，或按 `models.dev` 引用补全。
- 移除独立 Skill 包装文件。`definitions.skills` 直接指向目录。
- 移除 `max_usd`、`max_steps`、`max_latency` 三个 Scorer。预算与超时改用 `agent.limits` 与 CI 指标规则。
- 移除 `eval --replay-protocol`。回放只保留语义回放，协议层录制不再公开。
- 移除 `show` 与 `validate` 命令。文件查看改用系统工具或编辑器，配置校验改用 `inspect`。
- 项目更名为 **Agore Eval**，二进制改为 `agore-eval`，配置版本改为 `agore-eval/v2`，环境变量前缀改为 `AGORE_EVAL_`。Logo 缩写仍为 **AE**。
- 配置只支持 `agore-eval/v2`。v1 Suite 需改写为 Evaluation。
- run 目录格式未承诺向后兼容。升级后清空 `runs/` 重建即可。
