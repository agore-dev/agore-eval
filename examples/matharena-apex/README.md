# MathArena Apex 2025

Evaluate the builtin `agore-eval` Agent on the real [MathArena Apex 2025](https://matharena.ai/apex/) dataset with the DeepSeek-V4.1-Flash model, reusing MathArena's own answer parsing and sympy equivalence check for grading.

- Data: HuggingFace [`MathArena/apex_2025`](https://huggingface.co/datasets/MathArena/apex_2025), 12 questions
- Agent: `driver: builtin` (top-level Agent mapping in the new schema)
- Model: `deepseek-flash`, OpenAI-compatible protocol
- Scoring: `\boxed{}` extraction + MathArena parser vendored under `benchmark/vendor`
- Pinning: `benchmark.lock.json` records the dataset revision, row hashes, upstream parser commit, and local grader hashes
- Run count: `trials: 16`, matching MathArena's official average success-rate protocol

## Dataset

Verified via HuggingFace datasets-server on 2026-11-24:

| Item | Value |
|---|---|
| Rows | 12 |
| Columns | `problem_idx`, `answer`, `source`, `problem` |
| Split | `train` |
| Raw / parquet size | 7,291 B |
| Total problem characters | 4,878 |
| Total answer characters | 85 |

Sources of the 12 questions:

| # | Source |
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

`answer` is used only in `expected` and the grader and never appears in model input.

## Files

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
    └── vendor/matharena/   # parser.py + parse_manual.py, MIT
```

Model connection fields live directly in `model-deepseek-flash.yaml`; a separate Provider file is no longer used:

```yaml
provider: deepseek
protocol: openai
id: deepseek-flash
base_url: https://api.deepseek.com
api_key_env: DEEPSEEK_API_KEY
```

`eval.yaml` uses the new top-level schema: `agents`, `models`, `benchmark`, `base`, and `trials`, with no `apiVersion`, `kind`, `metadata`, or `definitions`. `base_url` can be replaced with an internal gateway address. When a gateway requires extra request headers, add a `headers` mapping to the same Model definition. The key is provided only through the environment variable named by `api_key_env`.

`grader/vendor` copies only MathArena's answer-parsing code and does not install its full vLLM/CUDA dependencies. The first `uv run --project grader` creates `grader/.venv` and installs `sympy`, `regex`, `loguru`, and `antlr4`.

## Scoring

`benchmark.yaml`:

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

Execution order:

```text
prompt + case.input → Agent → Final
Final → answer.extract → Answer
Answer + Expected → command grader → Score
```

`apex_grader.py` uses MathArena's:

- `extract_answer(final, strict_parsing=False)`: takes the last `\boxed{}`, or the last integer if absent;
- `parse_answer(gold)`: parses the reference answer;
- `check_answers`: sympy equivalence check with numeric tolerance `1e-10`.

As a result, `\boxed{\frac{1980}{169}}` and `1980/169` are judged equal.

## Data and upstream pinning

`benchmark.lock.json` records:

- the `data` block fields `repo`, `revision`, `config`, `split`, `rows`, and `sha256`;
- SHA-256 hashes of local `benchmark.yaml`, grader, and vendored parser files.

Check and update:

```bash
# Check local files and the HuggingFace data pin
agore-eval benchmark sync ./examples/matharena-apex

# Check local files only, without network access
agore-eval benchmark sync --offline ./examples/matharena-apex

# Recompute local file and data hashes and write benchmark.lock.json
agore-eval benchmark sync --apply --offline ./examples/matharena-apex
```

`benchmark sync` only handles local paths and HuggingFace row hashes. It no longer parses remote repo references or `@version`, and never rewrites the version in `benchmark.yaml`.

## Run

```bash
agore-eval inspect examples/matharena-apex/eval.yaml
```

`DEEPSEEK_API_KEY` is provided by the runtime environment and is never written to any file:

```bash
export DEEPSEEK_API_KEY=...
```

Low-cost smoke test: run only the shortest question, #9, with 1 trial.

```bash
agore-eval run examples/matharena-apex/eval.yaml --filter apex-9 --trials 1
```

Full 16 trials:

```bash
agore-eval run examples/matharena-apex/eval.yaml
agore-eval report latest
```

## Cost

Input is tiny: the 12 problem statements are about 1.5K–1.8K tokens, plus about 3K for prompt/templates, so input cost is negligible. Cost comes almost entirely from model output, especially reasoning tokens in thinking mode.

### Measurements

A 1-trial run at 2026-11-24 08:25 UTC (9 questions completed; 3 not executed due to insufficient balance, HTTP 402):

| Metric | Value |
|---|---:|
| Completed calls | 9 |
| Input tokens | 1,855 |
| Output tokens | 500,294 |
| Median output | 51,695 |
| Mean output | 55,588 |
| Max output | 90,231 |
| Reported cost (off-peak pricing) | $0.3005 |
| Actual peak cost (×2) | ≈ $0.6004 |

That time was Tuesday 08:25 UTC, which falls in DeepSeek peak hours (06:00–10:00), so actual billing is about twice the reported `cost_usd`. Reports use the fixed pricing in the Model configuration and do not switch automatically between peak and off-peak.

For reference, historical DeepSeek runs in `MathArena/apex_2025_outputs` have a median output of about 44K; this V4.1 Flash run is higher at about 52K.

### 16-trial estimate

Using the measured mean of 55.6K per question:

```text
12 questions × 16 trials × 55.6K ≈ 10.7M output tokens
off-peak: 10.7M × $0.60/M ≈ $6.4
peak:     10.7M × $1.20/M ≈ $12.8
```

The 3 hardest questions (10–12) usually output more, so actual peak cost may reach **$13–16**. A full single-trial run is about **$0.40 off-peak / $0.80 peak**.

Recommended sequence: smoke with `--trials 1 --filter apex-9`, estimate with 4 trials, and only then run 16 trials.

## Known limitations

- `trials: 16` is the official protocol; 1 trial has high variance.
- Updating the vendored parser changes grading; `--apply` only recomputes local file and data hashes.
- `benchmark sync` supports local paths only.
- `cost_usd` in reports uses the fixed pricing in the Model configuration; actual peak billing is about twice that value.
- After enabling `max_tokens` to fix empty `content`, very hard questions may generate longer reasoning, raising the cost ceiling as well.

## Troubleshooting

| Symptom | Action |
|---|---|
| `local files differ from benchmark.lock.json` | `benchmark.yaml` or `grader/**` changed without sealing; review, then reseal with `benchmark sync --offline --apply ./examples/matharena-apex` |
| `data hash ... does not match` | Upstream data changed; review, update the lock revision, then run `--apply` |
| `command grader failed` | Run `uv sync --project grader` first, then invoke `apex_grader.py` manually for a zero-cost self-check |
| DeepSeek 401 | `DEEPSEEK_API_KEY` is unset or invalid |
| `402 Payment Required` | Insufficient DeepSeek balance; top up and rerun, completed runs are preserved |
