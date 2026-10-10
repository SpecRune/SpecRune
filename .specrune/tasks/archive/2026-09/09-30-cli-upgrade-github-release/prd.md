# CLI upgrade 命令：从 GitHub Release 自更新二进制

## Goal

新增 `specrune upgrade`：查询 GitHub 最新 release，下载与本机平台匹配的二进制，校验后原子替换本地可执行文件。同步修订需求规格中「不设 upgrade 命令」的 v0.1.1 裁决（改行为先改规格）。

## 背景：推翻 v0.1.1 裁决的依据

- v0.1.1 裁决原文（§1.4、§3.4、§6.2、§14 四处锚定）：「不做任何形式的自更新——不设 upgrade 命令、不联网下载二进制」，理由是「二进制更新以本仓库构建分发为准，**不存在需要人工触发升级命令的场景**」。
- 该前提已失效：仓库自 v0.1.3 起在 GitHub 发布 Release，附带全套二进制资产（3 平台 × amd64/arm64 + `checksums.txt`），用户已从 GitHub 获取二进制，人工升级场景真实存在。
- 处置：按仓库约定「§N 编号只追加、不重排」，旧裁决保留编号并标注被推翻，新行为追加为 §29。

## Confirmed Facts（来自仓库勘察）

- 仓库 `jsfaint/SpecRune`，最新 release v0.1.5，资产命名 `specrune_<tag>_<os>_<arch>[.exe]` + `checksums.txt`（SHA256，未签名），与 Taskfile `release` 任务一致。
- **仓库当前为私有**（2026-09-30 冒烟实测）：匿名 API 与匿名资产下载均 404，升级需支持 `GITHUB_TOKEN` / `GH_TOKEN` 环境变量鉴权（对齐 gh CLI 约定）；转公开后匿名可用。
- CLI 为手写 dispatch switch（`core/internal/cli/cli.go`），新命令 = 新 case + `internal/cli/upgrade.go`；版本经 `-ldflags -X main.version` 注入 `main.version`。
- 版本号单一来源是 git tag（Taskfile VERSION 变量）。
- release 资产是裸二进制（非压缩包），下载后无需解包。
- 现有 `update` 命令负责 `.trellis/` 模板三向合并，与二进制升级是两个维度，互不替代。

## Requirements

1. **规格修订（先行）**：需求规格升版 v0.1.3，新增修订记录；§1.4 / §3.4 / §6.2 / §14 四处标注裁决被推翻（保留编号）；追加 §29 定义 upgrade 行为与边界。
2. **命令行为**：`specrune upgrade`
   - 请求 `https://api.github.com/repos/jsfaint/SpecRune/releases/latest`；`GITHUB_TOKEN` / `GH_TOKEN` 存在时挂 Bearer 头（私有仓阶段必需，覆盖 API 与资产下载）。
   - 比较本地版本与最新 tag：已是最新 → 提示并退出 0；本地为 dev 版（无 tag 构建）→ 直接升级。
   - 按 GOOS/GOARCH 选资产下载；下载到同目录临时文件，SHA256 与 `checksums.txt` 比对通过后替换。
   - 替换策略（Windows 兼容）：运行中的 exe 不能被覆盖写入但**可以被改名**——旧文件 rename 为 `.old`，新文件 rename 落位；`.old` 清理失败（Windows 上运行中被占用）静默容忍。
   - `--check`：只查询并报告最新版本，不下载不替换。
   - 全程失败安全：任何一步失败，本地现有二进制必须原样可用。
3. **输出**：走 ui 层反馈行语法（§20）；`--check` 支持人读输出即可（不引入 --json，非数据查询类命令）。

## Acceptance Criteria

- [x] `docs/需求规格.md` 修订后四处旧锚点均可追溯到推翻记录，新 §29 编号追加且不重排既有 §N。
- [x] `specrune upgrade --check` 在有网环境报告最新版本号（真网实测：`可升级: 0.1.0-dev -> v0.1.5`）；已是最新时 `specrune upgrade` 提示「已是最新」退出 0（单测 TestUpgradeAlreadyLatest）。
- [x] 校验失败 / 网络中断 / API 失败时，退出码非 0，本地二进制 byte 级不变（单测 TestUpgradeChecksumMismatchKeepsOldBinary / TestUpgradeAPIDown）。
- [x] 升级成功后 `specrune version` 输出新版本号（真机实测输出 v0.1.5）。
- [x] 单测覆盖：版本比较（tag 前缀、dev 后缀、多位数字段）、资产名解析（含 windows .exe）、checksums.txt 解析；网络交互经注入的 HTTP client（httptest）测试，不触网。
- [x] `go test ./...` 与 `golangci-lint run ./...` 在 core/ 下全绿（另过 `go fix -diff`，仅余规格已记录的既有误报）。

## Out of Scope

- 不做自动检查更新（后台/启动时联网）、prerelease/beta 通道、增量更新、回滚命令、checksum 签名校验（release 本身未签名）。
- 不在升级后自动执行 `update`（模板三向合并）——升级成功后仅打印一行提示建议用户按需运行 `specrune update`。

## Open Questions

（无——唯一规格层决策「推翻 v0.1.1」已由请求本身给出，其余均为有既定默认的可逆实现细节。）
