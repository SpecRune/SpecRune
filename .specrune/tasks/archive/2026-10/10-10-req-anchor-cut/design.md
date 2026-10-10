# design.md — 全仓引用切锚与 §N 别名移除

架构基线见父任务 `design.md`（锚点语法 §3、映射表生命周期 §4、speccheck 改造 §5）。

## 1. 改写脚本契约

```
映射来源：.specrune/spec/requirements/anchors.json（§N → file#slug，子① 产物）
句式：把「需求规格 §X」/「规格 §X」/「（§X）」里的 §X 替换为 req:<file>#<slug>；
      「需求规格 」前缀一并去掉——`需求规格 req:…` 是别扭的读法。
覆盖面（白名单）：core/** · .specrune/spec/backend/** · .specrune/spec/requirements/**
                  · Taskfile.yml · docs/功能对比-与上游Trellis.md · AGENTS.md
排除（冻结）：    .specrune/tasks/** · .specrune/sessions/** · .specrune/spec/**/decisions/**
幂等：重跑无变化（已 req: 的位置不再匹配 §\d）
兜底：映射缺失的 token **不改并列出**，交人裁定——静默删除等于让引用凭空消失
```

只重写**已确立的引用句式**，不在散文里搜裸 `#`。`§N`（字母 N，无数值）这类描述性写法
不匹配 `§\d`，保持原样。

## 2. embed 源与生成实例（R7）

实测生成实例与 embed 源**逐字节同物**：`.pi/extensions/specrune/index.ts` ≡
`core/internal/trellis/piplatform/extension.ts`（71423 B，哈希相同）；
`.opencode/plugins/specrune.ts` ≡ `core/internal/trellis/ocplatform/plugin.ts` 同理。

流程：**改源 → `task build` 重建二进制 → `specrune update --dry-run` 看清单 → `-y` 应用**
（未改动的实例按新模板覆盖）→ 提交 `.template-hashes.json` 与 `.version`。

顺序不可颠倒：`update` 用的是**当前二进制里**的模板，不先重建就等于拿旧模板重生成。

## 3. 别名移除的边界

| 面 | 处置 |
|---|---|
| `speccheck` 的 §N 解析 | 删：`anchors.json` 读取 + 逐级剥离回退；只留 `req:<file>#<slug>` |
| `anchors.json` | 删 |
| `requirements/consistency.md` §12 | §N 解析段改成「只认 `req:`」 |
| `requirements/index.md` 的过渡期说明 | 删 |
| `AGENTS.md` 别名段 | 删 |
| `decisions/**` 与 `decisionrecord.go` 的历史 §N | **不动**（豁免校验的历史文档） |

前置条件：**改写必须完整**。任何残留 `§N` 在别名移除后即成为未解析引用 → 闸门红。

## 4. 备选方案

| 备选 | 为什么否决 |
|---|---|
| 让 `§N` 别名长期并存 | 双锚点长期并存 = 两套身份，正是本次要消灭的；且 `anchors.json` 要永久维护 |
| 手工逐条改写 | 849 处 Go + 169 处 spec，人眼逐条必漏；机械活交给脚本 + 闸门兜底 |
| 先移除别名再改写 | 中间态所有 `§N` 立即变未解析，闸门整片红，无法分辨真实回归 |
| 只改 Go、不改 spec 内的 `§N` | spec 里的 `§N` 会成为唯一残留面，别名就永远删不掉 |
| 不重建二进制、直接编辑生成实例 | 会被下一次 `specrune update` 按旧模板覆盖，且源与实例分叉 |
| 顺带把 `decisions/**` 的历史 §N 也改写 | 那是历史事实陈述；改写等于篡改记录（§44.4 明文豁免） |

## 5. 风险

| 风险 | 缓解 |
|---|---|
| 脚本误伤散文里的 `§N` | 只匹配已确立句式；改完全仓 `rg '§\d'` 复核 |
| 映射缺失的 token 被静默丢弃 | 兜底规则：不改并列出，人工裁定 |
| embed 源与实例分叉 | 改源后统一走 `update` 重生成；验收要求逐字节一致 |
| 别名移除过早 | 改写完整并闸门绿之后才移除；顺序写死在本文件 §3 |
| 生成实例被 `update` 判为"用户已改"而跳过 | 若实例当前与模板哈希一致则视为未改动；`--dry-run` 先确认清单 |
