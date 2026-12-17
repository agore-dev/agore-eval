# AGENTS.md

本文件约束在本仓库工作的 AI 代理与自动化流程。与用户指令冲突时，先向用户澄清再行动。

## Contribution language

- All code, code comments, PR descriptions and PR comments, and changelog entries are written in English.

## 工程入口

- 所有工程命令经根目录 `./dx` 执行（原子子命令，`./dx help` 查看全部）；工具链由 [mise](https://mise.jdx.dev) 按 `mise.toml` 供给，缺失时 `dx` 自动经 `mise x` 重入安装。
- 提交前必须通过 `./dx check`（vet + test + build）；涉及文档站时另跑 `./dx docs-build`。

## 提交规范

- 小步提交、按主题拆分；subject 用英文祈使句，带前缀（`feat:` `fix:` `docs:` `chore:` `refactor:`），不兼容变更加 `!`。
- 不擅自 `git commit --amend` 已有提交、不做 rebase 或改写历史。
- 面向用户的变更需同步 `CHANGELOG.md`。

## 文档规则

- 文档站分为用户文档与贡献者文档两套，各自按 Diátaxis 四象限组织（tutorials / how-to-guides / reference / explanation），各居其位不混排；用户文档不出现 `./dx`、`./bin` 或仓库路径。
- 用户文档只保留概念与工具接口：存储布局（runs/、sessions/、内部文件名与 JSON schema）一律放贡献者文档。项目概念以《术语表》的中英文名为准，不造中英混合词。外部概念（协议、第三方服务）用 Callout 承载。终端示例输出用 vhs 真实录制（`./dx docs-snapshots`），录制不可得时用省略号占位。
- 流程与结构优先图先行（先图后解释），图的紧前只允许一句定调；禁止用文字流水账复述图能表达的结构，文字只补图说不掉的事实。
- 语域保持正式技术文档风格：主语是框架与配置，不使用第二人称、比喻与拟人；「测谁/怎么测」类引语一律用「受测对象/评测方法」等正式术语；成语仅在论证收束处点睛。
- 并列的谓词分句用引导词加无序列表（或表格）承载，不挤入单句；顿号仅用于名词性列举。
- 正文不使用分号与破折号（中文文档语境的典型 AI 味标记）：并列改列表，补充改括号或冒号，转折拆句。
- 完整风格清单与逐页自查表见贡献者文档《文档风格指南》（`contributor/reference/docs-style`），改动文档前逐页对照。
- **参考文档必须对照源码逐项核实**，禁止凭记忆书写；示例输出必须来自真实运行，不虚构。
- 中文为默认语言；README 演示 GIF 用 `./dx demo` 重录（vhs 脚本见 `demo/demo.tape`）。

## 安全与事实基线

- 不在代码、文档、日志示例中提交任何真实密钥；示例密钥一律用占位符。
- 引用框架/协议/第三方库的行为前先查证；不确定的事实在回复中显式标注。
