# specrune-finish-work 命令收敛为薄指针

## Goal

`plugins/claude` 同时发布 `commands/specrune-finish-work.md`（70 行）与
`skills/specrune-finish-work/SKILL.md`（73 行），两份正文近逐字相同。安装后
Claude Code 把两者分别注册成 command 和 skill，`/specrune-finish-work` 出现两个
同名入口，description 还各说各话；两份副本也会随时间各改各的分叉
（issue SpecRune/SpecRune#119）。

把命令正文收敛为薄指针，与 `specrune-next` 的处理方式一致，让技能成为唯一事实
来源。

## Confirmed Facts

- `specrune-claude@0.10.0`、`0.10.1` 两个 tarball 均含
  `package/commands/specrune-finish-work.md`（70 行）与
  `package/skills/specrune-finish-work/SKILL.md`（73 行），已解包核对。
- `diff` 两份正文只有三处差异：frontmatter（技能多 `name:`，两份 description
  措辞不同）、技能多 `**Project gate**` 段落、技能多
  `Spec updates are not done here — load specrune-update-spec for those.`；
  其余约 65 行逐字相同。
- 三条落盘路径互不知情：命令由安装器 `templateFiles()` 的
  `listMarkdown(COMMANDS_REL, "commands")` 写入；技能由 `specrune skills install
  --adapter claude` 另写一份（`plugins/claude/src/install.mjs` 注释写明「技能不再
  由安装器复制……本安装器不读取」）。
- 三个命令中只有 `specrune-finish-work` 真重叠：`specrune-next` 的命令本是 37 行
  薄指针（技能里写着「the `/specrune-start` and `/specrune-next` commands point
  here instead of repeating it」），`specrune-start` 没有同名技能。
- 只有 `plugins/claude` 包内带 `skills/` 目录；`opencode`、`pi` 的 finish-work
  命令是 66 行完整正文、包内无同名技能，`codex` 无 commands，因此该问题仅限 claude。
- `plugins/claude/src/install.mjs` 不读包内 `skills/`；README 称其为「旧版安装器的
  兼容副本」，新版技能正文由 CLI 的 `specrune skills install` 链接/复制。
- `plugins/claude/test/package.test.mjs:34-43` 断言 commands 清单为三个文件且每个
  都有 `^---\ndescription: .+\n---\n\n` frontmatter——薄指针保留文件名与
  frontmatter 即可满足，无需改测试。
- 实测 `specrune-claude status` 会把用户改过的命令标为 `已修改`；`install`（无
  `--force`）保留用户改动，`install --force` 会把 70 行重复正文写回。

## Requirements

1. 把 `plugins/claude/commands/specrune-finish-work.md` 正文改为薄指针：保留
   frontmatter，正文只交代「加载并执行 `specrune-finish-work` 技能」，不再复述
   步骤、命令序列或约束。
2. 指针措辞与 `specrune-next` 的既有表述保持一致（命令指向技能，不重复内容），
   并保证 `/specrune-finish-work` 入口在技能未安装时仍有可读指引。
3. 命令的 `description` 与技能的 `description` 不再对同一件事给出两套说法。
4. 不动 `skills/specrune-finish-work/SKILL.md` 正文——它是唯一事实来源。
5. 不改安装器落盘逻辑（`install.mjs`），本次只收敛命令文本。

## 验收标准

- [ ] `plugins/claude/commands/specrune-finish-work.md` 不再包含收尾步骤正文（无 `specrune session record` / `specrune task archive` 命令序列），改为指向 `specrune-finish-work` 技能
- [ ] 该命令文件仍以 `---\ndescription: .+\n---\n\n` 开头，且文件名不变
- [ ] 命令与技能的 description 不再对同一入口给出互相冲突的定位
- [ ] `plugins/claude/skills/specrune-finish-work/SKILL.md` 全文未改动
- [ ] `cd plugins/claude && npm test` 全绿
- [ ] `git diff --stat` 只涉及 `plugins/claude/commands/specrune-finish-work.md` 与任务记录文件

## Out of Scope

- 删除 `commands/specrune-finish-work.md`：包内 `skills/` 是旧版安装器兼容副本，
  技能未安装时命令入口仍需可用；删文件会让入口消失，故选择薄指针。
- 删除或缩减包内整个 `skills/` 目录（11 个技能）：那是独立的兼容性决策，需单独评估。
- 调整 `install --force` 覆盖用户改动的行为：属安装器语义，改它会影响所有受管文件。
- 修改其他宿主（opencode / pi / codex / dsh）的命令形态：它们没有同名技能冲突。
- 统一其他技能与命令之间的措辞。

## Open Questions

- 无。
