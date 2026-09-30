# 升级测试跨平台化 + CI webroot 漂移锁

## Goal

测试套件在任意 GOOS 上成立（不写死平台）；CI 锁死「改了 `web/` 必须同步提交重建后的
`core/internal/console/webroot`」，消除「前端改了、提交的 webroot 过期」的假绿。

## Requirements

1. **fixture 平台解耦**：`core/internal/cli/upgrade_test.go` 中所有 `newUpgradeFixture`
   调用的资产名由写死 `"linux"` 改为 `upgradeAssetName(tag, runtime.GOOS)`，与
   `pickAsset` 按 `runtime.GOOS` 选资产的行为（§29.2）一致。
   - 实际改动 8 处（原指令说 5 处）：所有 fixture 调用点都写死了 linux，只改部分
     会在 Windows 继续红。
   - **不改** `TestUpgradeAssetName` 的命名矩阵行与 `TestParseChecksums` 的字符串：
     那是纯函数参数化用例，写死平台是正确的。
2. **Windows 权限断言守卫**：`TestUpgradeSuccessReplacesBinary` 的 0755 断言包在
   `runtime.GOOS != "windows"` 里——Windows 的 chmod 只翻只读位，`Perm()` 恒为
   0666，断言仅对 Unix 有意义；与 `swapBinary` 内部按 GOOS 跳过 chmod 对齐。
3. **CI 漂移检查**：`ci.yml` 与 `release.yml` 在 `task build:console` 之后、test 之前
   加 `git diff --exit-code core/internal/console/webroot`，失败时用 `::error::` 注解
   点名修法。成立前提已验证：vite 产物无时间戳、`SPECRUNE_VERSION` 恒走
   `pkg.version`（无任务设置它）、`emptyOutDir` 干净重建——同源码必出逐字节一致产物。

## Acceptance Criteria

- [x] `core` 下 `go test ./...` 全绿
- [x] `gofmt -l` 无输出；linux/windows/darwin 三平台 `go vet ./internal/cli/` 通过
- [x] **`git add .github/workflows/ci.yml`**——该文件此前从未提交（`git status` 为
  `??`），远端只有 release.yml，不提交则整个 PR 门禁（含漂移检查）在 GitHub 上不存在
  （随本任务 3.4 提交一并落地）
- [ ] 提交后观察一次真实 CI：漂移检查在 webroot 同步时绿、人为只改 web/ 时红
  （需 push 后验证，属归档后跟进项）

## Notes

- 行为契约（§29）未变，需求规格无需修订；测试只是让既有契约在非 linux 平台可验证。
- release.yml 的判红理由与 ci.yml 不同：发布二进制内嵌的是刚重建的 webroot，但 tag
  必须指向自洽的树，否则此后纯 Go 构建（无 npm）得到的是旧前端，与发布产物不一致。
