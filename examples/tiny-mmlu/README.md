# tinyMMLU

The recommended default demo: 100 MMLU questions, 1 trial, and grading does not call an LLM.

- Data: HuggingFace [`tinyBenchmarks/tinyMMLU`](https://huggingface.co/datasets/tinyBenchmarks/tinyMMLU), `all` config, `test` split
- Scale: 100 questions, 46 subjects
- Input: each question's `input_formatted`, which includes its own 5-shot examples and ends with `Answer:`
- Agent: `builtin` driver, `tools: [none]`, `max_steps: 1`
- Model: DeepSeek-V4.1-Flash, `params.max_tokens: 32768`
- Scoring: `answer.extract: choice` + `exact`, with zero additional API cost
- Pinning: `benchmark.lock.json` records the local `benchmark.yaml` hash, dataset revision, row count, and row hashes

## Run

```bash
./bin/agore-eval inspect examples/tiny-mmlu/eval.yaml
./bin/agore-eval run examples/tiny-mmlu/eval.yaml --out runs
./bin/agore-eval report latest --out runs
```

`DEEPSEEK_API_KEY` is provided by the environment and is not written to files:

```zsh
read -rs "DEEPSEEK_API_KEY?DeepSeek API key: "; export DEEPSEEK_API_KEY
```

## Data and scoring

`benchmark.yaml`:

```yaml
data:
  hf:
    repo: tinyBenchmarks/tinyMMLU
    config: all
    split: test
  map:
    id: "tiny-mmlu-{{ .RowIndex }}"
    input: |
      {{ .Row.input_formatted }}
    expected:
      answer: "{{ letter .Row.answer }}"
answer:
  extract: choice
scorers:
  - ref: exact
    args:
      value: "{{ .Case.Expected.answer }}"
```

- `letter` converts the dataset's 0-based `answer` index to A/B/C/D.
- `choice` extracts the first standalone A–D letter from the model response.
- `exact` compares the extracted result with the expected letter.

This is the standard MMLU few-shot format: the last line of `input_formatted` is `Answer:`, and the model should output the option letter directly.

## Single-run cost

One run = 100 questions × 1 trial. Measured end-to-end:

| Metric | Value |
|---|---:|
| Run | `run_20261124T09332857fc06f7` |
| Results | 93 passed / 7 failed / 0 error |
| Pass rate | 93.0% |
| Input tokens | 75,155 |
| Output tokens | 35,212 |
| Median output per question | 83 |
| Max output per question | 9,477 |
| Reported cost (off-peak pricing) | **$0.0324** |
| Actual peak cost (×2) | **≈ $0.0648** |
| Total time (concurrency 4) | 1m16s |

This run took place at 09:33 UTC, during peak hours. The report uses off-peak pricing, so actual billing is about 2× the reported cost.

Conclusion: **about $0.03 per run off-peak and $0.06 peak**. The vast majority of questions output the option letter directly, while a few reason for several thousand tokens. Even if every question hit the `params.max_tokens: 32768` ceiling, the worst case would only be about $3.84 peak.

All 7 failures are incorrect model choices, not extraction or grading errors:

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

Current pin:

```text
tinyBenchmarks/tinyMMLU @ cd6a8ee9e1e6f3f18f683535f6c096c386a85da3
config=all  split=test  rows=100
```

## Known limitations

- 1 trial is only suitable for demos and smoke tests, not for stable ranking.
- Thinking mode still consumes output tokens; `params.max_tokens: 32768` is a cost-cap safeguard, not a recommended length.
- When the account balance is insufficient, all calls return 402; top up and rerun.

If an MMLU question produces `response output did not contain text or tool content`, reasoning consumed all of `params.max_tokens`; raise `params.max_tokens` in `model-deepseek-flash.yaml` and rerun.
