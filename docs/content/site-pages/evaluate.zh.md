# 评估

> 写一次题目，横向对比所有 Agent、模型与工具。

Agore Eval 把「怎么考」和「考谁」拆成两份清晰的 YAML，让你不改一行被测代码，直接跑出可复现的对比矩阵。

- **benchmark.yaml（怎么考）**：定义题目、外部数据集、答案抽取方式和评分规则。用 `benchmark sync` 锁定数据版本后，半年后再跑依然是同一把尺子。
- **eval.yaml（考谁）**：声明要对比的 Agent、模型、Skill 和 MCP。用 `base` 固定公共条件，用 `matrix` 展开你想横向对比的变量。

四个可组合维度：

- **Agent**：接入内置循环或外部 CLI Agent，不要求被测程序引入任何 SDK。
- **Model**：横向对比不同模型，也可以不接 Agent 直接对裸模型做基准测试。
- **Skill**：挂上新旧版本 Skill，配合空白对照（none）一眼看出到底有没有提分。
- **MCP**：对比接入不同 MCP Server 后，Agent 的工具调用成功率与耗时变化。

评分与指标：优先用确定性评分器（精确匹配、子串、正则、脚本检查）拿到零成本、完全可复现的结果；遇到开放式回答，再引入 `llm_judge` 做辅助评分，并结合多次重复（trials）自动汇总 `pass@k`、`pass^k`、成本与耗时。

相关参考：

- [Evaluation 与 Model 配置](https://eval.agore.dev/zh/docs/reference/evaluation-config.md)
- [Benchmark 配置](https://eval.agore.dev/zh/docs/reference/benchmark-config.md)
- [驱动、评分器与指标](https://eval.agore.dev/zh/docs/reference/drivers-and-scorers.md)
