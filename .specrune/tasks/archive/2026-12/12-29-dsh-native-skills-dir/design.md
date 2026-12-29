# 设计：全局宿主私有、项目共享

## 选择

- `ResolveSkillsTargets` 按 adapter+scope 返回主根：
  - project：`<repo>/.agents/skills`，所有 adapter 相同；manifest 仍在 `.specrune/.state/skills.json`。
  - global：codex=`~/.agents/skills`，pi=`~/.pi/agent/skills`，opencode=`~/.config/opencode/skills`，dsh=`<DSH_HOME>/skills`；manifest 在各自主根下。
- 去掉 DSH 的 extra root 和“project 强制 global”。`--skills-dir` 只作为 DSH global 主根覆盖。
- 新增目标级 manifest 路径/base 助手，Install/Remove/Status 全部走目标自己的根，不再调用全局固定的 `skillsGlobalRoot()`。
- 旧布局迁移只针对 global 非 Codex adapter：读 `~/.agents/skills/.specrune-managed.json`，先清理旧 DSH extra 落点（若是链接/副本），再写原生根，最后从旧 manifest 摘除该 adapter；只有最后一个 adapter 离开才按哈希删旧文件。
- project 安装前检查该 adapter 的 global manifest：非空则报错，除非调用方是 `skills migrate`（内部允许重叠，先写目标后删源）。
- 命令提示：DSH/Pi/OpenCode 使用项目 `.agents/skills` 与各自 global 原生根；读取顺序保留旧 `~/.agents/skills` 兜底。project 下宿主私有目录同名技能只告警，不删除。

## 原因

- 全局共享 `.agents/skills` 会把一个宿主的安装泄漏给其它宿主；原生用户目录只影响该宿主。
- 项目 `.agents/skills` 是四个宿主都支持的 Agent Skills 标准位置，共享范围限定在仓库内，适合作为项目级唯一落点。
- 每个 global 根独立 manifest 让卸载和状态检查边界清晰；project 单一 manifest 继续表达“这个仓库共享一套技能”。

## 代价/权衡

- 全局技能需要按宿主分别安装；不再有一次全局安装覆盖全部宿主。
- Codex 仍用 `~/.agents/skills`，因为这是它唯一的用户级原生目录；同名 global/project 可能重复列出，所以 project 安装默认拒绝重叠。
- 旧布局迁移只清理 SpecRune 清单认领且哈希匹配的文件；其它文件保留。

## 影响范围

`core/internal/specrune/skillsinstall.go`、`skillsmigrate.go`、`doctor_skills.go`、`core/internal/cli/skills.go`、`plugins/{dsh,pi,opencode}` 的提示与测试、README 和 `.specrune/spec/skills-commands.md`。

## 备选方案

- 所有宿主两个 scope 都用原生目录：项目级要分别装多份，且 DSH/Pi/OpenCode 项目原生目录优先级更高，容易与共享项目技能冲突；放弃。
- 保持全局共享 `.agents/skills`，只给 DSH 加原生目录：Pi/OpenCode 仍泄漏到其它宿主；放弃。
- 只改落点不做旧布局迁移：旧 `~/.agents/skills` 会与新原生目录同名并存，Codex 等仍会看到旧副本；放弃。

## 重新评估条件

如果宿主官方移除对项目 `.agents/skills` 的兼容，或某个宿主新增/修改用户级原生目录，需要更新目标矩阵。
