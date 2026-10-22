# update 补装缺失技能与清单失效自愈

## Goal

让 `specrune update` 在清单（`.specrune/.template-hashes.json`）条目缺失或整份失效时，
仍然能把「该有却没有」的受管文件补回来，而不是把缺失读成「用户删了」或「无事可做」。

## Confirmed Facts

- `LoadHashes`（`templatehash.go:63`）对「文件不存在 / JSON 非法 / 非 v2 schema」三种情形
  一律返回空表，与「清单是空的」不可区分。
- `ConfiguredPlatforms`（`managedpaths.go:193`）判定装配的唯一依据是清单里有没有该平台的键。
  清单空 → 全平台失配 → `UpdateTemplateSet` 退化成只有 `config.yaml` / `workflow.md`
  （`managedpaths.go:119-123`）。
- `AnalyzeChanges`（`updater.go:92`）用 `hashes[path] == ""` 区分「清单认识这个文件」与
  「不认识」；清单失效时它把全部受管文件读成「用户删除」或「新文件」。
- 实测复现：`init --opencode` 后删除 `.agents/skills/specrune-board/` 三个文件，
  `update --force` 输出「被你删除（保留删除）」并以「已经是最新的」退出，技能未补回。
- `PlatformTemplates()`（`managedpaths.go:82`）本身是全量的——缺陷不在资产表，
  在「模板集合按清单裁剪」这一步。
- 契约约束：`TestUpdateRespectsUserDeletion`（`cli/lifecycle_test.go:124`）要求
  「清单登记过、磁盘被删」的受管文件不得重建。本任务不推翻它。
- `AllManagedDirs()`（`managedpaths.go:28`）已包含 `platformConfigDirs()`，平台目录本来
  就在受管根清单里，磁盘探测不需要新增目录表。

## Requirements

1. 清单读取必须区分三态：可用 / 不存在 / 存在但不可用（非法 JSON、非 v2 schema）。
   不可用状态必须能被调用方观测，不能与「清单为空」混同。
2. 清单不可用时，`update` 不得把任何受管文件判成 `UserDeleted`——那是「用户明确删除」
   的语义，清单失效给不出这个结论。此类文件一律进冲突队列（保守，不静默覆盖）。
3. `update` 在清单不可用时必须显式告知用户，并说明本次将重建清单。
4. 平台装配判定改为双依据：清单登记过该平台 **或** 磁盘上存在该平台的配置目录。
   共享技能根 `.agents/` 的纳入条件保持「任一真实平台已装配」。
5. 由此，清单里从未登记过的受管文件（典型：升级新增的技能、清单手工剪过或损坏后重建）
   必须进 `New` 桶被补装；清单登记过、磁盘已删的仍按 `UserDeleted` 尊重用户。
6. 不改变 uninstall / ablate 的删除授权边界：删的仍只是清单里登记过的路径。

## Acceptance Criteria

- [ ] 删掉 `.agents/skills/<某技能>/` 全部文件但保留其余清单条目后，`update` 补回该技能；
- [ ] 删除 `workflow.md` 之类「清单登记过」的单文件，`update` 仍判 `UserDeleted` 且不重建；
- [ ] 把 `.template-hashes.json` 写成非法 JSON 后，`update` 补装全部平台与共享技能，
      输出点明清单不可用，且不产生「被你删除」条目；
- [ ] 清单不可用时 `workflow.md` 被改动，`update` 进冲突队列而非静默覆盖；
- [ ] `go build ./...` 与 `go test ./...` 在 `core/` 下全绿；
- [ ] 规格层同步：清单三态语义与装配双判据写进 `.specrune/spec/`，不留在代码注释里。

## Out of Scope

- 不推翻 `TestUpdateRespectsUserDeletion` 的「用户删除不重建」契约；
- 不重构清单 schema（`hashesSchemaVersion` 保持 2），不给清单加迁移版本；
- 不改 `PruneOrphanManifestKeys` 与 `AnalyzeChanges` 的先后顺序（req:scope#manifest-diff-report-only）；
- 不改 uninstall / ablate 的逐条 unlink 授权模型；
- 不处理「清单里登记了但磁盘上被用户改过」——那是既有冲突队列的职责。

## Open Questions

无。`ConfiguredPlatforms` 语义扩宽会让 uninstall / ablate 认领「目录存在但清单没登记」的
平台，但删除面仍受清单约束，净效果是安全边界收窄而非放宽，已在 Requirements 6 钉住。
