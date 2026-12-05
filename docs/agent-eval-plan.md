# Agore Eval v2 设计

本文记录 v2 的设计决定与不变量。用户文档见 `website/content/docs/zh/user`。

## 目标

黑盒评测 Model 与 Agent：

- 真实 Agent 零改动可跑。
- 同一配置可复现。
- 一个 Benchmark 可复用于不同 Agent/Model 评测。
- 报告保留原始矩阵，不在框架内做 CI gate。

## 两个对象

```text
Benchmark  = data + cases + scorers + metrics
Evaluation = definitions + base + matrix + trials
```

Benchmark 只描述评测协议，不声明执行主体。Evaluation 决定执行路径与组合。

## 轴与执行路径

轴只有三个：`agent`、`model`、`skill`。

```text
1. 有 agent            → 由 Agent 执行；model/skill 是条件
2. 无 agent、有 model   → 直接调用 Model 协议
3. 都没有               → 错误
4. skill != none        → 必须有 agent
```

- 每个轴只能出现在 `base` 或 `matrix` 之一。
- `matrix` 展开为笛卡尔积。
- `skill: none` 是普通条件，不是 baseline。
- 不内置 baseline 差值、阈值或 gate。

## 定义

只保留五种：

- `Provider`
- `Agent`
- `Model`
- `Skill`
- `Benchmark`

Model/Provider 支持 `models.dev:provider/model` 与 `models.dev:provider`；model 轴支持 `provider/model` 简写。

解析优先级：Model 显式字段 → Provider 定义 → models.dev → 报错。

## 执行

Agent drivers：`builtin`、`acp`；Docker 是可选 sandbox。
`builtin` 是内置 `agore-eval` Agent，模型侧暂时使用 ADK Go 的 Gemini/OpenAI/Anthropic 包；`protocol: mock` 用于零 Key 脚手架。
Model protocols：OpenAI（含兼容）、Anthropic、Google。

每个 Case × Cell × Trial：

1. 准备独立 workspace。
2. 若 skill 非 none，复制到 `<workspace>/<install>/<skill>`，写入 `skills.env`。
3. 渲染 command/env，调用 driver。
4. 按 Benchmark scorers 评分。
5. 写入 `results.jsonl`。

## 存储与报告

```text
runs/<run-id>/
├── run.json
├── results.jsonl
├── summary.json
└── report.md
```

报告格式：Markdown、HTML、JSON、JUnit。

## 明确不做

- MCP Gateway、MCP 轴、LLM proxy、OTLP receiver。
- SQLite 索引与 CAS blob。
- TUI dashboard / trace explorer（`eval` 进度与 `report` 查看的交互式 TUI 不在此列）。
- 人工复核工作流。
- Prompt / Environment / Scorer 定义文件。
- `baseline`、CI gate、include/exclude。
