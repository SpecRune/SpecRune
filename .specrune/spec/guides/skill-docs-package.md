# 技能包契约：按 Agent Skills 规范攒 `specrune-*` 技能

> 官方 Agent Skills 规范是上位依据；本文件只登记本仓补充判据、已发生偏离和守护范围。改 `core/internal/install/assets/skills/` 下任何技能正文前读本文。

## 范围与触发

新加技能、拆 `references`、改 `description` 或合并技能职责都触发本契约。`specrune-board` 的 HTML 资产不是指令；共享技能是唯一的人类入口，宿主不安装或注册 SpecRune 工作流命令。

## 签名与宿主发现面

嵌入资产由 `assets.Skills()` 枚举 SKILL.md 与 references；宿主只读 frontmatter 的 `name`/`description`，正文和 references 按需加载。`specrune init/update` 与安装器负责把技能落到下游项目。

## 契约

- K1：`description` 非空、≤1024 字节、无尖括号标签形态；K2：说明做什么和何时用，第三人称；K3：压缩描述时不得丢失已约定的触发词、手势和 NOT for 边界。
- K4：SKILL.md 引用的 references 必须存在；K5：references 只允许一层；K6：正文小于 500 行，超出才拆；不要把触发即要用的步骤/闸门藏进 references。
- K7：技能不得硬编码 workflow 的 `Phase N step N.N` 编号（仅说明编号随模板而异的文字除外）；K8：项目状态路由唯一权威是项目 `.specrune/workflow.md`，`specrune-next` 只做通用加载指引，不复制项目流程表。
- K9：改名必须为所有安装落位登记目录/文件迁移，覆盖所有安装落位（技能根）；漏登记可能用户侧留旧名。
- K10：子代理角色技能的 description 不得排除该子代理；agent 模板点名加载角色技能，给出宿主 skill 工具优先、直接读技能文件的兜底和不可用即停。
- K11：宿主适配器不得重新产出或注册 SpecRune 工作流命令（OpenCode 命令资产、Pi prompts 资产、DSH 的 `specrune-start` / `specrune-next` / `specrune-finish-work`）；技能描述与正文只说明原生技能调用或自然语言触发，不宣传已移除的斜杠入口。
- K12：嵌入技能的 .md 不得点名只存在于 SpecRune 源仓库的路径（如 `core/internal/`、`_test.go`、`cmd/specrune/`、`.specrune-ablation`），否则装到下游后不存在；规则和可下发的检查名可以写，源仓库实现指针不行。

## 校验与守护

结构守护覆盖：description 体积/格式与触发词、references 存在且一层、正文行数与预算、安装副本与嵌入源一致、宿主不重新产出或注册工作流命令、改名迁移覆盖全部落位、子代理模板加载角色技能、嵌入文本不含源仓库路径。具体测试名与判定细节以 `core/internal/specrune` 的 agent-text/技能测试和 `doctor` 为准；结构断言不保证真模型一定会唤醒技能。

## 验证方式

`验证：go test ./internal/specrune ./internal/install`（技能文本预算、引用、副本一致性与源仓库路径守护，如 `TestSkillCopiesMatchEmbeddedSourceEverywhere`）。
