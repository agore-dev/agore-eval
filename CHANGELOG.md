# Changelog

本项目的全部显著变更记录于此。

格式遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循[语义化版本](https://semver.org/lang/zh-CN/)。

## [Unreleased]

### Added

- 文档站完成一轮全面审校：事实逐项对照源码修正（Docker sandbox 声明、scorer dimension 清单、mock 模型字段、benchmark lock 覆盖范围等），结构上消除与 CLI 参考重复的内容并统一模板上下文清单的单一出处，同时对全部页面做中文语言润色。
- v2 `Evaluation` 配置：`apiVersion: agore-eval/v2` + `kind: Evaluation`；`base` 固定轴、`matrix` 变量轴按笛卡尔积展开，轴只有 `agent`、`model`、`skill`。
- 可复用定义：`Provider`、`Agent`、`Model`、`Skill`、`Benchmark`；Model/Provider 可直接引用 `models.dev:provider/model` 或 `models.dev:provider`。
- 执行路径由轴决定：有 `agent` 由 Agent 执行，否则由 Model 执行；`skill` 非 `none` 时必须配置 Agent。
- Benchmark 统一为 `data + cases + scorers + metrics`，支持本地 JSONL 与 HuggingFace 数据源，`{{ .Row }}` / `{{ .RowIndex }}` 展开 cases。
- Model driver 支持 OpenAI（含兼容端点）、Anthropic Messages、Google Generative Language 三种协议。
- 内置 Agent driver `builtin`：Agent 循环、workspace 文件工具、Skill、`tools: [none]` 与模型适配；模型侧使用 ADK Go 的 Gemini/OpenAI/Anthropic 包。
- `protocol: mock` 脚本化模型：按 step 返回 tool call 或 final，用于零 Key 脚手架与框架自测。
- 外部 Agent 通过 ACP（Agent Client Protocol）stdio 会话执行：多轮 prompt、流式消息、工具调用、权限请求、workspace 文件回调、`auth_method`、`session/load`。
- Docker 作为 `sandbox: docker` 运行 ACP Agent：默认 `network: none`，workspace 挂载到 `/work`，镜像与命令由 Agent 配置。
- 多轮 case：`cases[].turns`；单轮 `input` 继续可用。
- `ref: trajectory`：按 `exact` / `in_order` / `any_order` 匹配 `case.trajectory` 与实际工具调用，支持 `ignore_args`、按轮次评分与 `threshold`。
- 新增 `result.answer`：原始响应保留在 `final`，抽取结果单独存储并供 scorer 使用。
- Benchmark `prompt` 与 `answer` 契约；`choice` 答案抽取与 `letter` 模板函数。
- 内置 scorer：`exact`、`contains`、`regex`、`file_exists`、`file_contains`、`file_equals`、`command`、`trajectory`、`max_usd`、`max_steps`、`max_latency`、`llm_judge`。
- `benchmark.lock.json` 与 `benchmark sync`：固定数据集 revision、上游评分器与本地 grader，支持离线检查、版本校验和封存。
- 每个 `Case × Cell × Trial` 写入独立 session：`sessions/<id>/` 包含 `manifest.json`、`session.jsonl`、payload CAS、workspace tree/blob。
- session 同时记录 ACP 原始 JSON-RPC 与语义事实（message / model / tool / usage / workspace / error），两者共享同一日志与 payload CAS。
- `Session.StateAt(seq)`：按序列号重建对话、工具调用与 workspace 树，用于时间旅行。
- `eval --replay <run>`：使用已有 run 的 session 重新评分，不执行 Agent，并从最近 workspace snapshot 恢复工作区。
- `eval --replay-protocol`：重放录制的 ACP 协议，而不是语义结果。
- 运行产物：`run.json`、`results.jsonl`、`cases.json`、`sessions/`、`summary.json`、`report.md`。
- `cases.json` 落盘实际执行的 case 定义（turns / expected / trajectory / tags），报告详情不再依赖原始 Benchmark 文件。
- `report` 支持 Markdown、HTML、JSON、JUnit；Markdown 完整报告包含 Overview、Summary、Scorers、Case Matrix、Failures 与逐条 Details（Input/Final/Scores/Rationale/Session/Trajectory/Artifacts）。
- 统一交互式 TUI：eval 与 report 共用三栏 crush 布局（顶部 Tabs、左侧主内容、右侧 Logo 与信息面板）。
- 报告屏：Overview（属性、每 cell 条形图、得分趋势）、Explorer（全部结果、维度过滤）、Failures（失败/错误/跳过）。
- 全屏 case 详情页：Conversation（多轮对话）、Trajectory（期望 vs 实际工具步骤）、Scores（逐判分明细）、Logs（分组 session records）、Files（workspace 快照树与产物）。
- 全屏 cell 详情页：Summary、Scorers、Results。
- TUI 支持 `/` 过滤、`s` 排序、`enter` 下钻、`esc` 返回、`e` 导出，底栏键位随当前页面动态显示。
- CLI：`init`、`eval`、`inspect`、`report`、`ci gate`、`ci comment`、`benchmark sync`、`models show`、`models refresh`、`version`。
- `inspect` 不执行评测即可输出环境与校验结果，支持 text / JSON / Markdown / SARIF；`--strict` 把警告视为失败，`--offline` 只读缓存。
- `ci` 命令：`ci gate` 读取 gate policy 并更新 Check Run，`ci comment` 创建或更新 PR 评论；自动识别 GitHub Actions 与其它 CI 环境。
- `init` 一键生成可运行的初始 Evaluation（内置 Agent + `mock` 模型 + 一次 `list_dir` 工具调用），无需 API Key。
- 示例：`tiny-mmlu`、`matharena-apex`、`data`、`model`、`skill`、`trajectory`、`workspace`。
- 用户与贡献者文档站（Fumadocs，中文默认），按 Diátaxis 四象限组织；README 提供 VHS 演示。
- 文档站统一使用 Fumadocs 组件：带语言图标的代码块、Files 文件树、Steps 步骤与 ImageZoom TUI 截图。
- 工程入口 `./dx` 与 `mise` 工具链：`check`、`docs-build`、`release-check`、`demo`；CI、goreleaser、OpenSSF scorecard 与依赖更新配置。

### Changed

- TTY 下 `eval` 使用交互式 TUI；非 TTY 或 `--quiet` 时 stdout 保持静默，逐条进度与汇总以结构化日志写到 stderr。
- TTY 下 `report` 默认打开交互式报告屏；管道、`-o` 文件与 `html/json/junit` 格式保持非交互。
- `driver.protocol` 成为推荐字段，`driver.type` 继续作为别名。
- Docker 从 driver 降级为 `sandbox`，只适用于 ACP。
- `results.jsonl` 只保存结果摘要；完整会话、工具调用与 workspace 事实在 `sessions/`。
- 报告与 TUI 从 session records 读取 Turns、Trajectory 与 workspace，不再依赖 `results.jsonl` 中的事件流。
- `benchmark.lock.json` schema 改为 `agore-eval.benchmark-lock/v1`；tinyMMLU 与 MathArena Apex 示例锁已重新封存（1.0.2 / 1.0.1）。
- `report` 的 Markdown stdout 是摘要，`-o` 写出的文件是完整报告；两个视图分工固定。
- 模型成本、token 与延迟统一进入 `usage`，报告和 TUI 使用同一份数据。

### Fixed

- 修复 TUI 列宽预算不足时渲染宽度超出容器、触发折行挤碎侧栏的问题。
- 运行存在错误时不再自动切换到 Failures；Failures 新增 REASON 列展示首个报错原因，列数少的表格按容器宽度铺满。
- case 详情的 Conversation 末尾以回答样式（同款缩进）用红色展示完整错误信息与失败 scorer 的判分理由。
- 窄终端隐藏右侧栏，避免 Logo 与信息面板挤压主内容。
- 修复暗色终端探测（termenv）在 TUI 启动时阻塞读、吞掉首个按键的问题；Markdown 主题固定为 Tokyo Night，可由 `GLAMOUR_STYLE` 覆盖。
- 修复 eval 进度条不刷新、完成后残留状态栏、报告摘要被逐条详情淹没的问题。

### Breaking

- 移除 `show` 与 `validate` 命令：文件查看改用系统工具或编辑器，配置校验改用 `inspect`。
- 项目更名为 **Agore Eval**，二进制改为 `agore-eval`，配置版本改为 `agore-eval/v2`，环境变量前缀改为 `AGORE_EVAL_`；Logo 缩写仍为 **AE**。
- 配置只支持 `agore-eval/v2`；v1 Suite 需改写为 Evaluation。
- 外部 Agent 只支持 `acp`；`cli`、`http`、`docker` driver 不再提供。
- `builtin` 是内部参考实现，不作为外部协议。
- run 目录格式未承诺向后兼容；升级后清空 `runs/` 重建即可。
