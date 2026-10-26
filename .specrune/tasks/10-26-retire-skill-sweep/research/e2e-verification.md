# 端到端演练记录（真实二进制）

环境：`$env:TEMP\sweep-e2e\proj`，`specrune init --developer Tester --platform pi`（v0.7.0 二进制，
`go build -trimpath -ldflags "-w -s -X main.version=v0.7.0"`）。

演示文件的写入方式很关键：用 `git cat-file blob <9a1fd48^:...> > <目标>` 落字节，
**不要**用 PowerShell `Get-Content | Set-Content -Encoding utf8`——PS 5.1 会加 BOM 并把
逐行对象用空格拼接，落出的文件与退役源不逐字节相同，白名单必然失配，演练会得到
假阴性（文件全被判成「已改动」）。

## 第一次：未改动的副本

```
废弃文件清理：
  × .agents/skills/specrune-start/SKILL.md
  × .agents/skills/specrune-session-insight/SKILL.md
  × .agents/skills/specrune-session-insight/references/cli-quick-reference.md
清理了 3 个已废弃文件。
```

事后 `Test-Path`：
```
start 目录存在: False
session-insight 目录存在: False
```
→ 空技能目录被 `CleanupEmptyDirs` 收掉（AC「删完最后一个文件后空目录被收掉」成立）。

## 第二次：同一文件追加一个字节

```
废弃文件清理：
  ? .agents/skills/specrune-start/SKILL.md（已改动，跳过）
已经是最新的。
文件仍在: True
```
→ 改过的副本保留并单独报告（R4 成立），且不影响其余条目重跑。

`.pi/skills` 根在本机为空（本仓从未有过历史根），该根的三条恒为 `skip-missing`，
与既有 12 条 channel 条目的行为一致；双根覆盖由
`TestRetiredSkillRegistryMatchesAssets` 在条目层面守护。

## 本仓 self-update

新二进制对本仓库跑 `specrune update -y`：`.specrune/.template-hashes.json` 逐键 diff
为 `added [] removed [] changed []`，即退役条目没有让本仓清单产生任何非预期变动。
