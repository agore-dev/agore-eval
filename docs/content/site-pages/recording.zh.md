# 流量录制

> 不改一行代码，也能看清 Agent 的每一步。

Agore Eval 每次运行都会自动录下对话、模型请求、MCP 工具调用与工作区产物，随时回放复核，改完评分器还能零成本重算。

黑盒边界：评测框架只站在 Agent 外部观察它的真实输入与输出。请求经过 LLM Proxy 与 MCP Gateway 时自动留痕，工作区里的产物直接作为证据落盘。

- **每轮模型流量完整留痕**：记录发给模型的完整请求、返回内容、Token 用量与响应耗时，成本自动统计。
- **MCP 工具调用一目了然**：Agent 调了哪个工具、传了什么参数、返回了什么错误，全都能按时间线回看。
- **工作区产物直接作证**：Agent 在目录里生成或修改的文件直接留作判分依据，不必自己写正则解析日志。

零成本重评（`--replay`）：

1. 跑一次评测自动录制：无需额外开关，`agore-eval eval` 默认把每次会话、工具流量与产物写入运行目录。
2. 放心迭代评分规则：修改 `benchmark.yaml` 里的答案抽取或评分器，甚至新增辅助指标列。
3. `--replay` 零 API 成本重算：直接复用本地录制重新打分并对比新旧结果，不发一次外部模型请求。

```bash
agore-eval eval eval.yaml --concurrency 4 --trials 3 --filter smoke
agore-eval eval eval.yaml --replay latest
agore-eval report latest
```

一份运行结果，四种呈现方式：

- **Markdown 摘要**：直接在终端打印清晰对比表，或贴进 PR 评论与周报。
- **交互式 HTML 报告**：单文件自包含，点开即可逐条回看模型对话、工具调用和失败现场。
- **结构化 JSON**：保留每条用例的完整指标、耗时与成本，方便二次分析。
- **JUnit XML**：直接接入 GitHub Actions 或现有测试平台展示通过率趋势。

相关参考：

- [CLI 命令](https://eval.agore.dev/zh/docs/reference/cli.md)
