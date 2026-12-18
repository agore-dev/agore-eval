# GitHub Actions

两个可组合的工作流模板：

```text
agore-eval.yml          # pull_request：运行 inspect 与 eval，上传 eval-out/
agore-eval-report.yml   # workflow_run：下载 artifacts，执行 gate 与 comment
```

两个模板都直接引用本仓库根目录的 TypeScript Action `agore-dev/agore-eval`。Action 使用 Node 24 运行时，会按 `version` 输入下载对应 Release 归档并校验 SHA-256，把已验证的 `agore-eval` 二进制加入 `PATH`，再执行 `command` 指定的 CLI 命令。使用 Action 不需要安装 Go，也不需要执行构建。

使用方式：

1. 把两个 YAML 文件放入仓库的 `.github/workflows/`。
2. 把 `agore-dev/agore-eval@main` 改成包含 `action.yml` 的 release tag，以固定 Action 版本。当前示例指向 `main` 是因为 `v0.1.0` 早于该 Action。
3. 按需要固定 `version` 输入（如 `v0.1.0`，或后续版本），Action 默认安装 `latest`。
4. 把 `eval.yaml` 改成实际的 Evaluation 路径。
5. 把 `gate.yaml` 放到 `.agore/gate.yaml`，或在 `ci-gate` 步骤中填写 `policy`。
6. `ci-gate` 与 `ci-comment` 需要传入 `github-token: ${{ secrets.GITHUB_TOKEN }}` 才能上报 Check Run 与 PR 评论。

`ci-gate` 与 `ci-comment` 会自动识别 GitHub Actions 环境，读取事件中的 PR 编号与 head SHA，并在有 token 时上报。工作流不需要 `jq`，也不需要生成额外的 metadata 文件。

## 为什么分成两个工作流

`pull_request` 工作流运行 PR 代码，主要负责评测与上传 artifact。示例额外申请 `security-events: write`，用于上传 `inspect --format sarif` 的结果。fork PR 的该权限可能受限，此时 SARIF 上传会跳过，评测仍继续。

`workflow_run` 工作流运行在默认分支上下文，拥有 `checks: write` 与 `pull-requests: write`，只下载 artifact 与读取默认分支的 gate policy，不执行 PR 代码。

## Action 接口

Action 支持 `command: eval`、`inspect`、`report`、`ci-gate`、`ci-comment`、`version` 与 `none`（只安装二进制）。输出 `bin`、`version`、`run-id` 与 `run-dir`，完整输入输出说明见文档站的 CI 接入指南。

## 本地模式

`ci` 只识别 GitHub Actions 与本地模式。非 GitHub 环境不调用 GitHub API，直接输出结果与退出码：

```bash
agore-eval ci gate --runs-dir runs --policy .agore/gate.yaml --format json
```

退出码 0 表示通过，1 表示策略违规，2 表示配置或读取失败。JSON 输出包含 `provider`（`local` 或 `github`），可交给其它流水线消费。需要上报到 GitHub 时传入 `--repo owner/name` 与 token，或提供 GitHub event 文件。

策略中比例型指标（`pass_rate`、`pass@k`、`pass^k`、`mean_score`、`error_rate`、`scorer.<id>`）统一使用 `[0, 1]` 浮点阈值，或显式百分比字符串（如 `"90%"`）。`cost_usd`、`latency_ms`、`errors` 等非比例指标使用原始数值。Check Run 不再生成指向 `gate.yaml` 的 annotation。

评论渲染也可以独立使用，正文直接复用 `internal/report` 的 Markdown 摘要：

```bash
agore-eval ci comment --runs-dir runs --dry-run --output comment.md
```
