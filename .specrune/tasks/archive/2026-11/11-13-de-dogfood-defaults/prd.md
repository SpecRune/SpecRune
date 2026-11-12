# PRD: 移除 specs --check 的 Go 注释扫描与 source_roots 配置

## 背景

Go 源码注释扫描是 SpecRune 仓库自己的 dogfood 需求：

- 下游非 Go 项目完全用不到；下游 Go 项目也未必在注释里写 `req:`。
- `spec_check.source_roots` 只是把这个 dogfood 需求包装成产品配置。默认值无论
  写成 `core`、空还是自动发现，都在产品里引入了「下游是 Go 项目」的假设。
- 结论：从产品 `specs --check` 移除 Go 注释扫描，不保留 `source_roots` 配置；
  本仓库的校验留在测试/CI 里。

## 目标

1. `specs --check` 只校验 `.specrune/spec/**/*.md`，不扫描任何 Go 源码根。
2. 不引入、不保留 `spec_check.source_roots` 配置；代码、配置模板与规范文档中都不出现。
3. 本仓库 Go 注释校验留在测试（`TestSpecCheckGate*`），由本仓库 CI 执行。
4. 技能资产与 CLI 帮助去掉本仓库专属示例路径。

## 验收标准

- [ ] `specs --check` 不扫描 Go 源码根；有 Go 项目与无 Go 项目的检查面一致。
- [ ] `source_roots` 不再出现在配置模板、代码、规范文档与本仓库配置文件中。
- [ ] `TestSpecCheckGateRepoGoCommentsAreGreen` / `TestSpecCheckGateGoReqMarkerIsRed` 守护本仓库 Go 注释。
- [ ] 技能资产与 CLI 帮助不含 `core/internal/`、`desktop-remote-terminal` 等本仓库专属示例；embedded 与安装副本一致。
- [ ] `go test ./...` 与 `specs --check` 全部通过。

## 交付物

- 代码、测试与规范文档。
- 技能资产与 CLI 帮助文案。
- 不提交；由用户审查后决定提交。

## 非目标

- 不保留 Go 注释扫描的兼容开关或自动发现。
- 不改变 spec 正文引用检查的类别与退出码语义。
