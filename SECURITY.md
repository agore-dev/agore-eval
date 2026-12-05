# 安全策略

## 支持的版本

| 版本 | 支持情况 |
|---|---|
| `main`（开发分支） | ✅ |
| 最新 `v*` tag 发布 | ✅ |
| 更早版本 | ❌（项目处于 alpha 阶段，仅支持最新版） |

## 如何报告漏洞

**请勿用公开 Issue 报告安全漏洞。**

首选渠道：GitHub 私密漏洞报告——仓库页 **Security → Report a vulnerability**，或直接打开[新建安全通告](https://github.com/agore-dev/agore-eval/security/advisories/new)。

报告时请附：

- 受影响版本（`./bin/agore-eval version` 输出）
- 复现步骤（suite YAML、命令、日志，注意先脱敏 API Key）
- 影响评估（若有）

## 响应时限

- **72 小时**内确认收到；
- 7 天内给出评估（接受 / 不接受 / 需要更多信息）；
- 修复发布后 90 天内进行协同披露并致谢（除非你要求匿名）。

## 范围界定

**在范围内**：本仓库交付的 harness 本体——CLI、runner、drivers、session 存储、沙箱、报告与 TUI；默认配置下的安全问题（如密钥泄漏路径、越权文件访问）。

**不在范围内**：被测 Agent / MCP Server / 模型的自身行为；评测用例的语义正确性；针对已声明"预留/未实现"功能的缺失（见[参考文档](website/content/docs/zh/user/reference/index.mdx)的边界标注）。

## 加固说明

- CI 全量启用 `go vet` 与 `-race` 测试；依赖经 Dependabot 周期更新。
- 发布产物由 goreleaser 构建，checksums 以 cosign keyless 签名（`.sig` / `.pem`），校验方式见 [docs/RELEASE.md](docs/RELEASE.md)。
