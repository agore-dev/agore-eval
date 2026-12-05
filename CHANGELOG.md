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
- case 统一使用 `cases[].turns`；单轮就是只有一个 turn。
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
- CLI：`init`、`show`、`eval`、`validate`、`report`、`models show`、`models refresh`、`version`。
- `init` 一键生成可运行的初始 Evaluation（内置 Agent + `mock` 模型 + 一次 `list_dir` 工具调用），无需 API Key。
- 示例：`tiny-mmlu`、`matharena-apex`、`data`、`model`、`skill`、`trajectory`、`workspace`。
- 用户与贡献者文档站（Fumadocs，中文默认），按 Diátaxis 四象限组织；README 提供 VHS 演示。
- 文档站统一使用 Fumadocs 组件：带语言图标的代码块、Files 文件树、Steps 步骤与 ImageZoom TUI 截图。
- 工程入口 `./dx` 与 `mise` 工具链：`check`、`docs-build`、`release-check`、`demo`；CI、goreleaser、OpenSSF scorecard 与依赖更新配置。
- 用户文档操作指南重组为「评测对象 / 编写 Benchmark / 运行与分发」三组；新增「编写评测用例」「定义指标」「录制与回放」页，使教程与操作指南覆盖全部主要功能点（轨迹匹配、答案抽取、prompt 契约、协议回放、ACP 会话选项、Docker 约束）。
- 新增 9 张概念图（Excalidraw 源入库，`./dx diagrams` 渲染为 SVG）：Evaluation/Benchmark 分工、轴与执行路径、数据到报告的流水线、三种回放路径、黑盒观测边界、Docker 隔离边界、benchmark lock 生命周期、metric 聚合管道、session 双流记录。
- 按侧边栏阅读序补齐概念首现解释：ACP、harness、models.dev、trials、definitions、driver、grader/、cell、workspace、sessions/、answer 抽取、latest、`skill: none`、fixture 等，术语不再先于上下文出现。
- `./dx docs-snapshots`：用 vhs 把教程中的终端输出录成真实运行快照（demo/docs/*.tape → website/public/docs/terminal/*.gif）；tiny-eval 与 smoke-eval 需 DEEPSEEK_API_KEY，缺失时自动跳过并提示补录。
- 教程中的手打终端输出替换为录制快照（init、validate、eval、tinyMMLU 校验四处），外部概念（ACP、models.dev）的定义改用 Callout 组件承载。
- 贡献者参考新增「产物与内部格式」：run 目录布局、run.json / results.jsonl / cases.json / summary.json 字段、session 记录格式与 workspace CAS、benchmark lock JSON schema。
- 用户文档收口内部细节：Session 格式页与 config hash 说明移入贡献者文档，benchmark lock 只保留"固定版本与哈希"的语义，字段级结构留工程细节；文档规则相应更新。
- 落地页与各索引页同步收敛：开篇改为两步工作流叙述（概念就地解释，run/base/matrix/scorer 不再前置），架构图移入解释篇「两个对象」，清除「四个象限」与 mock 等裸术语。
- 流程类内容统一图先行：落地页改用工作流图开篇（两份配置 → 跑评测 → 报告），录制回放与 Docker sandbox 的图移到解释文字之前，删除复述图的散文段落。
- 解释篇「设计」仅陈述 v2 现行设计：移除旧版本演进叙述与兼容性别名残留（`driver.type`），执行路径决策改用轴推导图说明。
- 全文档语域统一为中性技术文档风格：清除「测谁/怎么测/跑评测/各管一半」等口语引语与第二人称，术语改为「受测对象/评测方法/执行评测」，工作流图标签同步正式化；语域规则写入 AGENTS.md。
- 并列的谓词分句改为引导词加无序列表承载（评测入口、CI 三问题、设计取舍、隔离保证、CLI 输出行为、scorer 机制、数据驱动机制、Agent 实用细节共八处）；列表承载规则写入 AGENTS.md。
- 组落地页补定位句与交叉引用：评测对象组开篇改写（Evaluation 负责声明受测对象），`base`/`matrix` 字段名退出导航页；run-and-report 首行补任务定位。
- 全树清点分号与列表的逻辑关系：14 处并列分句改引导词加列表（安装方式、四文件职责、两条评测路径、报告格式取舍等），2 处列表项内多事实拆分为并列项，并删除与 Docker 图示重复的文字；贡献者树同步三处。
- 文档风格指南定稿并入库（贡献者参考「文档风格指南」）：分号与破折号全树清除（约 190 处分号、15 处破折号改写为列表、括注或拆句），run 内部文件名（run.json/results.jsonl/summary.json/cases.json）退出用户树且 CI 判定改用 `report --format json` 管道，待录制的终端输出以省略号占位，成语频度放开，教程 Steps 导语豁免于图先行规则。

### Changed

- TTY 下 `eval` 使用交互式 TUI；非 TTY 或 `--quiet` 时 stdout 保持静默，逐条进度与汇总以结构化日志写到 stderr。
- TTY 下 `report` 默认打开交互式报告屏；管道、`-o` 文件与 `html/json/junit` 格式保持非交互。
- `driver.protocol` 成为推荐字段，`driver.type` 继续作为别名。
- Docker 从 driver 降级为 `sandbox`，只适用于 ACP。
- `results.jsonl` 只保存结果摘要；完整会话、工具调用与 workspace 事实在 `sessions/`。
- 报告与 TUI 从 session records 读取 Turns、Trajectory 与 workspace，不再依赖 `results.jsonl` 中的事件流。
- `benchmark.lock.json` schema 改为 `agore-eval.benchmark-lock/v1`；tinyMMLU 与 MathArena Apex 示例锁已重新封存（1.0.3 / 1.0.2）。
- `report` 的 Markdown stdout 是摘要，`-o` 写出的文件是完整报告；两个视图分工固定。
- 模型成本、token 与延迟统一进入 `usage`，报告和 TUI 使用同一份数据。
- 教程更名为「运行内置示例评测」与「评测 tinyMMLU 数据集」；「数据驱动」并入编写 Benchmark 组成为「编写数据集」，benchmark lock 的检查与封存流程并入其「固定数据版本」一节，lock 文件内部格式不再在文档中展示。
- 操作指南导语改为例子先行：删除「本页覆盖…」式目录句，字段解释改为对照 YAML 示例注解，页面描述改写为可完成的任务。

### Fixed

- 修复 TUI 列宽预算不足时渲染宽度超出容器、触发折行挤碎侧栏的问题。
- 修复暗色终端探测（termenv）在 TUI 启动时阻塞读、吞掉首个按键的问题；Markdown 主题固定为 Tokyo Night，可由 `GLAMOUR_STYLE` 覆盖。
- 修复 eval 进度条不刷新、完成后残留状态栏、报告摘要被逐条详情淹没的问题。

### Breaking

- Benchmark case 统一为 `cases[].turns`；移除 `cases[].input`，单轮就是只有一个 turn 的 case。
- `metrics` 从固定名称列表改为可定义的 MetricSpec schema；旧字符串 metric 不再接受，省略时使用默认四项。
- 项目更名为 **Agore Eval**，二进制改为 `agore-eval`，配置版本改为 `agore-eval/v2`，环境变量前缀改为 `AGORE_EVAL_`；Logo 缩写仍为 **AE**。
- 配置只支持 `agore-eval/v2`；v1 Suite 需改写为 Evaluation。
- 外部 Agent 只支持 `acp`；`cli`、`http`、`docker` driver 不再提供。
- `builtin` 是内部参考实现，不作为外部协议。
- run 目录格式未承诺向后兼容；升级后清空 `runs/` 重建即可。
