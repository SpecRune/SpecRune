# 宿主技能目录：全局私有、项目共享

## Goal

按 scope 区分技能共享范围：global 只写各宿主自己的原生用户目录，project 统一写 `<仓库根>/.agents/skills`；移除 DSH 强制 global 和跨宿主全局安装副作用，并安全迁移旧的全局 `.agents/skills` 安装。

## Confirmed Facts

- DSH 原生用户目录为 `<DSH_HOME>/skills`（默认 `~/.dsh/skills`），项目 `.dsh/skills` 优先于项目 `.agents/skills`；用户原生目录优先于用户 `.agents/skills`。
- Pi 原生用户目录为 `<agent-dir>/skills`（默认 `~/.pi/agent/skills`），项目 `.pi/skills` 优先；`.agents/skills` 是兼容入口。
- OpenCode 原生用户目录为 `~/.config/opencode/skills`，项目 `.opencode/skills` 优先；`.agents/skills` 是兼容入口。
- Codex 原生用户目录就是 `~/.agents/skills`，项目也读取 `.agents/skills`；全局与项目同名技能不合并，可能同时出现在选择器。
- 当前 CLI 把所有 global 安装写到 `~/.agents/skills`，DSH 再额外复制/链接到 `<DSH_HOME>/skills`，并把 project 强制改成 global。
- 现有全局清单记录 `adapters`，移除时只有最后一个 adapter 离开才删除共享文件；删除前校验哈希，用户改动保留并告警。

## Requirements

- global 目标：Codex `~/.agents/skills`；Pi `~/.pi/agent/skills`；OpenCode `~/.config/opencode/skills`；DSH `<DSH_HOME>/skills`（`--skills-dir` 可覆盖）。不再为任何宿主创建额外跨宿主落点。
- project 目标：所有宿主统一 `<仓库根>/.agents/skills`，不再强制 DSH 为 global，也不往 `.pi/skills`、`.opencode/skills`、`.dsh/skills` 安装副本。
- 每个 global 目录有自己的受管清单；install/status/remove 只操作该宿主的原生目录。project 仍用 `.specrune/.state/skills.json` 记录所有 adapter。
- 旧的全局 `.agents/skills` 安装按 adapter 迁移：先写原生目录，再从旧清单摘除该 adapter；只有最后一个 adapter 离开且哈希匹配时才删旧文件，其它 adapter 与用户改动保留并告警。旧 DSH 额外落点是链接或副本时先安全清理再写真实文件，不能沿链接写回旧共享根。`--dry-run` 只报告不写盘。
- 同一宿主在同一项目只启用一种 scope：project 安装检测到该宿主的 global 受管技能时默认拒绝，提示先移除全局或显式迁移；项目 `.pi/skills`、`.opencode/skills`、`.dsh/skills` 出现同名 SpecRune 技能时告警并保留。
- DSH 插件自动安装仍只装 global；DSH/Pi/OpenCode 的命令与角色提示改为“项目 `.agents/skills`、全局各自原生目录”，并保留旧全局 `.agents` 读取兜底。

## 验收标准

- [ ] `skills install --adapter <pi|opencode|dsh> --scope global` 只写各自原生目录，`--adapter codex` 仍写 `~/.agents/skills`；重复执行幂等且不产生额外落点。
- [ ] `skills install --adapter <任意> --scope project` 写 `<仓库>/.agents/skills`，DSH 不再被纠正为 global；同一宿主 global 已受管时 project 安装默认拒绝并给出移除/迁移提示。
- [ ] 旧全局 `.agents/skills` 安装迁移到原生目录时先写后删；其它 adapter 仍受管则保留旧文件，只有最后一个 adapter 且哈希匹配才删除，用户改动保留并告警；链接/副本和 `--dry-run` 安全。
- [ ] DSH/Pi/OpenCode 的命令与角色提示使用项目 `.agents/skills` + 各自全局原生目录，旧全局 `.agents` 可读兜底；同名宿主私有项目技能会告警。
- [ ] Go 与 Node 测试、README 与 `.specrune/spec/` 同步更新并通过。

## 交付物

- 核心 skills 安装器的 global 原生目录矩阵、项目共享根、旧布局迁移与 scope 互斥。
- DSH/Pi/OpenCode 插件提示与读取路径更新，以及对应 Node 测试。
- README 与 `.specrune/spec/` 的 scope/落点/迁移规则更新。

## Out of Scope

- 不改变 Codex 的 `.agents/skills` 落点。
- 不迁移项目级 `.agents/skills`，不删除未受管的技能文件。
- 不改 DSH/Pi/OpenCode 自身的发现优先级，不修改宿主安装包。

## Open Questions

（无）
