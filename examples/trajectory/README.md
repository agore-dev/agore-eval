# Trajectory

A zero-cost multi-turn case: the builtin Agent uses a `mock` model, calls `list_dir` on the first turn, and returns the final answer directly on the second turn.

- The case uses `turns` for two user messages.
- The first turn carries `trajectory` expectations.
- `ref: trajectory` uses `in_order` to match actual tool calls.

```bash
agore-eval inspect eval.yaml
agore-eval eval eval.yaml
agore-eval report latest
```
