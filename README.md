# Agore Eval

黑盒评测 Model 与 Agent：用一个可复用的 Benchmark，把 Agent、Model、Skill 组成矩阵逐格运行，按统一 Scorer 打分，并保存可复现的 run 产物。

![Agore Eval 终端演示](demo/demo.gif)

<!-- 重新录制：./dx demo（vhs 脚本 demo/demo.tape，依赖说明见 demo/README.md） -->

文档站：[`website/`](website/)（Fumadocs，中文默认）
用户文档：[`/docs/user`](website/content/docs/zh/user) · 贡献者文档：[`/docs/contributor`](website/content/docs/zh/contributor)

## 核心模型

v2 把“怎么测”和“测谁”分开：

- **Benchmark**：`data + cases + scorers + metrics`，只描述评测协议，不绑定执行主体。
- **Evaluation**：用 `base` 固定轴、`matrix` 声明变量轴；轴只有 `agent`、`model`、`skill`，`base.benchmark` 固定。
- **执行路径**：有 `agent` 轴时由 Agent 执行，否则由 Model 执行；`skill` 不是 `none` 时必须配置 Agent。
- **定义复用**：`definitions` 引用 `Provider`、`Agent`、`Model`、`Skill`、`Benchmark` 文件；Model/Provider 也可直接引用 `models.dev:provider/model`。

```yaml
apiVersion: agore-eval/v2
kind: Evaluation
metadata:
  name: pdf-skill-matrix
definitions:
  agents: {pi: ./agent-pi.yaml}
  models: {mini: models.dev:openai/gpt-4o-mini}
  skills: {pdf: ./skill-pdf.yaml}
  benchmarks: {pdf-tasks: ./benchmark.yaml}
base:
  benchmark: pdf-tasks
  agent: pi
matrix:
  model: [mini]
  skill: [none, pdf]
trials: 1
```

## 快速开始

```bash
# 安装（需要 Go 1.26.10+）
go install github.com/agore-dev/agore-eval/cmd/agore-eval@latest

# 生成可运行的初始 Evaluation，并跑通校验 → 运行 → 报告
agore-eval init
agore-eval inspect eval.yaml
agore-eval eval eval.yaml
agore-eval report latest
```

`init` 在当前目录生成 `eval.yaml`、`agent-builtin.yaml`、`model-mock.yaml`、`benchmark.yaml`：默认 Agent 是内置的 `agore-eval`，默认模型是脚本化 `mock`。它走完整的 Agent 循环（prompt → LLM → tool call → tool result → final），但不需要 API Key 或外部 Agent。`eval` 会把 run 写到 `runs/<run-id>/`：`run.json`、`results.jsonl`、`sessions/`、`summary.json`、`report.md`；完整会话与 workspace 在 `sessions/<session-id>/`。

更多可运行示例见下文[示例](#示例)；完整上手路径见[用户教程](website/content/docs/zh/user/tutorials/first-eval.mdx)。

## CLI

```text
agore-eval
├── init                                  # 生成可运行的初始 Evaluation
├── inspect <evaluation.yaml>             # 检查环境与校验结果
├── eval <evaluation.yaml> [--concurrency N] [--trials N] [--filter REGEXP] [--limit N]
├── report <run-id|run-dir|latest> [--format md|html|json|junit] [-o FILE]
├── ci
│   ├── gate [run]                        # 按 gate policy 判定并上报 Check Run
│   └── comment [run]                     # 创建或更新 PR 评论
├── models
│   ├── show [query] [--provider ID] [--limit N]
│   └── refresh
└── version
```

全局参数：`--out runs`、`--no-color`。`eval` 即使有 case 失败也以 0 退出；CI 判定交给 `ci gate`。执行层错误退出 1，参数/配置错误退出 2。

## 内置能力

- **Drivers**：`acp` 多轮协议、`builtin` 内置 Agent；Docker 是可选 sandbox。评测 Model 使用独立的 `model` 路径。
- **内置 Agent**：`agore-eval`，支持 workspace 文件工具与 Skill；首次脚手架使用 `mock` 模型。
- **Model 协议**：OpenAI（含兼容端点）、Anthropic Messages、Google Generative Language。
- **Model 解析优先级**：显式 Model 字段 → Provider 定义 → models.dev → 报错。
- **Scorers**：exact、contains、regex、file_exists、file_contains、file_equals、command、trajectory、max_usd、max_steps、max_latency、llm_judge。
- **数据驱动**：本地 JSONL 或 HuggingFace datasets-server；`{{ .Row }}` / `{{ .RowIndex }}` 展开成 cases。
- **模板**：Agent `driver.command`/`driver.env` 与 Scorer `args` 支持 `{{ .Case }}`、`{{ .Model }}`、`{{ .Skill }}`、`{{ .Cell }}` 等上下文。
- **报告**：Markdown、HTML、JSON、JUnit；`summary.json` 可直接被脚本消费。
- **models.dev**：`models refresh` / `models show`，缓存 24 小时，离线可复用。

## 示例

| 目录 | 内容 |
|---|---|
| [`examples/tiny-mmlu`](examples/tiny-mmlu) | **推荐默认演示**：tinyMMLU 100 题，单次约 $0.03 off-peak / $0.06 peak |
| [`examples/model`](examples/model) | 自定义 Provider/Model，Model 评测 |
| [`examples/data`](examples/data) | 本地 JSONL 展开 cases |
| [`examples/skill`](examples/skill) | Skill 安装与 `SKILL_DIR` 注入 |
| [`examples/trajectory`](examples/trajectory) | 多轮 case + 工具轨迹匹配，零成本 |
| [`examples/matharena-apex`](examples/matharena-apex) | MathArena Apex 2025：12 道极难题 |

## 从源码开发

所有工程命令经根目录 `./dx` 执行；工具链由 [mise](https://mise.jdx.dev) 按 `mise.toml` 供给。

```bash
curl https://mise.run | sh

./dx build
./dx inspect examples/trajectory/eval.yaml
./dx eval examples/trajectory/eval.yaml
./dx report latest
./dx models show openai
./dx check          # vet + test + build
./dx release-check  # 发布前检查（含文档、示例、lock、skills）
./dx docs-dev       # http://localhost:3000
```

提交纪律见 [`AGENTS.md`](AGENTS.md)：只允许本地提交，推送与发布由维护者执行。

## 许可

见 [`LICENSE`](LICENSE)。
