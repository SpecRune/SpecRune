# 试跑：写入前检索能否拦住冲突

> 2026-10-10 · 在 worktree `spec-write-time-conflict`（分支 `feat/spec-write-time-conflict`）实测。
> 目的（prd 验收第 4 条）：用一件真实的小改动试跑新的「写入前检索既有描述」步骤，
> 确认它**真的会拦住冲突**，而不只是「提醒注意」。

## 步骤（与 `update-spec` 技能新增步一致）

1. 抽出待写契约的识别词。
2. 两层检索：`rg -n '<token>' .specrune/spec/` + `specrune session log --grep '<token>'`。
3. 逐条判定：同题同规=改指针；同题异规=**冲突**；同词异题=放行。

## 试跑 A —— 一个会与既有契约冲突的真实候选改动

**候选改动**：给 `specs --check` 增加「语义过期检测」（这正是 README/上游 llmwiki 的 Lint 想法，
是一个真实、合理的候选特性）。

**识别词**：`语义`、`过时`、`spec check`、`check-non-goals`。

**检索**：

```
$ rg -n "check-non-goals|语义未过时|不校验引用的" .specrune/spec/requirements/consistency.md
46:### 非目标 {#check-non-goals}
48:- 不校验引用的**内容**正确性（路径存在 ≠ 语义未过时）；
```

```
$ specrune session log --grep 语义
#44 2026-10-05 · C1 终态语义重构：done 合并 + 解绑解绑 · Completed · e2bf01d ...
```

**判定**：命中 `req:consistency#check-non-goals`，其规则是「不校验引用的内容正确性」——
与候选改动**同题异规**，属**冲突**。

**结论**：闸门**拦下**。按步骤 R2，写这份契约前必须先裁决 `#check-non-goals`：
要么显式取代它（新块内写 `取代：req:consistency#check-non-goals`，旧块加墓碑），
要么放弃该改动。**不允许**在 `#check-non-goals` 仍为现行规则时另立一条矛盾的契约——
这正是 prd 要消灭的「同一契约在两个主题文件里各说各话、闸门看不见」。

## 试跑 B —— 本次改动自身（对照组：应当放行）

**候选改动**：就在本任务里，确立 supersedes 显式形态。

**识别词**：`取代：`、`supersedes`、`write-time-conflict`。

**检索**：

```
$ rg -n "取代：|supersedes|write-time-conflict" .specrune/spec/
（无命中：还没有任何契约描述这件事）
```

```
$ rg -n "已由本节取代|已被.*取代" .specrune/spec/requirements/
task-lifecycle.md:434: … req:task-lifecycle#cancel-contract 中 `IsUnboundStatus` 的定义已由本节取代 …
sessions-memory.md:157:> 「读侧双代合并」… 已被 req:sessions-memory#read-side-single-generation 取代 …
sessions-memory.md:302:> req:sessions-memory#record-read-dual-generation … 已被 req:… 取代 …
```

**判定**：没有**同题异规**的现行契约——只有零散的、措辞各异的自发取代句（无统一形态）。
属「无冲突」；本次改动是把这套自发措辞**收敛成显式形态**，不推翻任何现行规则。

**结论**：放行。

## 结论

- 试跑 A 证明步骤**可拦住**真实冲突（不是空转）。
- 试跑 B 证明步骤对**不冲突**的真实改动不误拦。
- 检索成本：两条命令、秒级；被拦下的冲突若靠事后清扫，代价是跨文件比对（曾发生过 `§57` 被两个特性占用而长期无人发现）。
