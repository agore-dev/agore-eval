# 发布流程

本文档面向维护者，说明如何发布一个新版本，以及发布前必须人工确认的清单。

## 发布步骤

1. **更新 CHANGELOG.md**：把 `[Unreleased]` 改为新版本号与日期，另起新的 `[Unreleased]`。
2. **运行发布前检查**：`./dx release-check`。它覆盖 vet/test/build、文档类型检查与构建、所有示例 inspect（默认展开数据并解析模型）、benchmark lock、skills lock，并要求工作区干净。`main` 分支 CI 仍需全绿。
3. **打 tag**：`git tag -a vX.Y.Z -m "vX.Y.Z" && git push origin vX.Y.Z`（tag 由维护者推送，普通代理只提交不推送）。
4. **goreleaser 自动发布**：`release.yml` 触发，先运行发布前检查，再构建 darwin/linux/windows × amd64/arm64 产物并创建 GitHub Release。
5. **发布后校验**（在 Release 页或本地下载后）：
   ```bash
   sha256sum -c checksums.txt                      # 校验和
   cosign verify-blob --signature checksums.txt.sig \
     --certificate checksums.txt.pem \
     --certificate-identity-regexp "^https://github.com/agore-dev/agore-eval" \
     --certificate-oidc-issuer https://token.actions.githubusercontent.com \
     checksums.txt                                 # keyless 签名
   ```
6. **发布公告**：Release notes 基于 goreleaser changelog，必要时补充重点说明。

## 发布前人工清单（仓库设置，无法用文件实施）

- [ ] 仓库转公开（CodeQL 结果、OpenSSF Scorecard 发布均要求公开仓库；私有期间这两个 workflow 可能失败）
- [ ] Settings → Code security：开启 **Private vulnerability reporting**（SECURITY.md 的报告渠道依赖它）
- [ ] Settings → Code security：开启 Dependabot alerts
- [ ] Branches：`main` 分支保护（要求 PR + 状态检查通过）
- [ ] [CII Best Practices](https://www.bestpractices.dev/) 申请徽章，通过后在 README 添加徽章
- [ ] 首次发布后核对 Release 产物包含 `.sig` / `.pem` 签名文件
- [ ] Settings → Secrets and variables → Actions：配置 `HOMEBREW_TAP_TOKEN`（对 `agore-dev/homebrew-tap` 具有 contents write 权限，供 goreleaser 发布 Homebrew cask）
- [ ] 若 README 演示有变化，确认 `demo/demo.gif` 与 `docs/public/demo.gif` 已重新录制并同步

## 后续项

- [ ] SBOM：goreleaser `sboms:`（需引入 syft）
- [ ] govulncheck / osv-scanner 周期扫描 workflow
