# Examples

每个目录都是一个可运行的 Evaluation，使用无兼容包袱的单文件顶层 schema：`name`、`agents`、`models`、`skills`、`mcps`、`benchmark`、`base`、`matrix` 与 `trials`。定义支持内联映射或相对文件引用，Skill 直接指向包含 `SKILL.md` 的目录，不再使用旧版 `apiVersion`/`kind`/`metadata` 或 Provider 包装文件。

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

零 Key 的单文件启动示例由 `agore-eval init` 生成，内联 `builtin` Agent、`mock` 模型与 Benchmark，并包含一次 `list_dir` 工具调用。

```bash
agore-eval inspect examples/trajectory/eval.yaml
agore-eval eval examples/trajectory/eval.yaml
agore-eval report latest --format html -o report.html
```

从仓库根目录运行。`runs/` 默认被 git 忽略。
