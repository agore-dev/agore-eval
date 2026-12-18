# Changelog

本项目的全部显著变更记录于此。

格式遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循[语义化版本](https://semver.org/lang/zh-CN/)。

## [Unreleased]

### Added

- **Reusable GitHub Action (`action.yml`, TypeScript)**: Node 24 JavaScript Action implemented in `action/src/` and bundled to `action/dist/index.cjs` that downloads and SHA-256 verifies an agore-eval release binary on Linux and macOS, exposes `eval`, `inspect`, `report`, `ci-gate`, `ci-comment`, `version`, and install-only `none` commands through structured inputs, emits `version`, `bin`, `run-id`, and `run-dir` outputs, and appends the resolved run's Markdown summary to `GITHUB_STEP_SUMMARY`. Node tests under `action/test/` cover the manifest, installer, command mapping, outputs, and bundled entrypoint; `./dx check` now runs `./dx action-check` (typecheck + build + test + bundle drift check), and the CI fast gate smoke-tests the local Action against the zero-key `examples/data` evaluation.

- **shadcn + shadcn charts 单页分析报告（`web/report/`）**：新增 React 19 + TypeScript + Vite + Tailwind v4 + shadcn/ui（Base UI）+ Recharts 3 单文件离线报告应用，复用生态品牌 token 与明暗双主题。采用桌面紧凑侧边栏与移动端导航抽屉的多视图架构（Overview / Dimensions / Cases / Failures / Results），顶栏仅保留面包屑与操作，运行描述与元信息收敛至 Overview 可展开 Run 卡片；视图与下钻路径写入 URL hash 并支持浏览器前进后退。内置 Dimension Explorer，支持按 agent/model/skill/mcp/benchmark/tag/scorer 排名并逐级下钻 Run → 维度分组 → Cell/Case → Trial 证据抽屉（Benchmark 使用结构化筛选，省略/空值/none 的 Skill/MCP 语义一致；抽屉导航范围由 URL 确定性派生，深链、刷新与前进后退均可恢复；空维度深链不静默切换；重复点击当前视图不重复入栈；Cases 矩阵 tile 下钻保留完整矩阵并展开对应 Trial 列表面板）；提供全局联动筛选（状态/Cell/维度/tag/trial/评分器/关键词/分数区间）、KPI 总览、Cell 横向对比、分数分布、评分器拆解、失败根因聚合、Case × Cell 热力矩阵、可排序分页结果表，以及支持多 Trial 切换与键盘导航的 Case Detail 抽屉（Input/Final/Answer、Scores rationale/evidence、Turns、Tools、行级 Workspace Diff 与 Raw JSON）。默认 `agore-eval eval` 与 `agore-eval report --format html` 直接输出该 SPA（`./dx report-web-build` 同步构建产物与源码 SHA-256 到 `internal/report/template.html`，`./dx check` 自动校验前后端产物无漂移，干净检出仍可零 Node 依赖编译），并保持 `#report-data` JSON 契约与 `</` 转义完全兼容；同时提供 `agore-eval report --format html --template <file>` 自定义模板渲染（`report.HTMLWithTemplate`）、既有 `report.html` 原地升级脚本与 `./dx report-web-*` 工程命令。修复单快照会话（如 Turn 0 后出错）将未修改初始文件误报为新增的问题，工作区变更回退记录现会读取实际 blob 内容。

### Changed (agore-eval major refactor)

- **Clean-break 单文件配置 schema**：顶层 `name`、`version`、`description`、`trials`、`agents`、`models`、`skills`、`mcps`、`benchmark`、`base`、`matrix`；定义支持内联映射或相对路径引用，废除 `apiVersion`/`kind`/`metadata`、`definitions` 包装、`providers` 与独立 Skill 包装器。`mock` 模型改用 `script`（`tool`/`args` 或 `text`）。YAML 解析记录真实 `Locations` 行号索引。
- **`init` 改为生成单个极简 `eval.yaml`**：内联 `builtin` Agent、`mock` 模型与 Benchmark，零 Key 即可跑通 `inspect` → `eval` → `report`。
- **统一 `internal/llm`**：移除 ADK、OpenAI SDK、Anthropic SDK、GenAI SDK 及其传递依赖；纯 `net/http` 实现 OpenAI 兼容、Anthropic Messages、Google Gemini（支持自定义 `BaseURL`）与唯一 Mock 后端；`builtin` 改为原生 ReAct 驱动，内置 4 个工具并通过实时限额器执行 `max_steps`/`max_usd`。
- **Charm v2 终端与离线 HTML 报告**：移除重型全屏 TUI、glamour、charmbracelet/log、termenv、nerdfont 与手写组件；`eval` 使用非全屏内联 Bubbletea v2 + bubbles spinner/progress + lipgloss/v2 table；`inspect` 使用 Charm v2 panel/table/tree；`eval` 自动生成单文件离线交互式 `report.html`（指标卡、矩阵、状态/Cell/tag/关键词筛选、用例详情、工具调用、评分原因与工作区文件 diff），`report --format html` 输出同一报告。
- **`inspect` SARIF 2.1.0 契约**：输出真实 YAML 行号（`startLine >= 1`）、相对 POSIX URI、按 `id` 排序的 rules 与精确 `ruleIndex`、`message.text` 与指纹；文本格式显示 API Key、models.dev 缓存与 lock 状态。
- **`benchmark sync` 收敛**：删除 `benchref` 与 `syncbench`，合并为精简 `benchlock`；仅做本地文件与 HuggingFace row SHA-256 校验及 `--apply` 写 `benchmark.lock.json`，不再抓取 GitHub 原始文件、强制 semver 或改写 YAML 版本号。
- **`ci` 收敛**：环境探测仅保留 GitHub Actions 与本地模式；删除 `gate.yaml` 二次 YAML AST 解析与指向 `gate.yaml` 的 annotation；比例型阈值统一 `[0,1]`（或显式百分比字符串）；PR 评论复用 `internal/report` Markdown 摘要；`internal/report` 的 `pass@k`/`pass^k` 按 `(Cell, Case)` 分组并使用一致的无偏组合公式。
- **核心消重**：删除 `agentruntime`、`agentsession`、会话 `state.go`、`mcptest` 生产包、sandbox 死函数与多处重复小工具；统一 `writeJSON`/`NewID`、`capBuffer`、env/模板渲染与模型解析入口；`models.dev` 缓存直接落盘原始 JSON。
- 更新全部 `examples/`、README、英文与中文文档正文到新配置、CLI 与 HTML 报告，移除 `<TuiKeymap>` 引用。

### Fixed (agore-eval B1–B13)

- **B1** 并发 worker 写共享 `CaseSpec.Turns` 的 data race 与重复 prompt 拼接改为执行前值拷贝。
- **B2** LLM Proxy 按 session 去重 `tool_call_id`，避免历史消息重复写入 `tool.result`。
- **B3** Gemini 请求不再注入顶层 `model`，并统一使用剥离 `/llm/<id>` 前缀的路径。
- **B4** `llm_judge` 费用单独记录为 `judge_cost_usd`，不再误触发 agent `max_usd`。
- **B5** 修复 `maxTokens` 对大配置的静默截断。
- **B6** `pass@k`/`pass^k` 按 `(Cell, Case)` 分组并统一组合公式。
- **B7** 删除 MCP Gateway 坏掉的 Legacy SSE 握手，仅保留 Streamable HTTP POST 与 stdio 后端。
- **B8** MCP Gateway 缓存 initialize 结果，避免同一 stdio 后端被重复 `initialize`。
- **B9** `llm_judge` 提示词序列化全部 turns。
- **B10** `exact`/`contains` 显式检查 expected 存在性与类型，缺失时直接报错。
- **B11** 会话拆分为只读 `Read` 与写入 `Create`/`OpenWriter`，移除逐条 `fsync`，缓冲写入在读取或关闭时 flush。
- **B12** 子进程统一使用 `procgroup` 与单一 `procgroup.Buffer`；命令评分器、CLI、setup 与内置 shell 正确区分超时与取消；SSE 捕获缓冲限制为 `maxBodyBytes`。
- **B13** `builtin` 与统一 `internal/llm` 正确使用 Google `BaseURL`，并对 `max_steps`/`max_usd` 实时熔断。

### Changed

- Docs English tree is brought to full parity with the Chinese source: the `version` command in the CLI reference gains its command block, the result-status precedence list in Drivers & scorers gets its lead-in sentence, the `command` scorer section in Scorers & metrics gains the missing cross-reference to the grader protocol, and the `inspect` command-overview row says "environment" instead of "models" to match the zh source.

- Docs zh extending guide aligns the driver walkthrough lead-in with its three subsections: it now says "三步" (three steps) and groups the enumerated work as implementing the `Driver` interface, registering the factory and allowlisting the driver, then end-to-end verification with unit tests.

- Docs zh quickstart aligns the tinyMMLU sample summaries with the real measured run recorded in `examples/tiny-mmlu`: the full-run block now shows the actual 93.0% pass rate (93 passed / 7 failed) and the measured `$0.0324` off-peak cost instead of the invented 81% / `$0.0084` figures, and both Terminal blocks adopt the real summary-table shape (Cell-label first column, 0-100 mean score, `ms`-suffixed latency, `run_`-prefixed run directory, `next:` hints, and the real `✓`/`✗` status-line marks).

- Docs en quickstart mirrors the same tinyMMLU sample fix so both locales stay byte-identical in their Terminal output blocks: the smoke and full-run summaries now show the real measured run from `examples/tiny-mmlu` (93.0% pass rate, `$0.0324` off-peak cost, real table shape and status marks), replacing the old 81% / `$0.0084` samples.

- Docs quickstart drops the API key entry step: the second section retitles to "Prepare the tinyMMLU example", the `read -rs`/`read -rsp` block that wrote and exported `DEEPSEEK_API_KEY` plus the no-echo/no-history wording are removed, an info Callout before the smoke-test step now states that the evaluation commands expect the variable to be set in advance (obtaining and exporting the key is left to the reader), and the 401 troubleshooting row now says to confirm the variable is set and valid; applied identically to zh and en.

- Docs quickstart embeds a real HTML report demo: a real run of the zero-key mock example (`init`, then `eval --trials 3`) produces a self-contained `report.html` published with the docs site at `/docs/demo-report.html`, and the bilingual quickstart gains a prominent "view the demo report" link where it introduces the HTML report; adds five real screenshots (metric-card Overview, Case × Cell matrix, multi-dimensional filtering, case detail drawer, and the Scores rationale tab) under `docs/public/docs/report/` at 2880×1800.

- Docs terminal snapshots tighten windows to fit content: `demo/docs/split.py` supports per-segment `# @height`/`# @width` overrides of the master tape geometry, and the four workflow GIFs shrink from a shared 860×940 to init 300 / inspect 810 / eval 340 / report 640; the report segment clears the screen after the Markdown summary before running the HTML export so the settled frame stays complete; the GIF width/height attributes embedded in quickstart are corrected to match (tiny-inspect fixed to 920×720).

- 文档站英文树由占位页扩为完整英文版：user 与 contributor 两套共 48 个正文页全部对照中文源翻译，术语遵循《术语表》英文口径，frontmatter、Mermaid 图与代码块注释同步英文化。

- 文档终端快照改为一次录全再按命令切分：新增自包含主磁带 `demo/docs/workflow.tape`（init → inspect → eval → report，mock 模型零 Key），`demo/docs/split.py` 按 `# @segment` 标记切成每个命令一段，各片段离屏重跑前置命令后从干净提示符开录。教程 `first-eval` 的每个命令步骤嵌入对应片段，「回看历史报告」一节的静态截图替换为 `report latest` 实录。原 `first-*` 三盘磁带退役。录制产物按消费场景只保留 GIF，不再冗余存储未引用的 MP4。

- 文档站根路径的 Cloudflare Pages `_redirects` 默认跳转改为 `/en`，非 Cloudflare 环境的 meta refresh 兜底页同步指向英文版。

- 用户文档与贡献者文档按 Diátaxis 四象限整体重写：教程补齐每步的观察锚点，操作指南改为目标驱动的编号步骤，参考页字段表统一为「字段 / 类型与取值 / 必填与默认值 / 说明与约束」，解释页围绕设计矛盾展开论证。
- 操作指南页面标题统一改为「如何……」形式，步骤中的字段罗列收敛为最小必要配置，完整字段表路由到参考页。
- 落地页文案重写，统计数字改为 4 个可组合维度与 6 个内置评分器，并清理站点文案中的分号与破折号。
- 文档站接入生态统一品牌主题：长春花蓝 accent、合成 brand logo、夜间 hero 卡片与生态链接 footer，落地页文案按双语录感二次打磨。
- 文档站标题字体切换为 Noto Serif 衬线栈，与生态三站统一排版。
- 落地页首屏接入生态统一的 live-terminal 主题：左侧巨型 wordmark，首屏录屏 GIF 替换为循环播放的 CSS 终端面板，输出形态取自真实 TUI 运行。
- 落地页 hero 改为全宽通栏，导航统一为「用户文档 / 贡献者文档 / 生态」，生态菜单改为带项目主题色与简介的下拉面板，品牌标识改为内联 SVG 加文字渲染，页脚收敛为单行简洁布局。
- 落地页 hero 为常设品牌夜间横幅，hero 以下板块跟随站点明暗双主题，新增发丝分隔线、主题色 eyebrow 标签与衬线展示数字，卡片颜色随主题切换。
- 文档站目录由 `website/` 迁移到 `docs/`，与 Cloudflare Pages 的 root directory 设置一致。构建命令、CI 与文档引用同步更新。

### Fixed

- `TuiKeymap` 与 `ApiKeySetup` 组件改为按页面语言渲染文案，英文文档页不再出现硬编码中文。
- 用户文档补充 `contains` 评分器与 `agore-eval completion` 命令的说明，修正 `benchmark sync` 漂移报错与 `add-driver` 中会话记录接口的描述。
- 教程 `first-eval` 补全 `eval.yaml`、`agent-builtin.yaml`、`model-mock.yaml` 与 `benchmark.yaml` 的对应关系，说明通过率 `100.0%` 的来源。
- 参考页字段类型、默认值与校验约束逐项对照 `internal/config`、`internal/cli`、`internal/graders` 与 `internal/report` 核实。
- 文档站的旧文档重定向收窄到 `/docs/user/*` 与 `/docs/contributor/*`，不再劫持 `/docs/terminal/*`、`/docs/diagrams/*` 与 `/docs/*.png` 等静态资源。构建新增校验，断言内容引用的 `/docs/` 资源存在且不被 `_redirects` 规则匹配。
- 文档站 fumadocs 升级为 core 16.19.10 / mdx 15.6.5，修复版本错配导致 `meta.json.js` 求值失败、生产构建中断的问题。

## [0.1.0] - 2026-12-05

### Added

- 四轴评测模型：`agent`、`model`、`skill`、`mcp` 按笛卡尔积展开为 `Cell`。Evaluation 以 `base` 固定轴、`matrix` 声明变量轴，`trials` 控制每个评测用例的重复次数。
- 五种定义实体：`Evaluation`、`Benchmark`、`Agent`、`Model`、`MCP`。Skill 直接指向包含 `SKILL.md` 的目录。
- Benchmark 契约：`data` 支持本地 JSONL 与 HuggingFace datasets-server，`cases` 支持单轮 `input` 与多轮 `turns`，并提供 `workspace`、`setup`、`expected`、`trajectory` 与 `tags`。数据行通过 `{{ .Row }}` 与 `{{ .RowIndex }}` 展开为评测用例。
- 答案抽取与输入模板：`prompt` 拼接在首轮输入前，`answer.extract` 支持 `boxed`、`answer_line`、`last_integer`、`choice` 与 `regex`，命令、环境变量与评分器参数共享模板上下文。
- Model 定义：支持 OpenAI、Anthropic 与 Google 三种协议，网关字段 `protocol`、`base_url`、`api_key_env` 与 `headers` 直接写在 `kind: Model` 中，并可按 `models.dev` 引用补全。`params`、`cost` 与 `limits` 覆盖采样、价格与窗口配置。
- `builtin` Agent driver：内置 Agent 循环、`read_file`、`write_file`、`list_dir` 与 `shell` 工具、Skill 安装，并可将 MCP Server 的工具直接注册为内置工具。
- `cli` Agent driver：以子进程运行外部命令行 Agent，支持单轮与多轮，命令与环境变量按轮次渲染。
- 透明 LLM Proxy：接管 `cli` Agent 的 OpenAI、Anthropic 与 Google 请求，录制请求、响应、工具调用与 token 用量，检测 Skill 激活，并实时执行 `max_steps` 与 `max_usd` 熔断。
- LLM Proxy 的 `mock` 模型支持 OpenAI、Anthropic 与 Google 三种协议，并生成协议形状的流式 SSE。
- Model 轴的 `protocol: mock` 支持零 Key 评测：不运行 Agent 循环，按 `mock:` 脚本记录工具步骤并取最后一个 `final`。
- 统一 MCP Gateway：托管 stdio 与 HTTP MCP Server，暴露本地标准 HTTP MCP 端点，跨轮次保活 stdio 进程，录制 `mcp:<server>/<tool>` 的调用与结果。
- MCP 工具名归一化：`mcp__<server>__<tool>`、`<server>__<tool>` 与 `mcp.<server>.<tool>` 统一匹配 Gateway 的裸工具名，避免重复记录。
- 六个核心 Scorer：`exact`、`regex`、`file`、`trajectory`、`llm_judge`、`command`。`file` 统一文件存在、包含、全等与正则检查，`contains`、`file_exists`、`file_contains` 与 `file_equals` 保留为兼容别名。
- Scorer 自定义 `id`，`scorer.<id>` 可以作为一等指标出现在报告与 `ci gate` 中。
- `trajectory` 匹配：参数默认子集匹配，支持 `$contains:`、`$regex:`、`forbidden` 与 MCP 工具名匹配。
- `command` Scorer：接收 trajectory 与 usage，支持零 JSON 的退出码模式，非零退出判 fail 而不是框架 error。
- `llm_judge` 支持通过 `args.model` 或 `args.models` 选择 OpenAI、Anthropic 与 Google 协议模型。
- 指标：`pass_rate`、`pass@k`、`pass^k`、`mean_score`、`cost_usd`、`latency_ms`、`error_rate` 与 `scorer.<id>`。
- 展示层统一为 100 分制：`mean_score` 与 Scorer 均值显示为 `0.0` 到 `100.0`，比率显示为百分数。JSON 与内部存储保持 `[0,1]`。
- `ci gate` 支持 `cell` 过滤、`pass@k`、`pass^k` 与 `scorer.<id>`，评分阈值同时接受 `[0,1]` 与 100 分制写法。`ci comment` 按 marker 创建或更新 PR 评论。`ci` 按环境变量识别 GitHub Actions、GitLab CI、Jenkins、CircleCI、Buildkite、Azure Pipelines、Travis CI 与本地环境。
- `inspect` 命令：只读检查并输出环境与校验结果，支持 text、JSON（`inspect/v1`）、Markdown 与 SARIF 2.1.0，并提供 `--strict`、`--offline` 与 `--verbose`。
- `init` 命令：生成可直接运行的内置 Agent 与脚本化模型评测，包含一次 `list_dir` 工具调用，无需 API Key。
- CLI 命令集：`init`、`inspect`、`eval`、`report`、`ci gate`、`ci comment`、`benchmark sync`、`models show`、`models refresh`、`completion` 与 `version`。
- `eval` 参数：`--concurrency`、`--trials`、`--filter`、`--limit`、`--replay`、`--offline`、`--keep-workspace` 与 `--quiet`。
- 报告格式：Markdown、HTML、JSON 与 JUnit。JSON 保留 `[0,1]` 原始值。Markdown 输出到 stdout 时是摘要，`-o` 写出的文件是完整报告。
- 统一交互式 TUI：`eval` 与 `report` 共用报告屏，包含 Overview、Explorer、Failures、评测用例详情与测评组合详情。支持过滤、排序、下钻与导出，底栏键位随当前页面变化。
- 运行产物：`run.json`、`results.jsonl`、`cases.json`、`sessions/`、`summary.json` 与 `report.md`。每个评测用例的会话写入独立 `sessions/<id>/`，包含 `session.jsonl`、payload CAS 与 workspace 快照。
- 语义回放：`eval --replay <run>` 使用已有会话重新评分，不执行受测对象，并从最近的 workspace 快照恢复工作区。`Session.StateAt(seq)` 可按序列号重建对话、工具调用与 workspace 树。
- `benchmark.lock.json` 与 `benchmark sync`：固定数据集 revision、上游评分器与本地 grader，支持离线检查、版本校验和封存。schema 为 `agore-eval.benchmark-lock/v1`。
- 示例：`tiny-mmlu`、`matharena-apex`、`data`、`model`、`skill`、`mcp`、`trajectory` 与 `workspace` 共 8 个可运行 Evaluation，另有 `examples/github-actions` 工作流模板。
- `examples/mcp`：零 Key 的 stdio MCP 示例，演示跨轮次调用，状态保留由 runner 单测断言。
- 文档站：Fumadocs 构建，中文默认，用户文档与贡献者文档分立，并按 Diátaxis 四象限组织。README 与站点提供 VHS 演示，主页自动播放报告片段。
- 文档站组件：新增 Terminal 终端输出组件，终端输出、文件树、步骤与并列内容分别改用 Terminal、Files、Steps 与 Tabs 组件呈现。
- 文档快照：`./dx docs-snapshots` 使用 vhs 录制教程终端输出，live eval 与 TUI 截图随进度条改版重新录制。
- 贡献者文档记录 run 目录、`session.jsonl`、payload CAS、workspace 快照与 benchmark lock 的内部格式。
- 工程入口 `./dx` 与 mise 工具链：提供 `check`、`docs-build`、`release-check`、`demo`、`docs-snapshots` 与 `diagrams` 等原子命令，并接入 CI、goreleaser、OpenSSF Scorecard 与依赖更新配置。
- 英文优先的 `README.md` 与中文版 `README.zh-CN.md`，两者顶部包含居中 badges 与语言切换。

### Changed

- 执行路径由轴组合推导。`skill` 或 `mcp` 不是 `none` 时必须配置 Agent 轴，`builtin` Agent 必须有 model 轴。
- Model 的网关参数内联到 `kind: Model`，私有网关不再需要独立 Provider 文件。`definitions.providers` 与 `kind: Provider` 保留只读兼容路径，公开文档只描述内联网关字段。
- `definitions.skills` 直接指向包含 `SKILL.md` 的目录。指向 `kind: Skill` 的 YAML 包装文件保留只读兼容。
- `driver.kind` 成为推荐字段，`builtin` 与 `cli` 是仅有的两种 Agent driver。
- Agent 的 `limits.timeout_s` 取代 `wall_clock_s`，`max_steps` 与 `max_usd` 在运行期生效。
- Case 的 `setup` 由 runner 在 driver 前统一执行一次，覆盖 `builtin`、`cli` 与直连 `model`，并受 Case 超时约束。
- `inspect` 的矩阵摘要加入 `mcp` 维度，TUI 的维度列、过滤与测评组合详情同步加入 MCP。
- TTY 下 `eval` 使用交互式 TUI。非 TTY 或 `--quiet` 时 stdout 保持静默，逐条进度与汇总以结构化日志写到 stderr。
- TTY 下 `report` 默认打开交互式报告屏。管道、`-o` 文件与 `html/json/junit` 格式保持非交互。
- `benchmark.lock.json` 的示例锁为 tinyMMLU 1.0.2 与 MathArena Apex 1.0.1，`examples/data` 增加锁定 `benchmark.yaml` 的本地锁。
- 模型成本、token 与延迟统一进入 `usage`，报告与 TUI 使用同一份数据。
- 文档站的执行链、指标、评分器、定义与命令结构改为 Mermaid 图，跟随站点明暗主题。复杂拓扑与动画图保留 Excalidraw 与 SVG，记录类型改为表格。
- 文档站移除顶部导航链接，`/docs` 根重定向到 `/docs/user`。
- 示例迁移到 v2 schema：删除 `provider-*.yaml` 与 `skill-pdf.yaml`，模型网关字段内联到 `kind: Model`，`definitions.skills` 直接指向目录。`examples/skill` 的文件检查由 `file_exists` 迁移为 `file`。
- `./dx release-check` 增加图渲染校验，生成结果与提交不一致时失败。
- CLI、TUI 与报告输出改为英文；代码注释统一为英文，文档站正文保持中文，终端快照与演示 GIF 同步重录。

### Fixed

- 修复 LLM Proxy 在恰好用满 `max_steps` 或 `max_usd` 后仍触发熔断的问题：限额只在收到新请求前检查，用满上限后正常结束不再被误判超限。
- 修复 `cli` Agent 在 `params.temperature` 未配置时未回退到 `driver.temperature` 的问题。
- 修复 Model 轴只配置 `mock` 时无法运行，以及 `builtin` Agent 未应用模型参数的问题。
- 修复 LLM Proxy 的流式 `mock` SSE 响应未被完整录制的问题。
- 修复 TUI 列宽预算不足时渲染宽度超出容器、触发折行挤碎侧栏的问题。
- 运行存在错误时不再自动切换到 Failures。Failures 新增 REASON 列展示首个报错原因。
- 评测用例详情的 Conversation 末尾以回答样式用红色展示完整错误信息与失败 Scorer 的判分理由。
- 窄终端隐藏右侧栏，避免 Logo 与信息面板挤压主内容。
- 修复暗色终端探测在 TUI 启动时阻塞读、吞掉首个按键的问题。Markdown 主题固定为 Tokyo Night，可由 `GLAMOUR_STYLE` 覆盖。
- 修复 `eval` 进度条不刷新、完成后残留状态栏、报告摘要被逐条详情淹没的问题。
- 修复 `eval` TUI 进度条固定 24 字符且直接跳到目标值的问题：live 主区居中显示旋转指示、弹簧动画进度条与百分比和计数，完成后显示 100% 再切到报告屏，报告页不再残留进度条。
- 修复 HTML 报告总计行与 CI 评论中的自定义 `scorer.<id>` 指标显示为 `-` 的问题。
- 修复 `scorer.<id>` 总计按未加权评测组合均值计算的问题，HTML、Markdown、CI 评论与 `ci gate` 统一按全部非 skipped 结果聚合。
- 修复 MCP 工具调用与结果未按当前轮次归属的问题。
- 修复 CLI 上报 `mcp__<server>__<tool>` 等命名空间工具名时，原始调用与 Gateway 记录重复导致 `exact` 轨迹失败的问题。
- 修复 `setup` 缺少超时、进程组清理与输出上限的问题，超时或失败时结果标记为 `error`。
- 修复 TUI Explorer 缺少 MCP 列与 MCP 过滤维度的问题。
- 修复 Markdown 报告表格使用截断标签而非完整测评组合标签的问题。
- 修复 README 中 `./dx eval` 示例参数错误、无法直接执行的问题。
- CI 检出阶段拉取 LFS 资产，避免构建文档时缺少大文件。
- 私有仓库期间跳过 code scanning 上传与 OpenSSF Scorecard 结果发布。

### Breaking

- 移除 `acp` Agent driver 与内置 Docker sandbox。外部 Agent 改由 `cli` driver 接入，隔离交给外部容器环境。
- 移除 `max_usd`、`max_steps`、`max_latency` 三个 Scorer。预算与超时改用 `agent.limits` 与 CI 指标规则。
- 移除 `eval --replay-protocol`。回放只保留语义回放，协议层录制不再公开。
- 移除 `show` 与 `validate` 命令。文件查看改用系统工具或编辑器，配置校验改用 `inspect`。
- 项目更名为 **Agore Eval**，二进制改为 `agore-eval`，配置版本改为 `agore-eval/v2`，环境变量前缀改为 `AGORE_EVAL_`。Logo 缩写仍为 **AE**。
- 配置只支持 `agore-eval/v2`。v1 Suite 需改写为 Evaluation。
- run 目录格式未承诺向后兼容。升级后清空 `runs/` 重建即可。
