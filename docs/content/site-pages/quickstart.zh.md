# 快速开始

> 一分钟离线跑通第一份报告，再接进真实模型与 CI。

不需要准备任何 API Key：先在空目录里走完初始化、检查、运行与出报告的完整闭环，确认手感顺手后，再换上真实数据集和 GitHub Actions 门禁。

## 第 1 步 · 安装

单二进制交付，不折腾 Python 环境。

```bash
brew install --cask agore-dev/tap/agore-eval
agore-eval version
```

也可以从 [GitHub Releases](https://github.com/agore-dev/agore-eval/releases) 下载对应系统与架构的预编译归档，解压后把 `agore-eval` 放进 `PATH`。

## 第 2 步 · 跑通闭环

零密钥本地试跑：

```bash
mkdir first-eval && cd first-eval
agore-eval init
agore-eval inspect eval.yaml
agore-eval eval eval.yaml
agore-eval report latest
```

跑真实数据集（tinyMMLU 冒烟）：

```bash
agore-eval inspect eval.yaml
agore-eval eval eval.yaml --limit 3 --concurrency 1
agore-eval report latest
agore-eval eval eval.yaml
```

接入 GitHub Actions 门禁：通过 `agore-dev/setup-agore@v0` 安装 CLI，拆分「无写权限评测流」与「读取 `.agore/gate.yaml` 的门禁上报流」，`agore eval` 支持 `--github-step-summary` 与 `--github-output`，`agore eval ci gate` 卡住回归指标，`agore eval ci comment` 自动更新 PR 汇总评论。仓库 `examples/github-actions` 提供 `.agore/gate.yaml` 与双工作流模板。

## 继续探索

- [评估](https://eval.agore.dev/zh/evaluate)：双配置解耦与对比矩阵。
- [流量录制](https://eval.agore.dev/zh/recording)：自动录制与零成本回放。
- [文档概览](https://eval.agore.dev/zh/docs.md)：CLI 与配置参考。
