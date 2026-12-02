# 术语块：给下游项目一份活的词汇约定

## Goal

让 SpecRune 的使用者在「一个概念、两个叫法」时有一个**写下来的落点**，而这个落点本身仍是一块
普通 spec：由 `implement.jsonl` / `check.jsonl` 点名注入、受 `specs --check` 的锚点校验、跟着
概念归属的文件走。词表从活块派生，不落盘。

不引入独立 `glossary.md`：注入按清单逐条点名，独立词表要额外争一个点名名额，而它约束的规则
所在文件本来就会被点名；把术语放进那个文件，两者共享同一次点名。与正文分离的词表还会与正文
脱节——那正是词汇表最常见的腐化方式。

## Confirmed Facts

- `assets/skills/**` 与 `.specrune/spec/**` 对「术语／词汇／统一语言／ubiquitous／glossary」
  原本零命中，无等价机制（地毯检索确认）。
- 注入面由 `implement.jsonl` / `check.jsonl` 逐条点名，未点名的文件不进上下文（req:injection-chain#spec-layering-and-injection）。
- 技能资产有三个安装落位（`core/internal/specrune/assets/skills/`、`.agents/skills/`、
  `plugins/claude/skills/`），闸门 `TestSkillCopiesMatchEmbeddedSourceEverywhere` 要求逐字节一致；
  `.agents/skills` 整目录被 `.specrune/.gitignore` 忽略，只有技能子目录被跟踪。
- 写入时的既有判定表在 `.specrune/spec/write-time-conflict.md` 的 R2：同题同规＝重复、同题异规＝
  冲突、同词异题＝放行、同词同域两义＝漂移、同概念异名＝漂移；`index.md:29-38` 是同一判定的
  散文复述。
- `specrune-spec-health` 的 `description` 是唯一自动唤醒面（req:guides#K3）、预算 1024 字节。

## Requirements

- 术语写成一个普通 spec 块，锚点前缀 `{#term-<word>}`，放在该概念归属的文件里。
- 块内含该概念**要禁用的别名**，但不做机械校验：`specs --check` 不报他处出现的同义词，
  它是散文不是闸门。
- 词表由 `specrune specs --terms` 派生：锚点只认标题行、围栏内的示例不计入，解析复用
  `specs --check` 那一套（`headingLevel` / `headingAnchorRe` / `fencedLines`），不新增闸门。
  技能与文档只写命令名，不再贴正则：正则随技能分发到下游，规则一改就是每份副本各错各的
  且没有信号（本任务的 F2 即如此）。
- 机制的作用域写在文档里：它防的是**已列别名的再次使用**，不负责**发现新别名**；`--terms`
  读 `.specrune/spec/` 整棵树（含 `guides/`），commit message、代码注释与 spec 树之外的文档
  不在其内；`term-` 是约定前缀不是保留命名空间。
- 「同词异题」（两处语境互不相干）仍是放行；只有同一 seam 两侧各指一个实体时才算漂移，
  处置是给两侧各起一个名字，不是禁掉这个词。
- 用户说「检查术语漂移」时 `specrune-spec-health` 必须能被自动唤醒。

## Acceptance Criteria

- [x] `specrune-update-spec` 的 `references/code-spec-shape.md` 有一个 `## Naming a concept`
      段，给出完整的 `{#term-<word>}` 示例块，并说明锚点前缀即整个词汇机制、不另立文件
- [x] `references/targets.md` 的路由表能把「一个概念两种拼法」路由到术语块
- [x] `specrune-update-spec/SKILL.md` 的检索步骤要求写 term 块时把待禁用别名一并检索，且每个
      别名必须已在树里真实出现；"Where it goes" 点名 term 块形状
- [x] `specrune-spec-health` 的信号表有 `Term drift` 行，且 Process 最后一步改为
      `specs --terms` 逐条核对 `Avoid` 行，并写明「列不出来 ≠ 没漂移」
- [x] `specs --terms` 存在：只读投影，输出 `路径:行号 TAB slug TAB 标题 TAB Avoid 行`，
      与 `--check` 共用解析，围栏示例不计入；`--json` 与 `--package` 生效，帮助已登记
- [x] 机制的作用域在技能里写明：只防已列别名、不发现新别名，`--terms` 只扫 `spec/`，
      `term-` 不是保留命名空间
- [x] `specrune-spec-health` 的 `description` 含 `term drift` 与中文触发词「术语漂移检查」，
      三副本逐字节一致，≤1024 字节
- [x] `specrune-setup/references/repository-analysis.md` 的 Pass 2 能识别命名漂移，且明说
      「不要为一个只有一种拼法的词编同义词」
- [x] `.specrune/spec/write-time-conflict.md` 的 R2 判定表把「同词异题／同词同域两义」与
      「同概念、异名」分开（放行 / 漂移 / 漂移），`index.md` 的散文复述同步，不形成第二份真值
- [x] 门禁实跑通过：`go build ./...`、`go vet ./internal/specrune/`、
      `go test ./internal/specrune/ -run 'Skill|SpecCheck|Gate|Term'`、`specrune specs --check`

## Out of Scope

- 预铺空的 `spec/glossary.md` 或术语目录
- 术语进稳定注入段、术语进 `specrune mem`
- `term-alias` 闸门、`--terms --check` 新鲜度校验（等下游真的出现一次因命名漂移返工再谈）
- 用 `specs --terms` 生成或维护独立的词表文件：它的作用是「随时可查」，不是「会被查」
- 要求每个 spec 块都带术语表

## Open Questions

（无）
