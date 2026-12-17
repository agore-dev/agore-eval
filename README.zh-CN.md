<div align="center">

<a href="https://eval.agore.dev/zh">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset=".github/assets/banner-dark.svg" />
    <source media="(prefers-color-scheme: light)" srcset=".github/assets/banner-light.svg" />
    <img alt="agore-eval: 无侵入式 Agent 评测框架" src=".github/assets/banner-dark.svg" width="100%" />
  </picture>
</a>

<br />

[English](README.md) | **简体中文**

<br />

[![CI](https://img.shields.io/github/actions/workflow/status/agore-dev/agore-eval/ci.yml?branch=main&style=flat-square&logo=githubactions&logoColor=white&label=CI)](https://github.com/agore-dev/agore-eval/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/agore-dev/agore-eval?style=flat-square&logo=github&label=Release&color=0B6B4B)](https://github.com/agore-dev/agore-eval/releases/latest)
[![Go Version](https://img.shields.io/github/go-mod/go-version/agore-dev/agore-eval?style=flat-square&logo=go&logoColor=white&label=Go&color=007D9C)](go.mod)
[![Platforms](https://img.shields.io/badge/Platforms-macOS%20%7C%20Linux%20%7C%20Windows-152D4F?style=flat-square&logo=linux&logoColor=white)](.goreleaser.yaml)
[![License](https://img.shields.io/github/license/agore-dev/agore-eval?style=flat-square&color=5146B8)](LICENSE)

[![Docs](https://img.shields.io/badge/Docs-eval.agore.dev-0B6B4B?style=flat-square&logo=readthedocs&logoColor=white)](https://eval.agore.dev/zh/docs)
[![Stars](https://img.shields.io/github/stars/agore-dev/agore-eval?style=flat-square&logo=github&color=D97706)](https://github.com/agore-dev/agore-eval)
[![PRs Welcome](https://img.shields.io/badge/PRs-welcome-0B6B4B?style=flat-square&logo=github&logoColor=white)](CONTRIBUTING.md)
[![AAIF AgentSkills Spec](https://img.shields.io/badge/Spec-AAIF%20AgentSkills-5146B8?style=flat-square)](https://agentskills.io)
[![X @yufeiminds](https://img.shields.io/badge/X-@yufeiminds-111318?style=flat-square&logo=x&logoColor=white)](https://x.com/yufeiminds)

<p><strong>无侵入、黑盒式的 Agent、Model、Skill 与 MCP 评测框架。</strong></p>

[在线文档](https://eval.agore.dev/zh/docs) · [快速开始](https://eval.agore.dev/zh/docs/quickstart) · [录屏演示](#录屏演示) · [CLI 参考](https://eval.agore.dev/zh/docs/reference/cli) · [X @yufeiminds](https://x.com/yufeiminds)

</div>

---

## 简介

**`agore-eval`** 是一个单二进制、无侵入的黑盒评测命令行框架，面向 **Agent**、**Model**、**Skill** 与 **MCP** 评测场景。框架无需修改受测代码或接入 SDK，即可基于可复用的 Benchmark 按四维矩阵（`agent × model × skill × mcp`）逐格运行，使用统一评分器打分并产出可复现、可比较的评测报告。

框架将评测方法（**Benchmark**）与受测对象（**Evaluation**）彻底解耦，切换模型、Agent、[AAIF AgentSkills](https://agentskills.io) 或 MCP Server 时无需改动题目与判分规则。

## 录屏演示

<div align="center">
  <img src="demo/demo.gif" alt="agore-eval 端到端 VHS 终端录屏：初始化、校验、运行与报告导出" width="100%" />
  <p><em>端到端离线闭环：生成初始 Evaluation、校验四维矩阵、实时展示多轮评测进度并导出单文件离线 HTML 报告。</em></p>
</div>

<details>
<summary><strong>更多录屏：</strong>矩阵校验与报告导出</summary>

<br />

<div align="center">
  <img src="docs/public/docs/terminal/workflow-inspect.gif" alt="agore-eval inspect：环境状态、矩阵树与配置校验面板" width="100%" />
  <p><em>矩阵校验：在执行前核对受测对象定义、维度展开结构与运行环境状态。</em></p>
  <br />
  <img src="docs/public/docs/terminal/workflow-report.gif" alt="agore-eval report：终端摘要与单文件离线 HTML 看板导出" width="100%" />
  <p><em>报告导出：基于持久化运行记录渲染终端摘要与交互式离线 HTML 分析看板。</em></p>
</div>

</details>

> 访问 [eval.agore.dev](https://eval.agore.dev/zh) 查看完整指南、运行示例与终端录屏。

## 核心特性

- **四维矩阵对照评测**：将 `agent`、`model`、`skill` 与 `mcp` 四个维度组合展开，复用同一套 Benchmark 完成公平对照而无需重复维护用例。
- **原生适配 AAIF AgentSkills 与 MCP**：直接加载 [AAIF AgentSkills](https://agentskills.io) 目录（`SKILL.md`）与 stdio/HTTP MCP Server 对照 `none` 基线评估效果，与生产端工具 [`agore-skill`](https://github.com/agore-dev/agore-skill) 清晰协同。
- **无侵入黑盒观测边界**：经由内置 LLM Proxy 与 MCP Gateway 完整录制对话、工具调用、工作区产出、耗时与成本，无需改动受测代码或绑定 SDK。
- **可复现报告与 CI 门禁**：完整持久化每次运行以支持离线回放复核，产出单文件离线 HTML 看板以及用于 PR 门禁的 JSON 与 JUnit 报告。

## 文档与社区

前往 **[eval.agore.dev](https://eval.agore.dev/zh)** 获取安装方式、快速开始指南与完整技术文档：

| 文档入口 | 内容说明 |
| --- | --- |
| [快速开始](https://eval.agore.dev/zh/docs/quickstart) | 安装 CLI，一分钟跑通零密钥端到端评测闭环 |
| [核心概念](https://eval.agore.dev/zh/docs/concepts) | Benchmark 与 Evaluation 分工、双网关录制机制与黑盒观测边界 |
| [Skill 与 MCP 评测](https://eval.agore.dev/zh/docs/guides/evaluate-skills-mcp) | 挂载 AgentSkills 目录与 MCP Server，对照空白基线量化收益 |
| [评分器与指标](https://eval.agore.dev/zh/docs/guides/scorers-and-metrics) | 内置确定性与 LLM 评分器、pass@k/pass^k 指标与成本统计 |
| [CLI 命令参考](https://eval.agore.dev/zh/docs/reference/cli) | 全部命令契约、退出码与多格式报告规范 |
| [AI / Agent 文档（`llms.txt`）](https://eval.agore.dev/llms.txt) | 面向 AI Agent 的全站 Markdown 页面索引 |

**社区交流**：[参与贡献](CONTRIBUTING.md) · [安全策略](SECURITY.md) · [问题反馈](https://github.com/agore-dev/agore-eval/issues) · [版本发布](https://github.com/agore-dev/agore-eval/releases) · [X @yufeiminds](https://x.com/yufeiminds) · [agore.dev](https://agore.dev)

**许可证**：[Apache-2.0](LICENSE) © 2026 Agore。
