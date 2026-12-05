# GitHub Actions

两个可组合的工作流模板：

```text
agore-eval.yml          # pull_request：运行评测，上传 runs/
agore-eval-report.yml   # workflow_run：下载 artifacts，执行 gate 与 comment
```

使用方式：

1. 把两个 YAML 文件放入仓库的 `.github/workflows/`。
2. 把 `go install ...@v0.1.0` 改成需要固定的 release 版本。
3. 把 `eval.yaml` 改成实际的 Evaluation 路径。
4. 把 `gate.yaml` 放到 `.agore/gate.yaml`，或在 gate 步骤中指定 `--policy`。

`ci gate` 与 `ci comment` 会自动识别 GitHub Actions 环境，读取事件中的 PR 编号与 head SHA，并在有 token 时上报。工作流不需要 `jq`，也不需要生成额外的 metadata 文件。

## 为什么分成两个工作流

`pull_request` 工作流运行 PR 代码，主要负责评测与上传 artifact。示例额外申请 `security-events: write`，用于上传 `inspect --format sarif` 的结果。fork PR 的该权限可能受限，此时 SARIF 上传会跳过，评测仍继续。

`workflow_run` 工作流运行在默认分支上下文，拥有 `checks: write` 与 `pull-requests: write`，只下载 artifact 与读取默认分支的 gate policy，不执行 PR 代码。

## 其他 CI 系统

`ci` 命令按环境变量识别 GitLab CI、Jenkins、CircleCI、Buildkite、Azure Pipelines、Travis CI 与通用 CI。非 GitHub 环境只输出结果，不调用 GitHub API：

```bash
agore-eval ci gate --runs-dir runs --policy .agore/gate.yaml --format json
```

退出码 0 表示通过，1 表示策略违规，2 表示配置或读取失败。JSON 输出包含 `provider`，可以交给其它流水线消费。需要上报到 GitHub 时传入 `--repo owner/name` 与 token。

评论渲染也可以独立使用：

```bash
agore-eval ci comment --runs-dir runs --dry-run --output comment.md
```

通用 CI 环境变量预留：

```text
AGORE_EVAL_CI_REPO
AGORE_EVAL_CI_SHA
AGORE_EVAL_CI_PR
AGORE_EVAL_CI_RUN_URL
AGORE_EVAL_CI_TOKEN
```

后续 provider 只需实现状态与评论两个接口，即可复用同一套 gate policy 与报告渲染。
