# design: skill 文档按 Agent Skills 规范整改

## 架构与边界

改动面只有三块，互不重叠：

| 面 | 位置 | 权限 |
|---|---|---|
| 技能正文 | `core/internal/trellis/assets/skills/**` | 唯一编辑源 |
| 安装副本 | `.agents/skills/**` | 逐字节镜像，不手改 |
| 闸门 | `core/internal/trellis/skilldocs_gate_test.go`（新增） | 只读断言，不改生产代码 |

不改 `embed.go`：`Skills()` 用 `fs.WalkDir` 走任意深度，新增的 `references/*.md`
自动装入。不改 `doctor_skills.go`：它是运行期诊断，闸门是开发期断言，混在一起会让
`specrune doctor` 在**旧版本用户仓库**上报出他们修不了的错（升级前写入的描述）。

## 数据流与契约

1. 改嵌入源 → `go generate`/提交 → 安装副本同步（本任务手工复制，测试兜底逐字节一致）。
2. 闸门读 `assets.Skills()`，对每条 `SKILL.md` 解析 frontmatter 与正文，断言三件事。
3. 拆分后的 reference 必须**从 SKILL.md 直接链接**（一层），符合官方
   "Keep references one level deep from SKILL.md"。

## 闸门设计

| 闸门 | 判据 | 失败消息要点 |
|---|---|---|
| G1 description 契约 | 长度 ≤ 1024 **字节**（取更严的一端；纯 ASCII 时字符=字节）且非空、无 `<`/`>` 标签形态 | 报实际长度与建议：把「When to use」挪进正文首段 |
| G2 引用完整性 | SKILL.md 正文中所有 `references/<name>.md` 路径必须存在于 `Skills()` 返回的集合 | 报缺失路径，指向"拆完没落文件" |
| G3 引用深度 | 任何 `Rel` 为 `references/a/b` 的三段路径即红 | 报"references 只允许一层" |

G1 为什么不用字符数：官方文档写 1024 characters 且 description 描述形态全为 ASCII；
本仓现有描述也全为 ASCII。取字节数在 ASCII 下等价，在非 ASCII 下更保守——代价是多字
描述会先被拦，这是可接受的。

## 兼容性 / 迁移

- **无版本迁移**：技能文件由 `specrune update` 覆盖，用户本地若改过正文，三路合并会提示。
- `description` 缩短会改变宿主的匹配面：必须保留原有触发词（`/specrune-*` 手势、
  中文触发词、`NOT for` 边界），只删修饰性从句。**这是本任务唯一的真实风险**，用
  "删词不删触发词表"的规则控制。
- 已归档任务里引用了 `.agents/skills/...` 的路径（如 `task-workflow.md` 的锚点表）：
  本次不移动 SKILL.md 位置，不改文件名，只新增 references 与改正文，故这些引用不失效。

## 取舍

不做真模型 eval：「触发是否命中」只能靠宿主行为观察，结构断言只能保证「描述合规且
包含触发词」。把这一层明确写进测试注释，避免后来者误以为已经覆盖了行为。

## 回滚

纯文本改 + 一个新增测试文件。回滚 = `git revert` 单个 commit；安装副本随嵌入源一起回滚。
无磁盘格式、无 CLI 参数、无配置项变化。

## 备选方案

- **A. 把闸门写进 `doctor`**：能让用户侧也检查。否决——doctor 报的是"用户仓库当前状态
  的问题"，而 description 长度是**分发侧**作者的约束；写进 doctor 会在旧版本用户的仓库
  上报出升级后才可能修的错误，且 doctor 的错误语义（`Errors` 会让命令非零退出）会被滥用。
- **B. 用 `sha256` 清单登记 references 文件**：能防"拆完忘提交"。否决——
  `TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource` 已经按逐字节一致逐个校验
  `Skills()` 的全部条目，再登记一份哈希是第二套真相。
- **C. 把 references 全部压成一个 `references.md`**：减少文件数。否决——官方按域组织
  reference 文件的建议与 `meta`/`spec-bootstrap` 的既有形态都指向"一域一文件"，且
  合并后单文件会接近 100 行，反而需要目录。
- **D. 先改 description 再拆 references（两个 commit）**：便于 review。否决——两批改动
  都会触碰同一批 SKILL.md，拆开会制造两次安装副本同步与两次全量测试。
