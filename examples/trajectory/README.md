# Trajectory

一个零成本的多轮 case：内置 Agent 使用 `mock` 模型，第一轮调用 `list_dir`，第二轮直接给出最终回答。

- 用例使用 `turns` 表示两轮用户消息；
- 第一轮带 `trajectory` 期望；
- `ref: trajectory` 使用 `in_order` 匹配实际工具调用。

```bash
agore-eval validate eval.yaml
agore-eval eval eval.yaml
agore-eval report latest
```
