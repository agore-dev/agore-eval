# tinyMMLU

推荐默认演示：100 道 MMLU 题，1 trial，判分不调用 LLM。

- 数据：HuggingFace [`tinyBenchmarks/tinyMMLU`](https://huggingface.co/datasets/tinyBenchmarks/tinyMMLU)，`all` config，`test` split
- 规模：100 题，46 个学科
- 输入：每题的 `input_formatted`，自带 5-shot 示例并以 `Answer:` 结尾
- Agent：`builtin` driver，`tools: [none]`，`max_steps: 1`
- 模型：DeepSeek-V4.1-Flash，`limits.output: 32768`
- 评分：`answer.extract: choice` + `exact`，零额外 API 成本
- 固定：`benchmark.lock.json` 记录本地 `benchmark.yaml` 哈希、数据集 revision、行数与行 hash

## 运行

```bash
./bin/agore-eval inspect examples/tiny-mmlu/eval.yaml
./bin/agore-eval eval examples/tiny-mmlu/eval.yaml --out runs
./bin/agore-eval report latest --out runs
```

`DEEPSEEK_API_KEY` 由环境提供，不写入文件：

```zsh
read -rs "DEEPSEEK_API_KEY?DeepSeek API key: "; export DEEPSEEK_API_KEY
```

## 数据与评分

`benchmark.yaml`：

```yaml
data:
  source: huggingface
  repo: tinyBenchmarks/tinyMMLU
  config: all
  split: test
answer:
  extract: choice
cases:
  - id: "tiny-mmlu-{{ .RowIndex }}"
    input: |
      {{ .Row.input_formatted }}
    expected:
      answer: "{{ letter .Row.answer }}"
scorers:
  - ref: exact
    args:
      value: "{{ .Case.Expected.answer }}"
```

- `letter` 把数据集里的 0-based `answer` 索引转成 A/B/C/D；
- `choice` 从模型响应中取第一个独立的 A–D 字母；
- `exact` 比较抽取结果与期望字母。

这是标准 MMLU 的 few-shot 格式：`input_formatted` 最后一行是 `Answer:`，模型应直接输出选项字母。

## 单次运行成本

单次运行 = 100 题 × 1 trial。已实际跑通：

| 指标 | 值 |
|---|---:|
| Run | `run_20261124T09332857fc06f7` |
| 结果 | 93 passed / 7 failed / 0 error |
| 通过率 | 93.0% |
| 输入 tokens | 75,155 |
| 输出 tokens | 35,212 |
| 单题输出中位数 | 83 |
| 单题输出最大 | 9,477 |
| 报告成本（off-peak 单价） | **$0.0324** |
| peak 实际成本（×2） | **≈ $0.0648** |
| 总耗时（并发 4） | 1m16s |

这次运行在 UTC 09:33，属于 peak 时段；报告使用 off-peak 单价，所以实际账单约为报告的 2 倍。

结论：**单次运行约 $0.03 off-peak，$0.06 peak**。绝大多数题直接输出选项字母，少数题会思考到几千 token；即便全部撞到 `limits.output: 32768` 的上限，最坏也只有约 $3.84 peak。

7 个失败全部是模型选错选项，不是抽取或判分错误：

```text
tiny-mmlu-18  C vs A
tiny-mmlu-41  C vs A
tiny-mmlu-52  B vs C
tiny-mmlu-8   A vs B
tiny-mmlu-72  C vs A
tiny-mmlu-49  D vs A
tiny-mmlu-93  C vs D
```

## Lock

```bash
./bin/agore-eval benchmark sync ./examples/tiny-mmlu
./bin/agore-eval benchmark sync --offline ./examples/tiny-mmlu
```

当前 pin：

```text
tinyBenchmarks/tinyMMLU @ cd6a8ee9e1e6f3f18f683535f6c096c386a85da3
config=all  split=test  rows=100
```

## 已知限制

- 1 trial，只适合演示与冒烟，不适合做稳定排名。
- 思考模式仍会消耗输出 tokens；`limits.output: 32768` 是成本上限保护，不是推荐长度。
- 账户余额不足时所有调用返回 402；充值后重跑即可。

如果 MMLU 题目出现 `response output did not contain text or tool content`，说明 reasoning 用完了 `limits.output`；把 `model-deepseek-flash.yaml` 的 `limits.output` 提高后重跑即可。
