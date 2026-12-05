# Examples

每个目录都是一个可运行的 Evaluation。定义直接引用 Agent、Model、MCP 与 Skill 目录，不再使用独立的 Provider 或 Skill 包装文件。

| 目录 | 内容 | 需要模型凭据 |
|---|---|---|
| [`tiny-mmlu`](./tiny-mmlu) | 推荐默认演示：tinyMMLU 100 题 + 内置 Agent + DeepSeek，单次约 $0.03 | 是（`DEEPSEEK_API_KEY`） |
| [`data`](./data) | 本地 JSONL 展开 cases | 否 |
| [`skill`](./skill) | Skill 目录安装与 `SKILL_DIR` 注入 | 否 |
| [`mcp`](./mcp) | stdio MCP Server、跨轮次工具轨迹，状态保留由 runner 单测断言 | 否 |
| [`trajectory`](./trajectory) | 多轮 case + 工具轨迹匹配 | 否 |
| [`workspace`](./workspace) | 文件 workspace：快照树、变更与轨迹匹配 | 否 |
| [`model`](./model) | 自定义 Model 与内联网关参数，Model 评测 | 是（`OPENAI_API_KEY`） |
| [`matharena-apex`](./matharena-apex) | MathArena Apex 2025：12 道真实难题 + 内置 Agent + DeepSeek | 是（`DEEPSEEK_API_KEY`） |

零 Key 的内置 Agent 示例由 `agore-eval init` 生成。它使用 `builtin` driver 与 `mock` 模型，并包含一次 `list_dir` 工具调用。

```bash
agore-eval inspect examples/trajectory/eval.yaml
agore-eval eval examples/trajectory/eval.yaml
agore-eval report latest
```

从仓库根目录运行。`runs/` 默认被 git 忽略。
