# 设计：specrune-dsh-host 作为 DSH 组合包

## 架构与边界

DSH 的配置是**分层组合**：空根 → 各组合包（`dsh.profile.bundles` 顺序）的 patch → profile 自己的 `cordis.patch.yml` → home patch → `--patch` overlay。组合包是一个 npm 包，manifest 用 `dsh.bundle.patch` 指向自己的 patch 文件；profile 只是“选择哪些组合包”。

本次改动只动 SpecRune 的 DSH 宿主包与安装器：

- 新增 `plugins/dsh/cordis.patch.yml`：把 5 条 `insert` 从安装器的字符串常量搬到包内静态文件。
- `plugins/dsh/package.json`：加 `dsh.bundle.patch`。
- `plugins/dsh/src/install.mjs`：写 profile 的方式从「往 `cordis.patch.yml` 塞受管块」改成「往 `package.json` 的 `dsh.profile.bundles` 登记包名」，并负责旧块迁移。
- 不动 DSH 本体，不动中立目录（`~/.dsh/specrune/`）布局，不动二进制/技能链接。

## 数据流与契约

安装（`specrune-dsh install`）：

1. 中立目录落盘（现状不变）：插件文件 + `package.json`（含 `dsh.bundle.patch`）+ `bin/`。
2. profile 依赖：`<profile>/package.json` 的 `dependencies` 里写 `"specrune-dsh-host": "link:<neutral>"`（现状不变）。
3. **新增**：同文件 `dsh.profile.bundles` 追加 `"specrune-dsh-host"`（已存在则跳过 → 幂等）。
4. **新增**：若 `<profile>/cordis.patch.yml` 里有 `# --- specrune managed ---` 块，整块摘除（含起止注释与前后空行规整），避免同 id 双插。
5. 不写任何 patch 行到 profile patch。

卸载（`specrune-dsh uninstall`）：

1. 从 `dsh.profile.bundles` 移除该包名。
2. 清掉遗留受管块（老装配可能还在）。
3. 移除 `<profile>/node_modules/specrune-dsh-host` 链接与依赖项（现状）。
4. 摘技能链接、删中立目录（现状）。

`status --json`：在现有字段上补 `bundle: { selected: bool, staleBlock: bool }`，让「bundle 已登记 / 还残留旧块」可判定。

DSH 侧消费：`listBundles` 读 profile manifest 的 `bundles` → 解析包 → 读 `dsh.bundle.patch` → 展开 rows；面板「包含的组件 共 N 个」即 rows 数 + 存活条目。

## 兼容与迁移

- **旧装配**（本机 2026-11-13 之前）：profile patch 里有受管块、`dsh.profile.bundles` 里没有该包。重装即迁移，无需手动步骤。
- **双写风险**：若只加 bundle 不摘块，5 条会被插两次（`insert` 追加，id 不覆盖）。迁移顺序必须是「先摘块，再登记」，或至少在同一次写盘里同时完成；实现上先摘块再写 manifest。
- **profile patch 可能不存在**：全新 profile 时不必创建 `cordis.patch.yml`（没有块可摘）。
- **块可能不完整**（只有起或止）：沿用现状的 `incompleteBlockError()` 拒绝，避免误删用户条目。
- **用户条目**：块外的内容逐字保留（现有 `stripManagedBlock` 已有测试）。
- **DSH 版本**：`dsh.bundle` 是 0.2.x 既有能力（clawd 桥、answer-me-with-html 都是这么装的），无新增版本要求。
- **接受的取舍：新建 profile 的基础层**。profile 目录还不存在时，安装器按 DSH `initProfile` 的形态自造 manifest，但 `dsh.profile.bundles` 只写 `["specrune-dsh-host"]`——它不知道 DSH 会给该 profile 套哪个模板。DSH 的 `loadProfile` 只在 `package.json` 不存在时才 `initProfile(dir, template.bundles)`，所以对尚未初始化、名字又在 `PROFILE_TEMPLATES` 里的 profile（如 `web`），先跑 install 会让模板基础 bundles 不再补上；调用方需自己把基础 bundles 加进数组。已初始化的 `desktop` 不受影响（验收只覆盖它），本任务不改安装器行为。

## 备选方案

- **A. 维持现状（profile patch 受管块）**：零改动、已跑通；但面板只能把它当散条，没有「包含的组件」，且卸载靠删块，语义上不是“插件包”。→ 不采用，这正是要修的问题。
- **B. 改成组合包，安装器只登记 bundles（采用）**：符合 DSH 规范，面板显示 5 个组件；代价是安装器要处理旧块迁移，且 profile patch 不再记录 SpecRune（可观测性略降，靠 `status` 补）。
- **C. 两者并存（bundle + 保留块）**：看似兼容，实则同 id 双插导致 loader 重复条目/报错。→ 排除。
- **D. 让 DSH 面板兼容散条分组**：改宿主，超出仓库边界且要跟随上游版本。→ 排除。

## 风险与回滚

- 风险 1：迁移时先登记后摘块 → 同 id 双插，loader 可能报错。缓解：先摘块，再写 manifest；测试锁顺序。
- 风险 2：`dsh.profile.bundles` 是数组，写回时 JSON 重新序列化会改格式。缓解：沿用现有 `writeProfileManifest` 的 2 空格 + 尾换行风格，测试比对整文件。
- 风险 3：profile patch 里块前后有用户注释，摘除时误删。缓解：只删起止行之间的内容与紧邻的一个空行，其余逐字保留；沿用现有测试。
- 回滚：`git revert` 本任务提交；本机层面把 `dsh.profile.bundles` 去掉、把受管块写回即可（备份 `*.bak-pre-bundle-*` 仍在）。
