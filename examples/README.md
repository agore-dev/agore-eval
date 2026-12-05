# Examples

每个目录都是一个可运行的 Evaluation：

| 目录 | 内容 | 需要模型凭据 |
|---|---|---|
| [`tiny-mmlu`](./tiny-mmlu) | 推荐默认演示：tinyMMLU 100 题 + 内置 Agent + DeepSeek，单次约 $0.03 | 是（`DEEPSEEK_API_KEY`） |
| [`data`](./data) | 本地 JSONL 展开 cases | 否 |
| [`skill`](./skill) | Skill 安装与 `SKILL_DIR` 注入 | 否 |
| [`trajectory`](./trajectory) | 多轮 case + 工具轨迹匹配 | 否 |
| [`workspace`](./workspace) | 文件 workspace：快照树、变更与轨迹匹配 | 否 |
| [`model`](./model) | 自定义 Provider/Model，Model 评测 | 是（`OPENAI_API_KEY`） |
| [`matharena-apex`](./matharena-apex) | MathArena Apex 2025：12 道真实难题 + 内置 Agent + DeepSeek | 是（`DEEPSEEK_API_KEY`） |

零 Key 的内置 Agent 示例由 `agore-eval init` 生成；它使用 `builtin` driver + `mock` 模型，并包含一次 `list_dir` 工具调用。

```bash
agore-eval validate examples/trajectory/eval.yaml
agore-eval eval examples/trajectory/eval.yaml
agore-eval report latest
```

从仓库根目录运行；`runs/` 默认被 git 忽略。
