# MathArena Apex 2025

用真实的 [MathArena Apex 2025](https://matharena.ai/apex/) 数据集评测内置 `agore-eval` Agent，模型为 DeepSeek-V4.1-Flash，判分复用 MathArena 自己的答案解析与 sympy 等价判定。

- 数据：HuggingFace [`MathArena/apex_2025`](https://huggingface.co/datasets/MathArena/apex_2025)，12 题
- Agent：`driver.kind: builtin`，名称 `agore-eval`
- 模型：`deepseek-flash`，OpenAI 兼容协议
- 评分：`\boxed{}` 抽取 + `benchmark/vendor` 中的 MathArena parser
- 固定：`benchmark.lock.json` 记录数据 revision、行 hash、上游 parser commit、本地 grader hash
- 运行次数：`trials: 16`，与 MathArena 官方平均成功率口径一致

## 数据集

2026-11-24 通过 HuggingFace datasets-server 核实：

| 项 | 值 |
|---|---|
| 行数 | 12 |
| 列 | `problem_idx`、`answer`、`source`、`problem` |
| split | `train` |
| 原始 / parquet 大小 | 7,291 B |
| 题干总字符数 | 4,878 |
| 标准答案总字符数 | 85 |

12 题来源：

| # | 来源 |
|---|---|
| 1 | All Russian 2025 11.8 |
| 2 | Turkey TST 2025 P5 |
| 3 | SMT 2025 P43 |
| 4 | Serbian MO 2025 P6 |
| 5 | CMM 2025 Individual P10 |
| 6 | ELMO Shortlist 2025 N7 |
| 7 | China TST 2025 P5 |
| 8 | EMCC 2025 Guts P24 |
| 9 | SMT 2025 P8 |
| 10 | SMT 2025 P42 |
| 11 | CMM 2025 Team P7 |
| 12 | IMO 2025 P6 |

`answer` 只进入 `expected` 和 grader，不会出现在模型输入里。

## 文件

```text
examples/matharena-apex/
├── eval.yaml
├── model-deepseek-flash.yaml
├── agent-solver.yaml
├── benchmark.yaml
├── benchmark.lock.json
└── grader/
    ├── apex_grader.py
    ├── pyproject.toml
    ├── uv.lock
    └── vendor/matharena/   # parser.py + parse_manual.py，MIT
```

v2 把模型接入字段直接写在 `model-deepseek-flash.yaml`，不再使用独立的 Provider 文件：

```yaml
provider: deepseek
protocol: openai
id: deepseek-flash
base_url: https://api.deepseek.com
api_key_env: DEEPSEEK_API_KEY
```

`base_url` 可替换为内联网关地址。网关需要额外请求头时，在同一 Model 定义中增加 `headers` 映射。密钥只由 `api_key_env` 指向的环境变量提供。

`grader/vendor` 只复制 MathArena 的答案解析代码，不安装它完整的 vLLM/CUDA 依赖。首次运行 `uv run --project grader` 会创建 `grader/.venv` 并安装 `sympy`、`regex`、`loguru`、`antlr4`。

## 评分

`benchmark.yaml`：

```yaml
prompt: |
  Put your final answer within \boxed{}.
answer:
  extract: boxed
  fallback: last_integer
scorers:
  - ref: command
    args:
      command: ["uv", "run", "--project", "grader", "python", "grader/apex_grader.py"]
```

执行顺序：

```text
prompt + case.input → Agent → Final
Final → answer.extract → Answer
Answer + Expected → command grader → Score
```

`apex_grader.py` 使用 MathArena 的：

- `extract_answer(final, strict_parsing=False)`：取最后一个 `\boxed{}`，没有则取最后整数；
- `parse_answer(gold)`：解析标准答案；
- `check_answers`：sympy 等价判定，数值容差 `1e-10`。

因此 `\boxed{\frac{1980}{169}}` 与 `1980/169` 会被判为相等。

## 数据与上游固定

`benchmark.lock.json` 记录：

- `data.revision`、`config`、`split`、`rows`、`sha256`；
- MathArena parser 的 upstream commit 与文件 hash；
- 本地 `benchmark.yaml`、grader、`uv.lock` 的 hash。

检查与更新：

```bash
# 检查本地文件、数据 revision、上游 parser 是否有变化
agore-eval benchmark sync ./examples/matharena-apex

# 只检查本地 lock，不联网
agore-eval benchmark sync --offline ./examples/matharena-apex

# 校验目标版本，不写入
agore-eval benchmark sync ./examples/matharena-apex@1.0.2

# 重新封存 lock，并把版本写成目标版本
agore-eval benchmark sync --apply ./examples/matharena-apex@1.0.2
```

`--apply` 不会自动推进已有的 revision/ref，只会在当前 pin 上重算 hash 并封存；上游确实变化时，先审查 diff，再手动更新 lock 中的 revision/ref，然后 `--apply`。

`benchmarks/matharena-apex@1.0.9` 是远端 repo ref 语法，目前只解析、不实现远端下载；本地路径必须写 `./`。

## 运行

```bash
agore-eval inspect examples/matharena-apex/eval.yaml
```

`DEEPSEEK_API_KEY` 由运行环境提供，不写入任何文件：

```bash
export DEEPSEEK_API_KEY=...
```

低成本冒烟：只跑最短的第 9 题，1 trial。

```bash
agore-eval eval examples/matharena-apex/eval.yaml --filter apex-9 --trials 1
```

全量 16 trials：

```bash
agore-eval eval examples/matharena-apex/eval.yaml
agore-eval report latest
```

## 成本

输入很小：12 题题干约 1.5K–1.8K tokens，加 prompt/模板约 3K，成本可忽略。成本几乎全部来自模型输出，尤其是 thinking mode 的 reasoning tokens。

### 实测

2026-11-24 08:25 UTC 的 1 trial run（9 题完成，3 题因 402 余额不足未执行）：

| 指标 | 值 |
|---|---:|
| 完成调用 | 9 |
| 输入 tokens | 1,855 |
| 输出 tokens | 500,294 |
| 单次输出中位数 | 51,695 |
| 单次输出均值 | 55,588 |
| 单次输出最大 | 90,231 |
| 报告成本（off-peak 单价） | $0.3005 |
| 实际 peak 成本（×2） | ≈ $0.6004 |

该时段是 UTC 周二 08:25，属于 DeepSeek peak（06:00–10:00），实际账单约为报告 `cost_usd` 的两倍。报告使用 Model 配置里的固定单价，不会自动切换 peak/off-peak。

参考 `MathArena/apex_2025_outputs` 中 DeepSeek 的历史运行，单次输出中位数约 44K；本次 V4.1 Flash 更高，约 52K。

### 16 trials 估算

按实测均值 55.6K/题：

```text
12 题 × 16 trials × 55.6K ≈ 10.7M output tokens
off-peak: 10.7M × $0.60/M ≈ $6.4
peak:     10.7M × $1.20/M ≈ $12.8
```

最难的 3 题（10–12）通常会输出更多，peak 实际可能到 **$13–16**。单 trial 全量约 **$0.40 off-peak / $0.80 peak**。

建议先用 `--trials 1 --filter apex-9` 冒烟，再用 4 trials 估算，最后才跑 16 trials。

## 已知限制

- `trials: 16` 是官方口径；1 trial 方差很大。
- 上游 parser 更新可能改变判分；`sync` 会报告，`--apply` 只重算 hash。
- 远端 benchmark repo 尚未实现；当前只支持 `./path`。
- 报告中的 `cost_usd` 使用 Model 配置的固定单价；peak 时段实际账单约为其两倍。
- 为修复空 `content` 而启用 `max_tokens` 后，极难题目可能生成更长的 reasoning，成本上限也随之提高。

## 常见问题

| 现象 | 处理 |
|---|---|
| `local files differ from benchmark.lock.json` | `benchmark.yaml` 或 `grader/**` 改过但未封存；先 `benchmark sync ./`，确认后 `--apply` |
| `data hash ... does not match` | 上游数据变了；审查后更新 lock revision，再 `--apply` |
| `command grader failed` | 先 `uv sync --project grader`，再手动运行 `apex_grader.py` 做零成本自检 |
| DeepSeek 401 | `DEEPSEEK_API_KEY` 未设置或无效 |
| `402 Payment Required` | DeepSeek 余额不足；充值后重试，已完成的 run 会保留 |
