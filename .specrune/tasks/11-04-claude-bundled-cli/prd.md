# Claude 插件自带 specrune 依赖

## Goal

`specrune-claude` 依赖 `specrune`；安装器把平台二进制落到 Claude 配置目录，并把 `settings.json` 的 hook 命令改写为该绝对路径。用户只装插件、不手动装 CLI。

## Confirmed Facts

- `plugins/claude/settings.json` 的 `SessionStart` / `UserPromptSubmit` hook 命令是裸 `specrune hook-claude`。
- 安装器 `src/install.mjs` 合并 `settings.json`（hook 与 env，保留用户键），全局写 `~/.claude/`、项目写 `.claude/`；卸载只擦本工具条目。
- `plugins/claude/package.json` 目前没有 `dependencies`。
- OpenCode / Pi 已用「依赖 + 注入绝对路径」模式；DSH 已用「复制二进制到中立目录」模式；stage 已重写 `dependencies.specrune` 为 `^<tag>`。
- 当前 tag v0.8.3。

## Requirements

1. `plugins/claude/package.json` 加 `dependencies.specrune`（源码 `^0.8.3`，stage 重写 `^<tag>`）。
2. 安装器解析平台二进制（`SPECRUNE_BIN` → specrune 锚 → 自身依赖 → fs 兜底），复制到 `<claude-root>/specrune/bin/specrune[.exe]` 并设可执行位；原始字节哈希；缺失时告警并保留裸命令。
3. `settings.json` 合并：把本工具的 hook 命令写为 `"<绝对路径>" hook-claude`（含空格也可执行）；保留用户 hooks/env；非法 JSON 不动；卸载擦除裸命令与 `<claude-root>/specrune/bin/` 下的绝对命令，并在空目录时清理二进制。
4. 文档/CLI：README 改为 `npm i -g specrune-claude` + `specrune-claude install`；CLI 的 Claude 指引同步；说明 `npx` 不持久化。
5. 测试：二进制落盘、hook 命令重写、用户 hook 保留、升级路径替换、卸载清理、缺失依赖回退、非法 JSON；stage 依赖范围。

## 验收标准

- [ ] `npm i -g specrune-claude` 后，`specrune-claude install` 写出 `<claude-root>/specrune/bin/specrune[.exe]` 并把 hook 命令改为绝对路径；无需手动装 CLI。
- [ ] 用户 hooks/env 保留；非法 JSON 不被覆盖；卸载只擦本工具命令与二进制。
- [ ] 升级（路径变化）会替换旧命令，不重复追加。
- [ ] 缺失依赖时保留裸 `specrune hook-claude` 并告警，回退 PATH。
- [ ] stage 后的 `specrune-claude` 依赖范围与 tag 一致；README/CLI 同步；测试全绿。

## 交付物

- 插件依赖 + 二进制落盘
- settings hook 命令重写与擦除
- 测试与文档

## Out of Scope

- 不迁移 Codex。
- 不实际发布 npm 包。
- 不改 Claude 的 hook 协议与代理行为。

## Open Questions

- 无。
