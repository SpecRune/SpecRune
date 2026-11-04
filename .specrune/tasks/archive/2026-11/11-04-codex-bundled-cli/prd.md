# Codex 插件自带 specrune 依赖

## Goal

`specrune-codex` 依赖 `specrune`；安装器把平台二进制落到 `.codex/specrune/bin/specrune[.exe]`，并把 `hooks.json` 的命令改写为该绝对路径。用户只装插件、不手动装 CLI。

## Confirmed Facts

- `plugins/codex/hooks.json` 的 `SessionStart` / `UserPromptSubmit` / `SubagentStart` 命令是裸 `specrune codex-hook`。
- 安装器只装项目级 `.codex/`；`hooks.json` 是混合所有权文件，只替换本工具组、保留用户组；卸载只擦本工具组。
- `plugins/codex/package.json` 目前没有 `dependencies`。
- Claude/OpenCode/Pi/DSH 试点已完成；stage 会把 `dependencies.specrune` 重写为 `^<tag>`。
- 当前 tag v0.8.3；Codex 不写全局 `~/.codex/config.toml`。

## Requirements

1. `plugins/codex/package.json` 加 `dependencies.specrune`（源码 `^0.8.3`，stage 重写 `^<tag>`）。
2. 安装器解析平台二进制（`SPECRUNE_BIN` → specrune 锚 → 自身依赖 → fs 兜底），复制到 `<项目根>/.codex/specrune/bin/specrune[.exe]` 并设可执行位；原始字节哈希；缺失时告警并保留裸命令。
3. `hooks.json` 合并：把本工具命令写为 `"<绝对路径>" codex-hook`；识别裸命令与 `<项目根>/.codex/specrune/bin/` 下的绝对命令，命中即替换不追加；保留用户组；非法 JSON 不动；卸载擦除两类命令并删除 `.codex/specrune/`。
4. 文档/CLI：README 改为 `npm i -g specrune-codex` + `specrune-codex install`；CLI 的 Codex 指引同步；说明 `npx` 不持久化。
5. 测试：二进制落盘、hooks 命令重写、用户组保留、升级替换、卸载清理、缺失依赖回退、非法 JSON、dry-run；stage 依赖范围。

## 验收标准

- [ ] `npm i -g specrune-codex` 后，`specrune-codex install` 写出 `.codex/specrune/bin/specrune[.exe]` 并把 hooks 命令改为绝对路径；无需手动装 CLI。
- [ ] 用户 hook 组保留；非法 JSON 不被覆盖；卸载只擦本工具组与二进制。
- [ ] 升级（路径变化）替换旧命令，不重复追加。
- [ ] 缺失依赖时保留裸 `specrune codex-hook` 并告警，回退 PATH。
- [ ] stage 后的 `specrune-codex` 依赖范围与 tag 一致；README/CLI 同步；测试全绿。

## 交付物

- 插件依赖 + 二进制落盘
- hooks 命令重写与擦除
- 测试与文档

## Out of Scope

- 不实际发布 npm 包。
- 不写全局 Codex 配置，不推断 hooks 信任状态。
- 不改 Codex 的 hook 协议与代理行为。

## Open Questions

- 无。
