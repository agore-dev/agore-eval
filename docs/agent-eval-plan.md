# Agore Eval MVP 架构设计与实施交接规范

本文档记录 Agore Eval 的最终收敛架构（支持 Agent、Model、Skill、MCP 四维黑盒评测）以及面向执行代理（DeepSeek V4.1 Flash）的分步实施蓝图。

> **执行铁律（最高优先级）**
> 1. **只提交，不推送**：所有变更仅允许 `git commit` 到本地分支，严禁 `git push`、打远端 tag 或发起 PR。
> 2. **工程入口**：所有构建与测试必须经根目录 `./dx` 执行（`./dx check` 执行 `vet + test + build`；涉及文档站时执行 `./dx docs-build`）。
> 3. **小步提交**：每完成一个独立的 Stage 并通过 `./dx check` 后，立即进行一次原子化的 `git commit`（英文祈使句前缀：`refactor:`、`feat:`、`fix:`、`docs:`）。

## 实施状态

Stage 1 至 Stage 8 已按顺序落地，全部提交位于本地 `main` 分支。

| Stage | 主题 | 状态 | 提交 |
|---|---|---|---|
| 1 | 移除 ACP 驱动与内置 Docker sandbox | 已完成 | `refactor(driver)!: remove acp driver and built-in docker sandbox` |
| 2 | 四轴配置、目录 Skill 与 Model 参数 | 已完成 | `feat(config): add mcp axis, directory skills, and model params` |
| 3 | `cli` driver 与透明 LLM Proxy | 已完成 | `feat(driver): add cli driver and transparent llm recording proxy` |
| 4 | 统一 Remote MCP Gateway | 已完成 | `feat(mcp): add unified remote mcp gateway for stdio and http servers` |
| 5 | 六个核心 Scorer 与轨迹匹配 | 已完成 | `feat(graders): refine 6 core scorers, subset trajectory matching, and exit-code command grader` |
| 6 | 100 分制、`pass@k` / `pass^k` 与 `scorer.<id>` | 已完成 | `feat(report): unify 100-point display scale, add pass@k/pass^k and custom scorer metrics` |
| 7 | 示例、`init` 与 `inspect` | 已完成 | `refactor(examples): migrate examples to v2 schema and add mcp evaluation example` |
| 8 | 文档站与 CHANGELOG | 已完成 | `docs: update documentation for 4-axis mcp eval, cli driver, and dual gateways` |

实施偏差：

- `definitions.providers` 与 `kind: Provider` 在代码中保留只读兼容路径，公开文档只描述 Model 内联网关字段。
- MCP Gateway 的 loopback 端点是 `/mcp/<name>`。`run` 生命周期通过 `?session=<id>` 归属记录，而不是把 session 放进路径。
- `supportedMetrics` 在六个核心指标之外还接受 `error_rate`，用于诊断。
- `Setup` 由 runner 在 driver 执行前统一执行，覆盖 `builtin`、`cli` 与直连 `model`。

---

## 一、 核心架构总览（收敛后的 MVP 不变量）

### 1. 两个顶层概念与四个正交实验轴

```text
Benchmark  = data + prompt + answer + cases + scorers + metrics
Evaluation = definitions + base + matrix + trials
Axes       = agent × model × skill × mcp （base.benchmark 固定）
```

- **Benchmark** 只描述评测协议（题目、期望、判分器、指标），不声明执行主体。
- **Evaluation** 声明受测对象与变量矩阵，展开为笛卡尔积 `Cell = {Agent, Model, Skill, MCP, Benchmark}`。
- **执行路径推导规则**：
  1. `cell.agent != ""` → 由该 Agent（`builtin` 或 `cli`）执行；`model`、`skill`、`mcp` 作为实验条件注入。
  2. `cell.agent == ""` 且 `cell.model != ""` → 直接调用 `Model` 协议（单轮直连）。
  3. `cell.skill != "none"` 或 `cell.mcp != "none"` 或多轮 Case（`len(turns) > 1`） → 必须配置 `agent` 轴。

### 2. 五种定义实体（精简 `Provider` 与 `Skill` 包装文件）

只保留 5 种 YAML 定义（`apiVersion: agore-eval/v2`）：

1. **`Evaluation`**：实验编排入口。`definitions` 下辖 `agents`、`models`、`skills`、`mcps`、`benchmarks`。
   - `definitions.skills` 直接指向包含 `SKILL.md` 的目录路径（如 `pdf: ./skills/pdf`），同时向后兼容指向 `kind: Skill` 的 YAML 文件。
   - 移除独立的 `Provider` 实体与 `definitions.providers`；`Model` 通过 `models.dev:provider/model`（或轴上的 `provider/model` 简写）自动解析，私有网关直接在 `kind: Model` 中声明 `protocol`、`base_url`、`api_key_env`、`headers`。
2. **`Benchmark`**：评测数据集、Case 列表、Scorer 列表与 Metrics 列表。
3. **`Agent`**：仅支持两种驱动（`driver.kind: builtin | cli`）。**彻底移除 `acp` 驱动与内置 `docker` 沙箱**（沙箱隔离反转控制给外部容器环境）。
4. **`Model`**：自定义模型、采样参数（`params`）或零 Key 脚本化 `mock` 模型。
5. **`MCP`**：声明 `stdio`（`command` + `env`）或远端 `http`（`url` + `headers`）MCP Server，由框架统一接管生命周期并转换为本地 HTTP Remote MCP 端点。

### 3. 双透明拦截平面（Dual Loopback Gateways）

为了在不侵入外部黑盒 CLI Agent 代码的前提下获得 100% 的可观测性与预算控制，Runner 在执行期间内置两个本地回环（`127.0.0.1:<ephemeral_port>`）透明网关：

1. **LLM 透明录制代理（`internal/planes/llmproxy`）**：
   - 自动将外部 `cli` Agent 子进程的 `OPENAI_BASE_URL`、`ANTHROPIC_BASE_URL`、`GEMINI_NEXT_GEN_API_BASE_URL`（以及 `AGORE_EVAL_MODEL_BASE_URL`）指向本地代理URL `http://127.0.0.1:<port>/llm/<session_id>`，并注入真实或代理 API Key。
   - 代理将请求转发至当前 Cell 解析出的目标 `Model` 上游 `BaseURL`，同时：
     - 将每次请求的报文、响应、解析出的 `tool_calls` 与 `role: tool` 结果、Token 用量实时写入 `session.jsonl`（`TypeModel`、`TypeToolCall`、`TypeToolResult`、`TypeUsage`）；
     - 检测请求上下文中是否包含已安装 Skill 的 `SKILL.md` 特征内容，若命中则记录 `load_skill` 工具/激活事件；
     - **实时硬熔断**：累计步数超过 `agent.limits.max_steps` 或累计成本超过 `agent.limits.max_usd` 时，立即返回 HTTP 429/Abort 并取消当前 Case 子进程。
2. **统一 Remote MCP 网关（`internal/planes/mcpgateway`）**：
   - 接管 `kind: MCP` 定义的 Server：
     - 若为 `stdio`（配置了 `command`），由网关在 Session（或 Run）生命周期内拉起进程并保持 stdio 长连接，**跨多轮对话（Turns）不重启**；
     - 若为 `http`（配置了 `url`），由网关作为反向代理转发。
   - 统一在本地暴露标准 HTTP MCP 端点：`http://127.0.0.1:<port>/mcp/<mcp_name>`（支持 JSON-RPC POST Streamable HTTP 与 SSE）。`run` 生命周期使用 `?session=<session_id>` 归属记录。
   - 网关拦截所有 `tools/list`、`tools/call` 等 JSON-RPC 往返，自动将 `mcp:<mcp_name>/<tool_name>` 的调用参数、返回结果、耗时与状态写入 `session.jsonl`（`TypeToolCall` / `TypeToolResult`）。
   - 对 `cli` Agent：按 `agent.mcp.config` 相对路径在 Workspace 下生成标准 `.mcp.json`（`{"mcpServers": {"<name>": {"type": "http", "url": "..."}}}`），并注入 `AGORE_EVAL_MCP_CONFIG` 与 `AGORE_EVAL_MCP_URL`；
   - 对 `builtin` Agent：直接将网关中的 MCP tools 注册为内置 Agent 的可用工具，调用直接经网关转发并记录。

### 4. 存储层 `[0, 1]` 与展示层 `100 分制` 规范

- **存储契约不变**：`Score.Value`、`Totals.PassRate`、`Totals.MeanScore`、`PassAtK`、`PassHatK` 在内存、`results.jsonl`、`summary.json` 以及 `agore-eval.grader/v1` 协议中严格保持 **`[0.0, 1.0]`** 归一化浮点数。
- **人类展示层统一为 `0.0 ~ 100.0`（保留 1 位小数）**：
  - `mean_score`、Scorer 的 `Mean` 以及单题得分在终端表格、TUI、Markdown、HTML 报告中统一乘以 100 展示为 **`65.6`**（一位小数，不带 `%`，对齐 GPQA / MathArena / DeepSWE 榜单习惯）。
  - `pass_rate`、`pass@k`、`pass^k`、`error_rate` 统一乘以 100 展示为 **`65.6%`**。

---

## 一（附）、 DeepSeek V4.1 Flash 执行防呆红线（Anti-Pitfall Checklist）

在动手修改任何代码前，执行代理必须牢记以下 8 条代码级防坑指南：

1. **进程组清理跨平台兼容**：
   - `internal/drivers/proc_unix.go` 和 `internal/drivers/proc_windows.go` 中的 `configureProcessGroup(cmd)` 与 `killProcessGroup(cmd)` 必须**保留**并在 `cli` Driver 和 `mcpgateway` stdio 进程中复用，绝不能随 `acp.go` 一起误删！
2. **YAML 严格反序列化（`KnownFields(true)`）**：
   - `internal/config/config.go` 中的 `strictUnmarshal` 开启了 `dec.KnownFields(true)`。凡是在 YAML 中可能出现的字段（含向后兼容字段如 `driver.type`、`driver.protocol`、`limits.wall_clock_s`），必须在对应的 Go struct 中保留 yaml tag，否则解析现有测试与示例会立刻报错！
3. **测试文件联动更新**：
   - 修改 `report.go` 的 `mean_score` 为 100 分制（`%.1f`）以及移除 `acp` 后，`internal/report/report_test.go`、`internal/cli/tui_*_test.go`、`internal/ci/render_test.go`、`internal/config/config_test.go` 中的断言字符串（例如 `"0.500"` / `"1.000"` / `"acp"`）会失败。每个 Stage 修改完实现后，立即运行 `./dx check` 并同步更新受影响的单测断言。
4. **避免循环依赖（Import Cycle）**：
   - `internal/planes/llmproxy` 和 `internal/planes/mcpgateway` 只应依赖 `internal/core`、`internal/session`（绝对不要反向 import `internal/runner` 或 `internal/config`）。把配置参数定义为 `llmproxy.Config` / `mcpgateway.Config` 纯数据结构传入。
5. **TUI 与 Inspect 的字段引用**：
   - 在 `internal/cli/inspect.go`、`internal/inspect/model.go`、`internal/inspect/text.go`、`internal/cli/tui_*.go` 中，凡是遍历 `agents, models, skills` 的地方，同步加入 `mcps`（第四轴），并保持现有 TUI 测试通过。
6. **内置 `builtin` Agent 与 MCP 的桥接要保持极简**：
   - 在 `internal/agentruntime/tools.go` 中为 `builtin` Agent 挂载 MCP Gateway 的工具时，如果 ADK 的 `functiontool.New` 需要静态 Go 泛型结构体而难以动态传入任意 JSON Schema，可以直接在 `agentruntime` 中实现 `google.golang.org/adk/v2/tool.Tool`（或 `tool.Toolset`）接口，或者提供一个通用的 `mcp_call` function tool（参数 `tool: string, args: map[string]any`）并在收到调用时记录原始 MCP 工具名到 `session.jsonl`。优先使用直接实现 ADK `tool.Tool` 接口包装每个 MCP tool。
7. **`examples/` 中的兼容字段与 Lock 文件校验**：
   - `examples/tiny-mmlu/agent-solver.yaml` 和 `examples/matharena-apex/agent-solver.yaml` 使用了 `driver.temperature: 0` 和 `limits.wall_clock_s`。因此 **`AgentDriver.Temperature *float64 `yaml:"temperature,omitempty"`` 必须在 struct 中保留为向后兼容字段**（当 `Model.Params.Temperature == nil` 时可作为 fallback），绝不能直接从 `AgentDriver` struct 删除，否则 `strictUnmarshal` 的 `KnownFields(true)` 会在加载这两个示例时报错！
   - `examples/tiny-mmlu` 和 `examples/matharena-apex` 目录下有 `benchmark.lock.json`（锁定了 `benchmark.yaml` 和 `grader/` 的 sha256）。不要修改这两个目录下的 `benchmark.yaml` 和 `grader/` 文件，确保 `./dx release-check` 中的 `benchmark sync --offline` 校验 100% 通过。
8. **严禁使用 `git push` 或修改 Git 历史**：
   - 每完成一个 Stage，只运行 `git add -A && git commit -m "..."`，严禁 `git push`、`git commit --amend` 或 `git rebase`。

---

## 二、 完整 YAML 配置规范（字段级精确定义）

### 1. `Evaluation`

```yaml
apiVersion: agore-eval/v2
kind: Evaluation
metadata:
  name: string                  # 必填：评测名称
  description: string           # 可选
definitions:
  agents:                       # 可选：name -> ./agent-xxx.yaml
    <name>: <path>
  models:                       # 可选：name -> ./model-xxx.yaml 或 models.dev:provider/model
    <name>: <path_or_ref>
  skills:                       # 可选：name -> ./skills/<dir>（直接指目录）或 ./skill-xxx.yaml
    <name>: <dir_or_yaml_path>
  mcps:                         # 可选：name -> ./mcp-xxx.yaml
    <name>: <path>
  benchmarks:                   # 必填：name -> ./benchmark.yaml
    <name>: <path>
base:
  benchmark: string             # 必填
  agent: string                 # 可选（与 matrix.agent 互斥）
  model: string                 # 可选（与 matrix.model 互斥，支持直接写 provider/model）
  skill: string                 # 可选（与 matrix.skill 互斥，默认 none）
  mcp: string                   # 可选（与 matrix.mcp 互斥，默认 none）
matrix:
  agent: [string]               # 可选
  model: [string]               # 可选（支持直接写 provider/model）
  skill: [string]               # 可选（如 [none, pdf]）
  mcp: [string]                 # 可选（如 [none, sqlite]）
trials: int                     # 可选：默认 1
```

### 2. `Agent`

```yaml
apiVersion: agore-eval/v2
kind: Agent
metadata:
  name: string
  description: string
driver:
  kind: builtin | cli           # 必填（兼容读取 protocol/type 字段作为别名，但不再支持 acp）
  # --- cli 专属字段 ---
  command: [string]             # kind=cli 时必填；支持 Go template: {{ .Input }}, {{ .Turn }}, {{ .SessionID }}, {{ .Workspace }}, {{ .MCP.ConfigPath }}, {{ .MCP.URL }}, {{ .Skill.Dir }}, {{ .Model.ID }}
  env:                          # 可选：附加环境变量（支持模板）
    <KEY>: <VALUE>
  # --- builtin 专属字段 ---
  instruction: string           # 可选：系统提示词
  tools: [string]               # 可选：read_file, write_file, list_dir, shell, none
skills:                         # 当评测矩阵使用 skill != none 时必填
  install: string               # 必填：相对于 workspace 的安装目录（如 .claude/skills）
  env: string                   # 可选：注入安装后目录的环境变量名（默认 AGORE_EVAL_SKILL_DIR 始终注入）
mcp:                            # 可选：当评测矩阵使用 mcp != none 时的落盘配置
  config: string                # 可选：相对于 workspace 的配置文件路径（默认 .mcp.json）
  env: string                   # 可选：注入配置文件路径的环境变量名（默认 AGORE_EVAL_MCP_CONFIG 始终注入）
limits:
  timeout_s: int                # 可选：单 Case 超时秒数，默认 300（兼容旧字段名 wall_clock_s）
  max_steps: int                # 可选：最大 LLM 调用步数（由 builtin 与 LLM Proxy 实时强制熔断）
  max_usd: float                # 可选：最大美元预算（由 LLM Proxy 实时计费强制熔断）
```

### 3. `MCP`

```yaml
apiVersion: agore-eval/v2
kind: MCP
metadata:
  name: string
  description: string
# 模式 A：本地 stdio MCP（与 url 二选一，支持 {{ .Workspace }} / {{ .Env.XXX }} 模板）
command: [string]
env:
  <KEY>: <VALUE>
# 模式 B：远端 HTTP MCP（与 command 二选一）
url: string
headers:
  <KEY>: <VALUE>
# 生命周期：session（默认，每个 Case×Cell×Trial 独立拉起，跨 Turn 保活）| run（整个 Run 共享实例）
lifecycle: session | run
```

### 4. `Model`

```yaml
apiVersion: agore-eval/v2
kind: Model
metadata:
  name: string
  description: string
protocol: openai | anthropic | google | mock # 必填（若指定了 provider 且在 models.dev 中存在则可自动推导）
provider: string                # 可选：models.dev 中的 provider ID（如 openai, deepseek, anthropic）
id: string                      # protocol != mock 时必填：上游真实 model ID
base_url: string                # 可选：未填时按 provider 从 models.dev 解析
api_key_env: string             # 可选：未填时按 provider 从 models.dev 解析
headers:
  <KEY>: <VALUE>
params:                         # 可选：请求级采样控制参数
  temperature: float            # 0.0 ~ 2.0
  max_tokens: int               # 最大输出 token
cost:                           # 可选：USD / 1M tokens（覆盖 models.dev）
  input: float
  output: float
limits:                         # 可选：上下文与输出窗口大小
  context: int
  output: int
mock:                           # protocol == mock 时必填
  - tool: string
    args: { ... }
  - final: string
```

### 5. `Benchmark`（含 6 个正交 Scorer 与 6 个核心 Metric）

```yaml
apiVersion: agore-eval/v2
kind: Benchmark
metadata:
  name: string
  description: string
data:                           # 可选：外部数据集
  source: file | huggingface    # 可选：由 path 或 repo 自动推导
  path: string                  # 本地 JSONL
  repo: string                  # HuggingFace 数据集 repo
  config: string
  split: string
  limit: int
prompt: string                  # 可选：拼接在每个 Case 首轮输入前的前置指令
answer:                         # 可选：答案抽取器
  extract: boxed | answer_line | last_integer | choice | regex
  pattern: string               # 当 extract == regex 时的正则表达式（取第一个捕获组或完整匹配）
  fallback: string
cases:
  - id: string
    workspace: string           # 可选：初始工作区模板目录
    setup: [string]             # 可选：由 runner 在 workspace 准备好后、Agent 执行前对所有 driver 统一运行一次（支持 {{ .Row.xxx }}）
    input: string               # 单轮输入（与 turns 二选一）
    turns:                      # 多轮输入（与 input 二选一）
      - input: string
        expected: { ... }
        trajectory: [ ... ]
    expected:                   # 供 scorer 读取的期望字典
      output: any
      contains: string
    trajectory:                 # 期望的工具/MCP/Skill 调用序列
      - tool: string            # 如 "read_file"、"mcp:sqlite/query"（或简写 "query"）、"load_skill"
        args:                   # 默认采用 JSON 子集匹配（Subset Match）！值支持 "$contains:xxx" 和 "$regex:xxx"
          <key>: <value_or_matcher>
    tags: [string]
scorers:
  - id: string                  # 可选：自定义判分器唯一标识（未填则默认等于 ref；若有多个同 ref 判分器则自动编号或由用户指定 id）
    ref: exact | regex | file | trajectory | llm_judge | command # 6 个正交内置 Scorer（为保持现有示例兼容，contains/file_exists/file_contains/file_equals 作为内部别名转发）
    args: { ... }
metrics:                        # 可选：默认 [pass_rate, mean_score, cost_usd, latency_ms]
  - pass_rate                   # 完全通过（所有非 skipped scorer 均 pass）的比率
  - pass@k                      # trials > 1 时，k 次试验至少 1 次 pass 的概率
  - pass^k                      # trials > 1 时，k 次试验全部 pass 的概率
  - mean_score                  # 质量得分均值（展示层 × 100 显示为 0.0~100.0）
  - cost_usd
  - latency_ms
  - error_rate                 # 错误结果的比率
  - scorer.<id>                 # 允许将任意自定义 scorer.<id> 的均值作为一等指标列展示！
```

---

## 三、 分阶段实施路线图（供执行代理按序推进）

执行代理必须严格按照 **Stage 1 → Stage 8** 的顺序逐步开发。**每个 Stage 结束后必须运行 `./dx check` 并确保全绿，然后执行一次 `git commit`，再进入下一个 Stage。**

---

### Stage 1（已完成）：彻底移除 ACP 驱动与内置 Docker 沙箱

**目标**：清理历史包袱，为 `cli` 驱动和双代理腾出干净的底座。

1. **删除文件**：
   - `internal/drivers/acp.go`
   - `internal/drivers/acp_record.go`
   - `internal/drivers/acp_replay.go`
   - `internal/drivers/acp_test.go`
   - `internal/planes/sandbox/docker_user_unix.go`
   - `internal/planes/sandbox/docker_user_windows.go`
2. **修改 `internal/config/config.go`**：
   - 在 `AgentDriver` 中增加 `KindField string `yaml:"kind,omitempty"``，`AgentDriver.Kind()` 优先返回 `KindField`，其次兼容 `Protocol` 和 `Type`。
   - 从 `AgentDriver` 中删除 `Image`、`Network`、`Sandbox`、`AuthMethod`、`Permissions`、`SessionID`（注：**保留 `Temperature *float64 `yaml:"temperature,omitempty"``** 以兼容 `examples/tiny-mmlu` 和 `examples/matharena-apex` 中的 `agent-solver.yaml`）。
   - 在 `Limits` 中增加 `TimeoutS int `yaml:"timeout_s,omitempty"``（`WallClockS` 保留为兼容字段，加载时若 `TimeoutS == 0 && WallClockS > 0` 则赋给 `TimeoutS`，默认 300）。
   - 在 `validateAgents()` 中，合法的 `driver.Kind()` 改为 `"builtin"` 和 `"cli"`；当 `kind == "cli"` 时要求 `len(a.Driver.Command) > 0`；移除所有 `sandbox == "docker"` 和 `permissions` 的校验。
3. **修改 `internal/agentsession/session.go` 与 `internal/runner/runner.go`**：
   - 删除 `dockerCommand` 及 `Image`/`Network`/`Sandbox`/`AuthMethod`/`Permissions`/`SessionID`/`ProtocolReplay` 传递逻辑。
   - 删除 `internal/cli/root.go` 中的 `--replay-protocol` flag。
4. **更新测试与依赖**：
   - 将 `internal/config/config_test.go`、`internal/runner/runner_test.go`、`internal/cli/*_test.go` 中原先使用 `protocol: acp` 或 `type: acp` 的测试用例统一迁移为 `kind: cli`（或 `builtin`）。
   - 运行 `go mod tidy` 移除 `github.com/coder/acp-go-sdk` 依赖。
5. **验证与提交**：
   - 运行 `./dx check`，确认编译与全部单测通过。
   - 提交：`git commit -m "refactor(driver)!: remove acp driver and built-in docker sandbox"`

---

### Stage 2（已完成）：配置模型升级（`MCP` 第四轴、无包装 `Skill` 目录、内联 `Provider`、`Model.Params`）

**目标**：在 `internal/core` 和 `internal/config` 中完成四轴模型与 5 种实体的解析和校验。

1. **修改 `internal/core/types.go`**：
   - `Cell` 结构体新增 `MCP string `json:"mcp,omitempty" yaml:"mcp,omitempty"``。
   - `Cell.Label()` 在 `Skill` 之后追加：若 `c.MCP != "" && c.MCP != "none"`，加入 `"mcp=" + c.MCP`。
   - `CaseSpec` 新增 `Setup []string `json:"setup,omitempty" yaml:"setup,omitempty"``；移除无用的 `Metadata` 字段（或保留 json tag 忽略以防旧数据报错）。
   - `GraderSpec` 新增 `ID string `json:"id,omitempty" yaml:"id,omitempty"``，并提供辅助方法 `SpecID() string`（若 `ID != ""` 返回 `ID`，否则返回 `Ref`）。
2. **修改 `internal/config/config.go`**：
   - 新增常量 `MCPNone = "none"`。
   - `Definitions` 新增 `MCPs map[string]string `yaml:"mcps,omitempty"``（`Providers` 标记为兼容可选，不再强制要求独立文件）。
   - `Base` 新增 `MCP string `yaml:"mcp,omitempty"``；`Matrix` 新增 `MCP []string `yaml:"mcp,omitempty"``。
   - 新增 `MCP` 结构体：
     ```go
     type MCP struct {
         APIVersion string            `yaml:"apiVersion,omitempty"`
         Kind       string            `yaml:"kind"`
         Metadata   core.Metadata     `yaml:"metadata"`
         Command    []string          `yaml:"command,omitempty"`
         Env        map[string]string `yaml:"env,omitempty"`
         URL        string            `yaml:"url,omitempty"`
         Headers    map[string]string `yaml:"headers,omitempty"`
         Lifecycle  string            `yaml:"lifecycle,omitempty"` // "session" (default) or "run"
         SourcePath string            `yaml:"-"`
     }
     ```
   - `Agent` 新增 `MCP *MCPInstall `yaml:"mcp,omitempty"``：
     ```go
     type MCPInstall struct {
         Config string `yaml:"config,omitempty"` // 默认 ".mcp.json"
         Env    string `yaml:"env,omitempty"`    // 可选额外环境变量名
     }
     ```
   - `SkillInstall.Env` 改为可选（不再报错 `skills.env is required`，因为框架始终注入 `AGORE_EVAL_SKILL_DIR`；若用户填了 `skills.env` 则额外注入该变量）。
   - `loadSkill(dir, name, ref)` 支持**直接指向目录**：`resolvePath(dir, ref)` 若 `os.Stat` 为目录（`info.IsDir()`），直接构造 `&Skill{Kind: "Skill", Metadata: core.Metadata{Name: name}, Path: resolved, SourcePath: resolved}`；若为 YAML 文件则按原逻辑解析。
   - `Model` 新增 `Params ModelParams `yaml:"params,omitempty"``（含 `Temperature *float64`、`MaxTokens int`），并允许 `Model` 不写 `Provider`（只要写了 `Protocol` + `BaseURL` + `ID`，或者 `Provider` 在 `models.dev` 中存在）。
   - `Loaded.Plan()` 扩展为四重笛卡尔积：`agents × models × skills × mcps`（未配置 `mcp` 轴时默认为 `["none"]`；`mcp != "none"` 时校验必须存在 `agent` 轴）。
   - `computeHash()` 将 `ld.MCPs` 纳入 config hash 计算。
   - `verifyLocalLock()` 修复：只校验 `benchmark.yaml` 所在目录中已在 `b.Lock.Local` 记录的文件是否被修改或缺失（移除 `not in lock: extra` 报错，避免用户在同目录新建 `eval.yaml` 时报错）。
   - `TemplateData` 新增：
     ```go
     Turn      int
     SessionID string
     Input     string
     MCP       struct {
         Name       string
         URL        string
         ConfigPath string
     }
     ```
   - `AnswerSpec` 新增 `Pattern string `yaml:"pattern,omitempty"``：
     - 在 `validateBenchmark` 中，`answer.extract` 允许 `"boxed"`、`"answer_line"`、`"last_integer"`、`"choice"`、`"regex"`（当 `extract == "regex"` 时要求 `answer.pattern != ""` 且能通过 `regexp.Compile`）。
     - 在 `internal/answer/answer.go` 中新增 `ExtractWithPattern(extract, fallback, pattern, text string) string`（保持原 `Extract(extract, fallback, text)` 签名兼容），当策略为 `"regex"` 时用 `pattern` 匹配 `text`，若有捕获组（`len(m) > 1`）则返回 `m[1]`，否则返回 `m[0]`。
3. **修改 `internal/drivers/model.go`**：
   - 移除从 `rc.Case.Expected` 读取 `temperature` / `max_tokens` 的反模式，改为从 `rc.Model.Temperature` / `rc.Model.Output` 读取（`drivers.ModelTarget` 新增 `Temperature *float64` 字段，由 `Runner.modelTarget` 从 `Model.Params.Temperature` 和 `Model.Params.MaxTokens` 映射）。
4. **验证与提交**：
   - 为四轴展开、目录直连 Skill、`MCP` YAML 加载与校验、`answer.extract: regex` 编写单元测试。
   - 运行 `./dx check` 并提交：`git commit -m "feat(config): add mcp axis, directory skills, and model params"`

---

### Stage 3（已完成）：实现 `cli` Driver 与内置透明 LLM Proxy

**目标**：让任何外部命令行 Agent 零改造接入，通过环境变量劫持实现 100% 流量录制、Tool Call 提取、Skill 激活检测与 `max_usd` / `max_steps` 硬熔断。

1. **新建 `internal/planes/llmproxy/proxy.go`**：
   - 启动一个绑定在 `127.0.0.1:0` 的 `httptest.Server` 或 `net.Listen("tcp", "127.0.0.1:0")` HTTP Server。
   - 接收配置：`Target *drivers.ModelTarget`、`Session *session.Session`、`TurnFn func() int`、`MaxSteps int`、`MaxUSD float64`、`SkillContent string`（当前安装的 `SKILL.md` 文本摘要，用于激活检测）。
   - 路由处理（兼容 OpenAI `/v1/chat/completions`、Anthropic `/v1/messages`、Google `/v1beta/models/...`）：
     - **熔断检查**：每次收到请求前检查已完成的 LLM 步数 `steps` 和累计 `costUSD`。若超过 `MaxSteps` 或 `MaxUSD`，记录一条 `session.TypeError` 并返回 HTTP `429 Too Many Requests`（body 带明确超限原因），同时调用 `OnLimitExceeded()` 取消子进程 Context。
     - **请求解析与转发**：
       - 解析请求 JSON：提取 `messages` / `contents`。
       - 若请求中带有 `role: "tool"`（OpenAI）或 `tool_result` block（Anthropic），提取 `tool_call_id` 和内容，写入 `session.Record{Type: session.TypeToolResult, ...}`（避免与 MCP Gateway 重复记录同一 ID）。
       - 若 `SkillContent != ""` 且首次在请求消息文本中检测到 `SkillContent` 片段，写入一条 `session.Record{Type: session.TypeToolCall, Attrs: {"gen_ai.tool.name": "load_skill", "gen_ai.skill.name": skillName}}`。
       - 若 `Target.ID != ""` 则将请求 JSON 中的 `"model"` 替换为 `Target.ID`；若 `Target.Temperature != nil` 或 `Target.Output > 0` 则按需补齐默认参数。
       - 记录 `session.TypeModel`（`phase: "request"`）payload。
       - 拼接 `Target.BaseURL` 转发请求，附上 `Target.APIKey` 与 `Target.Headers`。支持普通 JSON 响应与 `text/event-stream`（SSE 流式响应：一边透传给客户端，一边在内存 tee 缓冲完整响应块以提取最终 tool_calls 与 usage）。
     - **响应解析与计费**：
       - 记录 `session.TypeModel`（`phase: "response"`）payload。
       - 从响应（或聚合后的 SSE chunks）提取 `tool_calls`（OpenAI）或 `tool_use`（Anthropic）或 `functionCall`（Google），为每个调用写入 `session.Record{Type: session.TypeToolCall, Span: id, Attrs: {"gen_ai.tool.name": name, "gen_ai.tool.call.id": id, "gen_ai.tool.call.arguments": args}}`。
       - 提取 `input_tokens` / `output_tokens`，累加 `steps++` 和 `costUSD += Target.CostUSD(in, out)`，写入 `session.TypeUsage`。
2. **新建 `internal/drivers/cli.go` 并注册 `drivers.New("cli")`**：
   - 支持单轮与多轮 `rc.Case.CaseTurns()` 循环。
   - 在进入 Turns 循环前：
     - 若配置了 `rc.Case.Setup`，由 runner 在 driver 执行前于 `rc.Workspace` 下依次执行 `sh -c <setup_cmd>`，对所有 driver 生效（该逻辑后续从 cli driver 上移到 runner）。
     - 若 `rc.Model != nil`（且非 mock），启动 `llmproxy.Server`，并将代理环境变量注入子进程 `Env`：
       - `OPENAI_BASE_URL = proxy.OpenAIURL()`
       - `ANTHROPIC_BASE_URL = proxy.AnthropicURL()`
       - `GOOGLE_GEMINI_BASE_URL = proxy.GoogleURL()`
       - `AGORE_EVAL_MODEL_BASE_URL = proxy.BaseURL()`
       - 若对应的 `OPENAI_API_KEY` / `ANTHROPIC_API_KEY` 为空，自动填入占位 token `"agore-proxy"` 以防 CLI 客户端在本地报缺少 Key 错误（真实 Key 由 Proxy 发往上游时注入，或当 Target 就是 mock 时由 Proxy 直接按 `MockStep` 返回模拟响应！**这使 `cli` Agent 也能直接用 `protocol: mock` 跑零 Key 测试！**）。
   - 对每一轮 `turn`（`i + 1`）：
     - 使用包含当前 `Turn: i + 1`、`Input: turn.Input`、`SessionID: rc.ResultID` 的 `TemplateData` 渲染 `Agent.Driver.Command` 与 `Agent.Driver.Env`。
     - 记录 `session.TypeMessage`（`role: "user"`）。
     - 启动子进程（复用 `configureProcessGroup` 与 `killProcessGroup`），`cmd.Dir = rc.Workspace`，捕获 `stdout` 和 `stderr`。
     - 将 `strings.TrimSpace(stdout)` 作为该轮 `final`，记录 `session.TypeMessage`（`role: "assistant"`）及工作区快照 `Workspace.Snapshot`。
   - 汇总 Proxy 统计的 `Usage`（若 Proxy 有流量则以 Proxy 统计的 Token/Steps/Cost 为准）与总耗时 `LatencyMS`。
3. **验证与提交**：
   - 编写 `internal/drivers/cli_test.go` 与 `internal/planes/llmproxy/proxy_test.go`：测试一个模拟 CLI 脚本通过 `OPENAI_BASE_URL` 调用 Proxy（含 Mock 模型和模拟 HTTP 上游）、多轮模板渲染 `{{ .Turn }}` / `{{ .SessionID }}`、Tool Call 轨迹提取以及 `max_steps` / `max_usd` 硬熔断。
   - 运行 `./dx check` 并提交：`git commit -m "feat(driver): add cli driver and transparent llm recording proxy"`

---

### Stage 4（已完成）：实现统一 Remote MCP Gateway（stdio/HTTP → 本地 HTTP MCP）

**目标**：统一管理 MCP Server 生命周期（跨 Turn 保活），将所有 MCP 暴露为本地 HTTP MCP 端点，100% 录制 MCP 工具调用轨迹，并同时支持 `cli` 与 `builtin` Agent。

1. **新建 `internal/planes/mcpgateway/gateway.go`**：
   - 实现标准 JSON-RPC 2.0 MCP 桥接网关（纯标准库 `net/http` + `os/exec` 实现，无需引入沉重的外部依赖）：
   - **后端传输层（Backend Transport）**：
     - `stdioBackend`：通过 `exec.CommandContext` 启动 `mcp.Command`（渲染 `{{ .Workspace }}` 等模板），维护 `stdin` 写入锁与 `stdout` 按行 JSON-RPC 响应分发 map（按 JSON-RPC `id` 路由响应给对应的 HTTP 请求 caller）。**在同一个 Session 的多个 Turn 之间保持进程存活**，`Close()` 时优雅关闭进程组。
     - `httpBackend`：将收到的 JSON-RPC 请求转发给远端 `mcp.URL`（附带 `mcp.Headers`）。
   - **前端 HTTP 服务（Frontend HTTP Endpoint）**：
     - 监听 `http://127.0.0.1:<port>/mcp/<mcp_name>`。
     - 支持 `POST`（Streamable HTTP JSON-RPC：接收单个或批量 JSON-RPC 请求，调用 Backend 并返回 `application/json` 响应）以及 `GET`（兼容 Legacy SSE 握手：发送 `endpoint` 事件指向 POST 地址）。
   - **可观测性拦截（Trajectory Recording）**：
     - 当收到 `method == "tools/call"` 的 JSON-RPC 请求时：
       - 解析 `params.name`（工具名）与 `params.arguments`。
       - 在 `session.jsonl` 记录 `TypeToolCall`：`"gen_ai.tool.name": "mcp:" + mcpName + "/" + toolName`（同时在 `attrs["gen_ai.mcp.server"] = mcpName`、`attrs["gen_ai.mcp.tool"] = toolName` 保留原始名）。
       - 收到 Backend 返回的 JSON-RPC 响应后，记录 `TypeToolResult`（若 `resp.Error != nil` 或 `result.isError == true` 则 `Status = "error"`，否则 `"ok"`）及 `DurMS`。
2. **接入 `cli` 与 `builtin` 执行流**：
   - 在 `runner.go` / `agentsession` 中，当 `cell.MCP != "" && cell.MCP != "none"` 时：
     - 启动或获取 `mcpgateway.Endpoint`（若 `mcp.Lifecycle == "run"` 则在 `Runner` 级缓存复用；默认 `"session"` 级在 `runOne` 内创建并 `defer Close()`）。
     - 在 Workspace 下生成 MCP 配置文件（默认 `<workspace>/.mcp.json`，若 `agent.MCP != nil && agent.MCP.Config != ""` 则使用该相对路径）：
       ```json
       {
         "mcpServers": {
           "<mcp_name>": {
             "type": "http",
             "url": "http://127.0.0.1:<port>/mcp/<mcp_name>"
           }
         }
       }
       ```
     - 向 `Env` 注入 `AGORE_EVAL_MCP=<mcp_name>`、`AGORE_EVAL_MCP_URL=<url>`、`AGORE_EVAL_MCP_CONFIG=<config_abs_path>`（以及 `agent.MCP.Env` 若配置）。
   - 在 `internal/agentruntime/runtime.go`（`builtin` Agent）中：
     - 当存在 `MCPURL` 时，在 `buildTools` 中向 MCP Gateway 发送 `initialize` 与 `tools/list`，将返回的每个 MCP tool 动态包装为 ADK `tool.Tool`（调用时发送 `tools/call` 到 MCP Gateway），从而让 `builtin` Agent 能够直接评测任何 MCP Server！
3. **验证与提交**：
   - 编写一个 30 行 Go 测试辅助脚本作为 mock stdio MCP Server（响应 `initialize`、`tools/list`、`tools/call`），测试：
     1. 跨 Turn 保活（Turn 1 调用 `set_value`，Turn 2 调用 `get_value` 验证进程未重启、内存状态保留）；
     2. `session.jsonl` 准确记录了 `mcp:<server>/<tool>` 的 `tool.call` 与 `tool.result`；
     3. `builtin` 与 `cli` Agent 均可调用该 MCP。
   - 运行 `./dx check` 并提交：`git commit -m "feat(mcp): add unified remote mcp gateway for stdio and http servers"`

---

### Stage 5（已完成）：精简 Scorers、升级 Trajectory 匹配与 `command` 判分器

**目标**：消除污染 `mean_score` 的冗余判分器，打通自定义 Scorer 与 Trajectory 模式匹配。

1. **精简与归并内置 Scorer（`internal/graders/validate.go` & `graders.go`）**：
   - **移除** `max_usd`、`max_steps`、`max_latency` 三个 Scorer（从 `known` 中删除，并在 `ValidateSpec` 中对这三个名字给出清晰报错提示：`"grader %q was removed; use agent.limits or metrics/ci gate instead"`）。
   - **新增** 统一文件判分器 `ref: file`：
     - `args.path`（必填）：检查文件存在；
     - `args.contains`（可选）：检查文件包含子串；
     - `args.equals`（可选）：检查文件 trim 后全等；
     - `args.regex`（可选）：检查文件内容匹配正则。
     - （保留 `file_exists`、`file_contains`、`file_equals`、`contains` 作为兼容别名转发到 `file` 和 `regex`/子串逻辑，确保旧示例不坏，但文档主推 6 个核心 Scorer：`exact`、`regex`、`file`、`trajectory`、`llm_judge`、`command`）。
   - **Scorer 自定义 `id`**：
     - `RunSpecs` 生成的 `core.Score.GraderID` 改为使用 `spec.SpecID()`（即优先使用 `spec.ID`，未设置时使用 `spec.Ref`；若同一 Benchmark 中有多个相同 `SpecID()`，在 `validateBenchmark` 中报错要求显式指定 `id`）。
2. **升级 `trajectory` 匹配器（`internal/trajectory/trajectory.go`）**：
   - **工具名匹配**：若 `expected.Tool` 为 `"query"`，既匹配 `"query"`，也匹配 `"mcp:<any>/query"`；若 `expected.Tool` 为 `"mcp:sqlite/query"`，则精确匹配该 MCP 工具。
   - **参数默认子集匹配（Subset Match）+ 算子**：
     - 修改 `callEqual` / `matchArgs(expected, actual map[string]any) bool`：
     - 若 `len(expected) == 0`，只要工具名匹配即视为通过！
     - 遍历 `expected` 中的每个 `k, expVal`：只检查 `actual[k]` 是否满足 `expVal`（忽略 `actual` 中多出的其它默认参数）。
     - 若 `expVal` 是字符串：
       - 以 `"$contains:"` 开头 → 检查 `fmt.Sprint(actual[k])` 是否包含后缀子串；
       - 以 `"$regex:"` 开头 → 检查 `fmt.Sprint(actual[k])` 是否匹配后缀正则表达式；
       - 否则按归一化值相等比较。
   - **支持 `args.forbidden`（禁用工具列表）**：
     - 在 `gradeTrajectory` 中读取 `forbidden := argStrings(args, "forbidden")`。若实际调用轨迹中出现了任何命中 `forbidden` 的工具，直接判定 `score.Value = 0, score.Label = "fail"` 并在 `Rationale` 中指明违规调用的工具名。
3. **升级 `command` 判分器（`internal/graders/graders.go`）**：
   - 在 `commandRequest` 中新增字段：
     ```go
     Trajectory []core.ToolCall `json:"trajectory,omitempty"`
     Usage      core.Usage      `json:"usage"`
     ```
     并在 `runCommand` 中填入 `trajectory.ToolCalls(gc.Trajectory)` 和 `gc.Usage`。
   - **支持零 JSON 的 Exit Code 模式**：
     - 当命令执行退出码为 0，且 `stdout` 为空或不是以 `{` 开头的 JSON 时，直接判定为 **`Value = 1.0, Label = "pass", Rationale = "command exited with 0"`**！
     - 当命令执行返回非 0 退出码（且非超时）时，不再把整个 Result 标为 `StatusError`，而是判定为 **`Value = 0.0, Label = "fail"`**，并将 `stderr`（或 `stdout`）前 500 字符作为 `Rationale`！（只有命令启动失败如二进制不存在或超时，才返回 `error`）。
4. **升级 `llm_judge`（`internal/graders/llm.go`）**：
   - 支持在 `args.model` 中指定模型（如 `openai/gpt-4o-mini` 或 `anthropic/claude-3-5-haiku-latest`），通过 `GradeContext` 传入的 `Catalog` 解析协议与端点，复用 `drivers.Model` 的多协议调用能力（OpenAI / Anthropic / Google），不再硬编码只支持 OpenAI。
5. **验证与提交**：
   - 更新 `internal/graders/graders_test.go` 与 `internal/trajectory/trajectory_test.go`，覆盖子集参数匹配、`$regex:` / `$contains:`、`forbidden` 工具、MCP 工具名匹配、`command` Exit Code 模式与 `trajectory` JSON 注入。
   - 运行 `./dx check` 并提交：`git commit -m "feat(graders): refine 6 core scorers, subset trajectory matching, and exit-code command grader"`

---

### Stage 6（已完成）：100 分制展示层、`pass@k` / `pass^k` 统计指标与自定义 `scorer.<id>` 指标

**目标**：对齐业界 100 分制榜单视觉习惯，补齐多试验可靠性指标，打通自定义指标与 Cell 级 CI Gate。

1. **新增 `pass@k` 与 `pass^k` 计算（`internal/report/report.go`）**：
   - `Totals` 结构体新增：
     ```go
     PassAtK  float64 `json:"pass_at_k"`
     PassHatK float64 `json:"pass_hat_k"`
     ```
   - 在 `aggregate(results, scorers)` 中按 `CaseID` 分组统计每个 Case 的总有效试验数 $n_i$ 与通过次数 $c_i$：
     - `pass@k`（在该 Cell 下每个 Case 至少通过 1 次的比率）：对每个 Case，若 $c_i \ge 1$ 则计 1.0，否则 0.0，对所有 Case 求均值。
     - `pass^k`（在该 Cell 下每个 Case 所有试验全部通过的比率 / $\hat{p}^k$）：对每个 Case，计算 $(c_i / n_i)^k$（或当 $n_i = k$ 且全部通过 $c_i == n_i$ 时计 1.0，通用无偏估计采用 $\hat{p}_i^k = (c_i/n_i)^k$），对所有 Case 求均值。
2. **打通自定义 `scorer.<id>` 指标（`internal/config/config.go` & `internal/report/report.go`）**：
   - `supportedMetrics` 收敛为：`pass_rate`、`pass@k`、`pass^k`、`mean_score`、`cost_usd`、`latency_ms`、`error_rate`。
   - `ValidateMetric(metric)` 同时允许任何以 `"scorer."` 开头的指标（如 `scorer.unit_test`），并在 `validateBenchmark` 中校验 `<id>` 必须在 `b.Scorers` 的 `SpecID()` 列表中存在！
   - 在 `report.go` 中新增 `CellMetricValue(metric string, cs CellSummary) string`：当 `metric` 为 `scorer.<id>` 时，读取 `cs.Scorers[id].Mean` 并格式化。
3. **展示层全面升级为 100 分制（保留底层 JSON `[0, 1]` 不变）**：
   - 修改 `report.MetricValue`：
     - `"mean_score"` → `fmt.Sprintf("%.1f", t.MeanScore*100)`（例如 `0.656` 显示为 `65.6`）
     - `"pass_rate"` → `fmt.Sprintf("%.1f%%", t.PassRate*100)`
     - `"pass@k"` → `fmt.Sprintf("%.1f%%", t.PassAtK*100)`
     - `"pass^k"` → `fmt.Sprintf("%.1f%%", t.PassHatK*100)`
     - `"error_rate"` → `fmt.Sprintf("%.1f%%", t.ErrorRate*100)`
     - `"scorer.<id>"` → `fmt.Sprintf("%.1f", ss.Mean*100)`
   - **逐文件精确修改清单（确保无遗漏）**：
     - `internal/report/report.go`：
       - 第 294 行 `writeScorers`：`ss.Mean` 从 `%.3f` 改为 `%.1f`（值传入 `ss.Mean*100`）；
       - 第 345、351 行 `caseCellStat.display()`：`mean` 从 `%.3f` 改为 `%.1f`（值传入 `mean*100`）；
       - 第 454 行 `writeDetails`：`v` 从 `%.3f` 改为 `%.1f`（值传入 `v*100`）；
       - 第 471 行 `writeDetails` scores 表：`score.Value` 从 `%.3f` 改为 `%.1f`（值传入 `score.Value*100`）；
       - 第 738 行 `htmlTemplate` Scorers 表：`{{ printf "%.3f" $ss.Mean }}` 改为 `{{ printf "%.1f" (pct $ss.Mean) }}`；
       - 第 856 行 `scoreDetails`（JUnit）：`s.Value` 保持或改为 `%.1f`（同步更新 `report_test.go`）。
     - `internal/ci/render.go`：
       - 第 175-176 行 `RenderComment`：`| %s | %d | %s | %.3f |` 改为 `| %s | %d | %s | %.1f |`，值传入 `cell.Totals.MeanScore*100`（同步更新 `internal/ci/render_test.go`）。
     - `internal/cli/tui_overview.go`：
       - 第 447-449 行 `formatScore(score float64)`：从 `fmt.Sprintf("%.3f", score)` 改为 `fmt.Sprintf("%.1f", score*100)`；
       - 第 204-213 行 `variableAxes`：在 `SKILL` 之后追加 `{"MCP", func(c core.Cell) string { if c.MCP == "" || c.MCP == "none" { return "-" }; return c.MCP }}`。
     - `internal/cli/tui_report.go`：
       - 第 146 行 `explorerRow`：`fmt.Sprintf("%.3f", resultMeanScore(r))` 改为 `fmt.Sprintf("%.1f", resultMeanScore(r)*100)`；
       - 第 289 行 `resultSummary`：`得分 %.3f` 改为 `得分 %.1f`（值传入 `resultMeanScore(r)*100`）。
     - `internal/cli/tui_detail.go`：
       - 第 274 行 `sidePanel`：`{"mean_score", fmt.Sprintf("%.3f", t.MeanScore)}` 改为 `{"mean_score", fmt.Sprintf("%.1f", t.MeanScore*100)}`。
     - `internal/cli/tui_detail_case.go`：
       - 第 124 行 `caseFacts`：`%.3f` 改为 `%.1f`（`resultMeanScore(r)*100`）；
       - 第 265 行 `trajVerdict`：`score %.2f` 改为 `score %.1f`（`sc.Value*100`）；
       - 第 333 行 `scoreRows`：`fmt.Sprintf("%.3f", sc.Value)` 改为 `fmt.Sprintf("%.1f", sc.Value*100)`；
       - 第 364 行 `scoreDetail`：`%.3f` 改为 `%.1f`（`sc.Value*100`）。
     - `internal/cli/tui_detail_cell.go`：
       - 第 81、85 行 `cellSummaryBody`：`%.3f` 改为 `%.1f`（值 `*100`）；
       - 第 109 行 `cellScoreRows`：`fmt.Sprintf("%.3f", ss.Mean)` 改为 `fmt.Sprintf("%.1f", ss.Mean*100)`；
       - 第 135 行 `cellScoreDetail`：`%.3f` 改为 `%.1f`（`sc.Value*100`）。
4. **升级 `ci gate` 支持 Cell 过滤与 `scorer.<id>`（`internal/ci/policy.go` & `internal/cli/ci.go`）**：
   - `Rule` 新增 `Cell string `yaml:"cell,omitempty"``。
   - 新增 `EvaluateSummary(p *Policy, summary *report.Summary) (*GateResult, error)`（保留 `Evaluate(p *Policy, totals report.Totals)` 兼容现有单测）：
     - 当 `rule.Cell == ""` 时，针对 `summary.Total`（若 `rule.Metric` 是 `scorer.<id>` 则对所有 Cell 中该 Scorer 的均值求平均）进行判定；
     - 当 `rule.Cell != ""` 时，在 `summary.Cells` 中查找 `c.CellLabel == rule.Cell || strings.Contains(c.CellLabel, rule.Cell)` 的 Cell 进行判定；
     - `metricValue` 支持 `"pass@k"` / `"pass_at_k"`（返回 `t.PassAtK`）、`"pass^k"` / `"pass_hat_k"`（返回 `t.PassHatK`）以及 `"scorer.<id>"`（返回对应 Scorer 的 `Mean`）。
     - 注意：Gate 策略配置文件（`gate.yaml`）中的阈值对比：对于 `mean_score` 或 `scorer.<id>`，若用户写的 `value > 1.0`（如 `65.0`），可自动按百分制与 `got * 100` 比较，若 `value <= 1.0`（如 `0.65`）则按 `[0, 1]` 比较，做到两种写法无缝兼容！
   - 在 `internal/cli/ci.go:94` 中将 `ci.Evaluate(p, summary.Total)` 替换为 `ci.EvaluateSummary(p, summary)`。
5. **验证与提交**：
   - 更新 `internal/report/report_test.go`、`internal/cli/tui_*_test.go`、`internal/ci/policy_test.go`。
   - 运行 `./dx check` 并提交：`git commit -m "feat(report): unify 100-point display scale, add pass@k/pass^k and custom scorer metrics"`

---

### Stage 7（已完成）：更新示例（Examples）、`init` 脚手架与 `inspect` 检查器

**目标**：让所有自带示例展示最新最佳实践，并提供开箱即用的 MCP 评测示例。

1. **更新 `internal/cli/inspect.go` 与 `internal/inspect/`**：
   - `internal/inspect/model.go` 的 `ConfigInfo` 新增 `MCPs []string `json:"mcps,omitempty"``。
   - `internal/cli/inspect.go` 的 `fillInspectEnvironment` 中新增 `MCPs: axisList(ev.Base.MCP, ev.Matrix.MCP)`。
   - `internal/inspect/text.go` 的 `matrixSummary` 中，当 `len(c.MCPs) > 0` 时追加 `"mcp=" + strings.Join(c.MCPs, ",")`。
2. **更新现有 `examples/`**：
   - 移除 `examples/model/provider-openai.yaml`（将其 `base_url` / `protocol` / `api_key_env` 合并入 `examples/model/model-gpt-4o-mini.yaml`，并从 `examples/model/eval.yaml` 中移除 `providers:` 块）。
   - 对于 `examples/tiny-mmlu` 和 `examples/matharena-apex`：由于带有 `benchmark.lock.json`，**切勿修改这两个目录下的 `benchmark.yaml` 和 `grader/`**；可以将 `provider-deepseek.yaml` 的内容合并入 `model-deepseek-flash.yaml` 并从 `eval.yaml` 移除 `providers:` 块（`benchmark.lock.json` 只锁了 `benchmark.yaml` 和 `grader/`，不锁 `eval.yaml` 和 `model-*.yaml`）。
   - 移除 `examples/skill/skill-pdf.yaml`，在 `examples/skill/eval.yaml` 中直接写 `skills: {pdf: ./skills/pdf}`。
   - 新增 `examples/mcp/`：包含一个最小可运行的 MCP 评测示例（`eval.yaml`、`agent.yaml`、`model.yaml`、`mcp.yaml`、`benchmark.yaml`），使用零 Key `mock` 模型即可通过 `./dx inspect examples/mcp/eval.yaml` 与 `./dx eval eval examples/mcp/eval.yaml` 验证完整闭环。
3. **验证与提交**：
   - 对 `examples/*/eval.yaml` 全部运行 `./dx inspect <file>` 确保 100% 通过。
   - 对所有零 Key 示例（`trajectory`、`data`、`skill`、`workspace`、`mcp`）执行 `./dx eval eval <file> --quiet` 验证运行通过。
   - 运行 `./dx check` 并提交：`git commit -m "refactor(examples): migrate examples to v2 schema and add mcp evaluation example"`

---

### Stage 8（已完成）：同步更新文档站与 CHANGELOG

**目标**：保持文档与代码 100% 同步，通过 `./dx docs-build`。

1. **必须遵守 `AGENTS.md` 文档红线**：
   - 正文严禁使用中文分号（`；`）与破折号（`——`）。
   - 用户文档（`website/content/docs/zh/user/`）不出现 `./dx`、`./bin` 或内部存储布局（`runs/`、`sessions/` 放贡献者文档）。
   - 参考文档逐项对齐新代码（5 种定义、4 个轴、`builtin`/`cli` 双驱动、LLM Proxy 与 MCP Gateway、6 个 Scorer、6 个核心 Metric + `scorer.<id>`、100 分制展示）。
2. **更新 `CHANGELOG.md`、`README.md` 与 `docs/agent-eval-plan.md`**。
3. **验证与提交**：
   - 运行 `./dx check` 与 `./dx docs-build`。
   - 提交：`git commit -m "docs: update documentation for 4-axis mcp eval, cli driver, and dual gateways"`
