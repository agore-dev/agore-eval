# Agore Eval

<p align="center">
  <a href="https://github.com/agore-dev/agore-eval/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/agore-dev/agore-eval/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/agore-dev/agore-eval/releases"><img alt="Release" src="https://img.shields.io/github/v/release/agore-dev/agore-eval"></a>
  <a href="https://github.com/agore-dev/agore-eval/blob/main/go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/agore-dev/agore-eval"></a>
  <a href="https://github.com/agore-dev/agore-eval/blob/main/LICENSE"><img alt="License" src="https://img.shields.io/github/license/agore-dev/agore-eval"></a>
  <a href="https://github.com/agore-dev/agore-eval/actions/workflows/codeql.yml"><img alt="CodeQL" src="https://github.com/agore-dev/agore-eval/actions/workflows/codeql.yml/badge.svg"></a>
</p>

<p align="center"><a href="./README.md">English</a> · <a href="./README.zh-CN.md">简体中文</a></p>

黑盒评测 Agent、Model、Skill 与 MCP：用一个可复用的 Benchmark，把四个轴组成矩阵逐格运行，按统一评分器打分，并保存可复现的评测运行。

![Agore Eval 终端演示](demo/demo.gif)

<!-- 重新录制：./dx demo（vhs 脚本 demo/demo.tape，依赖说明见 demo/README.md） -->

文档站：[`docs/`](docs/)（Fumadocs，中英文双语）
文档：[English](https://eval.agore.dev/en/docs) · [中文](https://eval.agore.dev/zh/docs) · 快速开始：[中文](https://eval.agore.dev/zh/docs/quickstart) · [English](https://eval.agore.dev/en/docs/quickstart) · 参与贡献：[中文](https://eval.agore.dev/zh/docs/contributing/dev-setup) · [English](https://eval.agore.dev/en/docs/contributing/dev-setup)

## 核心模型

采用无兼容包袱的极简单文件 YAML，把评测协议与受测对象分开：

- **Evaluation**：顶层 `name`、`agents`、`models`、`skills`、`mcps`、`benchmark`、`trials`，用 `base` 固定维度、`matrix` 展开维度。维度有 `agent`、`model`、`skill`、`mcp`。
- **定义**：`agents`、`models`、`skills`、`mcps` 与 `benchmark` 支持直接内联映射或相对文件引用（Skill 直接指向含 `SKILL.md` 的目录）。
- **执行路径**：有 `agent` 维度时由 Agent 执行，否则由 Model 执行。`skill` 或 `mcp` 不是 `none` 时必须配置 Agent。
- **双 Agent 驱动**：`builtin` 原生 ReAct 循环与 `cli` 外部命令行 Agent，共享统一协议客户端。
- **双网关**：LLM Proxy 录制 `cli` Agent 模型流量并实时执行 `max_steps`/`max_usd` 熔断；MCP Gateway 托管标准 Streamable HTTP 的 stdio 与 HTTP 后端并录制工具调用。
- **统一 `internal/llm`**：纯 `net/http` 实现 OpenAI 兼容、Anthropic Messages、Google Gemini 三种协议与唯一的脚本化 `mock` 后端。

```yaml
name: mcp-skill-matrix
trials: 1
agents:
  solver:
    driver: builtin
    tools: [read_file, write_file, list_dir, shell]
    limits:
      max_steps: 12
      max_usd: 0.50
models:
  mini: models.dev:openai/gpt-4o-mini
  mock:
    protocol: mock
    script:
      - text: "final answer"
skills:
  pdf: ./skills/pdf
mcps:
  memory: ./mcp.yaml
benchmark: ./benchmark.yaml
base:
  agent: solver
matrix:
  model: [mini]
  skill: [none, pdf]
  mcp: [none, memory]
```

## 快速开始

```bash
# 安装
brew install --cask agore-dev/tap/agore-eval

# 生成可运行的极简单文件 Evaluation，并跑通 inspect → eval → report
agore-eval init
agore-eval inspect eval.yaml
agore-eval eval eval.yaml
agore-eval report latest --format html -o report.html
```

`init` 在当前目录生成单个极简 `eval.yaml`，内联 Agent、Model 与 Benchmark 定义。默认 Agent 使用 `builtin` driver，默认模型是脚本化 `mock`。它走完整 Agent 循环（prompt → LLM → tool call → tool result → final），但不需要 API Key 或外部 Agent。`eval` 会在每个运行目录自动写入 `report.html`、`report.md` 与 `summary.json`。HTML 报告默认采用 shadcn/ui + Recharts 单文件分析看板（源码见 [`web/report/`](web/report/README.md)），支持全局联动筛选、Cell 对比、Case × Cell 矩阵与多 Trial 下钻。

更多可运行示例见下文[示例](#示例)。完整上手路径见[快速开始](docs/content/docs/zh/quickstart.mdx)。

## CLI

```text
agore-eval
├── init                                  # 生成可运行的初始 Evaluation
├── inspect <evaluation.yaml>             # 检查环境与校验结果
├── eval <evaluation.yaml> [flags]        # 运行评测并保存结果
├── report <run-id|run-dir|latest> [--format md|html|json|junit] [-o FILE]
├── ci
│   ├── gate [run]                        # 按 gate policy 判定并上报 Check Run
│   └── comment [run]                     # 创建或更新 PR 评论
├── benchmark
│   └── sync [--offline] [--apply] <path> # 检查或重封 benchmark.lock.json
├── models
│   ├── show [query] [--provider ID] [--limit N]
│   └── refresh
├── completion [bash|zsh|fish|powershell] # 生成 shell 补全脚本
└── version
```

`eval` 参数：

| 参数 | 默认 | 说明 |
|---|---|---|
| `--concurrency` | CPU 数，最多 8 | 并行结果数。 |
| `--trials` | Evaluation 的 `trials` | 覆盖重复次数。 |
| `--filter` | 空 | 正则匹配 case ID 或 tags。 |
| `--limit` | `0` | 过滤后只运行前 N 个 case。 |
| `--replay` | 空 | 用已有 run 的录制结果重新评分，不执行受测对象。 |
| `--offline` | `false` | 只用缓存目录。没有缓存时自定义 Model 仍可运行。 |
| `--keep-workspace` | `false` | 保留 case 工作目录。 |
| `--quiet` | `false` | 不打印逐条进度。 |

全局参数：`--out` 与 `--no-color`。`eval` 即使有 case 失败也以 0 退出，CI 判定交给 `ci gate`。TTY 下 `eval` 显示行内 Charm v2 进度（旋转指示、进度条、按 Cell 表格），非 TTY 或 `--quiet` 下降级为 stderr 单行纯文本。执行层错误退出 1，参数或配置错误退出 2。

## 内置能力

- **Agent drivers**：`builtin` 内置 Agent 与 `cli` 外部命令行 Agent。
- **LLM Proxy**：录制 `cli` Agent 的模型请求、响应、工具调用与用量，实时执行 `max_steps` 与 `max_usd`。
- **MCP Gateway**：stdio 与 HTTP MCP Server 统一暴露为本地 HTTP 端点，支持 `session` 与 `run` 生命周期。
- **Model 协议**：OpenAI（含兼容端点）、Anthropic Messages、Google Generative Language 与 mock。
- **Model 解析优先级**：Model 显式字段 → models.dev → 报错。
- **Scorers**：`exact`、`regex`、`file`、`trajectory`、`llm_judge`、`command`。`trajectory` 支持子集参数匹配、`$contains:`、`$regex:` 与 `forbidden`。
- **Metrics**：`pass_rate`、`pass@k`、`pass^k`、`mean_score`、`cost_usd`、`latency_ms`、`error_rate` 与 `scorer.<id>`。展示层使用 100 分制。
- **数据驱动**：本地 JSONL 或 HuggingFace datasets-server，`{{ .Row }}` / `{{ .RowIndex }}` 展开成 cases。
- **模板**：Agent `command`、`env` 与 Scorer `args` 支持 `{{ .Case }}`、`{{ .Model }}`、`{{ .Skill }}`、`{{ .MCP }}`、`{{ .Cell }}` 等上下文。
- **报告**：Markdown、HTML、JSON、JUnit。JSON 保留 `[0,1]` 原始值，供脚本判定。
- **models.dev**：`models refresh` 与 `models show`，缓存 24 小时，离线可复用。

## 示例

| 目录 | 内容 |
|---|---|
| [`examples/tiny-mmlu`](examples/tiny-mmlu) | **推荐默认演示**：tinyMMLU 100 题，单次约 $0.03 off-peak 或 $0.06 peak |
| [`examples/model`](examples/model) | 自定义 Model 与内联网关参数，Model 评测 |
| [`examples/data`](examples/data) | 本地 JSONL 展开 cases |
| [`examples/skill`](examples/skill) | Skill 目录安装与 `SKILL_DIR` 注入 |
| [`examples/mcp`](examples/mcp) | stdio MCP Server、跨轮次调用与 MCP 工具轨迹 |
| [`examples/trajectory`](examples/trajectory) | 多轮 case + 工具轨迹匹配，零成本 |
| [`examples/workspace`](examples/workspace) | 文件 workspace 与轨迹匹配 |
| [`examples/matharena-apex`](examples/matharena-apex) | MathArena Apex 2025：12 道极难题 |
| [`examples/github-actions`](examples/github-actions) | GitHub Actions 工作流模板（CI 示例，不是可运行的 Evaluation） |

## 从源码开发

所有工程命令经根目录 `./dx` 执行。工具链由 [mise](https://mise.jdx.dev) 按 `mise.toml` 供给。

```bash
curl https://mise.run | sh

./dx build
./dx inspect examples/trajectory/eval.yaml
./dx eval eval examples/mcp/eval.yaml
./dx report latest
./dx models show openai
./dx check          # vet + test + build
./dx release-check  # 发布前检查（含文档、示例、lock、skills）
./dx docs-dev       # http://localhost:3000
```

提交纪律见 [`AGENTS.md`](AGENTS.md)：只允许本地提交，推送与发布由维护者执行。

## 许可

Apache License 2.0，详见 [`LICENSE`](LICENSE)。
