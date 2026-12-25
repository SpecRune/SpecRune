# 会话记忆：SQLite 三宿主（`internal/mem`）

> 范围：Devin CLI / OpenCode v2 / ZCode（智谱）三个 SQLite 宿主的路径、读取口径与特例。跨宿主总览、不对称性与加宿主流程见 req:core/memory-guidelines#adapter-matrix；读取器的打开策略、三轮回退与写禁令见 req:core/sqlite-reader#signatures。

---

## 范围与触发 {#sqlite-hosts-scope}

改任一 SQLite 适配器、查「宿主装了但 `mem list` 列不出」、查 `mem` 报 schema 不匹配、或新增 SQLite 宿主时读本文件；读取器复用 req:core/sqlite-reader，加宿主四件套见 req:core/memory-guidelines#adding-a-host。

验证：人工审阅（阅读触发说明，不可机械判定）。

---

## 三个 SQLite 宿主 {#sqlite-hosts}

| 宿主 | 路径 | 过滤与特例 |
|---|---|---|
| **Devin CLI** | Unix `$XDG_DATA_HOME/devin/cli`，Windows `%APPDATA%\devin\cli`（**不走 XDG**）；可被 `DEVIN_DB_PATH` 覆盖 | `hidden != 0` 跳过；项目作用域匹配；消息是森林——从主链沿父指针回溯才能丢掉分叉侧枝；**tip 缺失不猜**（不退取最大 id），报 `missingTip` 并告警；秒/毫秒时间戳自动判别；用户消息外的创造性字段不落到堆上 |
| **OpenCode v2** | `$XDG_DATA_HOME/opencode` 或 `~/.local/share/opencode`（**所有平台遵循 XDG**，Windows 落 `%USERPROFILE%\.local\share`）；库路径可被 `OPENCODE_DB` 覆盖，其次 `opencode.db`，再按 mtime 取最新分片库 | 库不存在或路径空 → 返回空且不告警（没装不是问题）；只认 user/assistant/compaction 三类消息，其余丢弃；只支持 v2 两表结构（v1 三表不认）；压缩是独立消息类型；`PhaseSupported: false` |
| **ZCode（智谱）** | `~/.zcode/cli/db/db.sqlite`；**刻意不读**旧 `~/.zcode/v2/sessions/*.json` 与 `rollout/*.jsonl`（非持久 IO 流） | 子代理会话一律排除（在列表处过滤，搜索/提取继承）；**没有「schema 不支持」告警档**；不跳过空 id；分片表没有会话外键，单会话读取先收消息 id 再过滤；时间戳转换带上界判断，非法时间戳退化为无时间戳而不带崩命令 |

验证：go test ./internal/mem（三宿主夹具、过滤与告警断言）。
