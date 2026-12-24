# 贡献指南

感谢关注 agore-eval！本文档说明如何参与开发。

## 环境准备

工具链由 [mise](https://mise.jdx.dev) 统一管理（声明见 `mise.toml`），所有工程命令经根目录 `dx` 入口执行：

```bash
curl https://mise.run | sh   # 安装 mise
./dx help                    # 查看全部原子命令
./dx build                   # 构建（go/node 首次执行时自动就绪）
./dx check                   # vet + test + build，提交前必须通过
```

运行示例评测：`./dx eval examples/data/eval.yaml`。

## 开发流程

1. 从 `main` 拉出特性分支。
2. 开发并保持提交小步、聚焦。
3. 提交前运行 `./dx check`；涉及文档站改动时运行 `./dx docs-build`。
4. 发起 Pull Request 到 `main`：CI 只跑快速门禁（vet + 非 race 单测 + build；docs 改动跑 typecheck）。通过后合并。
5. 发版前把 `main` 批量合入 `release` 分支（通过 PR）：该 PR 跑完整 release gate（race test、examples、first-run quickstart、docs build 与站点校验）；通过后打 tag，发布 workflow 校验 tag 位于 `release` 后构建发布。

> 重型检查不再在每次 `main` 提交或 Dependabot PR 上运行，统一由 `release` 分支 gate 与每周计划任务承担。

## 提交规范

- Subject 用英文祈使句，带主题前缀：`feat:` `fix:` `docs:` `chore:` `refactor:`。
- 涉及不兼容变更时加 `!`（如 `feat!:`）并在正文说明迁移方式。
- 一个提交只做一件事；功能性提交应附带测试。

## 文档

- 官网文档（用户视角）：`docs/content/docs/{zh,en}/`，按 [Diátaxis](https://diataxis.fr/) 四象限组织，只描述安装后的 `agore-eval` 二进制；功能单页（evaluate / recording / quickstart）是 `docs/app/[lang]/(home)/` 下的单文件双语实现。
- 贡献者工程文档：`docs/dev/`，描述 `./dx`、源码结构、测试与发布：

  - [架构与执行生命周期](docs/dev/architecture.md)
  - [开发环境](docs/dev/dev-setup.md)
  - [文档站与发版](docs/dev/docs-and-release.md)
  - [扩展 Driver 与 Scorer](docs/dev/extending.md)

规则：

- 教程 / 操作指南 / 参考 / 解释各居其位，不要混排。
- **参考文档（reference/）必须对照源码逐项核实后书写**，禁止凭记忆编写。
- 示例输出必须来自真实运行；动态值用占位符；演示 GIF 用 `./dx demo` 重新录制。
- 用户文档不出现 `./dx`、`./bin` 或仓库路径；这些只属于贡献者文档。
- 中文为默认语言；中英文内容同步维护。

## 报告问题

- 缺陷与功能建议请使用 [Issue 模板](https://github.com/agore-dev/agore-eval/issues/new/choose)。
- **安全漏洞不要提公开 issue**，参见 [SECURITY.md](SECURITY.md) 的私密报告渠道。

## 许可证

向本仓库提交内容，即表示你同意以 [MIT License](LICENSE) 授权发布这些贡献。
