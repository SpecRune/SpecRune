# 会话记忆：SQLite 三宿主（`internal/mem`）

> 范围：Devin CLI / OpenCode v2 / ZCode（智谱）三个 SQLite 宿主的详表——路径解析、schema、
> 过滤与特例。
> 跨宿主总览、三条不对称性、加宿主流程见 req:backend/memory-guidelines#adapter-matrix；
> 读取器的打开方式（三条策略、DSN 转义、指纹与三轮流程）与写禁令见 req:backend/sqlite-reader#signatures。

---

## 范围与触发 {#sqlite-hosts-scope}

| 何时读本文件 | 典型动作 |
|---|---|
| 新增或修改 Devin / OpenCode / ZCode 适配器 | 对照下表「路径 / 关键 schema / 过滤与特例」三列；读取器侧（打开、快照、写禁令）见 req:backend/sqlite-reader#signatures |
| 排查「宿主装了但 `mem list` 列不出」 | 先对照下表路径列，再查 req:backend/memory-guidelines#validation-error-matrix |
| 排查「`mem` 报 schema 不匹配」 | 对照下表「关键 schema」列的必需列 |
| 排查 Devin 的 `missingTip` 告警 | tip 缺失不猜（不退 `max(node_id)`），见下表 Devin 行 |
| 排查 OpenCode「列表为空」 | `dbPath` 空或不存在返回 nil 不告警，是正常路径（见下表 OpenCode 行） |
| 新增一个走 SQLite 的新宿主 | 加宿主四件套见 req:backend/memory-guidelines#adding-a-host；读取器直接复用 req:backend/sqlite-reader |

---

## 三个 SQLite 宿主 {#sqlite-hosts}

| 宿主 | 路径 | 格式 | 关键 schema | 过滤与特例 |
|---|---|---|---|---|
| **Devin CLI** | Unix `$XDG_DATA_HOME/devin/cli/sessions.db`，未设则 `~/.local/share/devin/cli`；Windows `%APPDATA%\devin\cli`（**不是 XDG 下**）；覆盖 `DEVIN_DB_PATH` | SQLite WAL | `sessions{id,working_directory,created_at}` + `{last_activity_at,title,main_chain_id,hidden}`；`message_nodes{session_id,node_id,parent_node_id,chat_message}`，**`created_at` 不在必需列**（缺它按 0 而非报 schema 不匹配） | `hidden != 0` 跳过；`sameProject`；**message_nodes 是森林**——从 `main_chain_id` 沿父指针回溯才能丢掉分叉侧枝；**tip 缺失不猜**（不退而取 `max(node_id)`，那通常是被放弃的分叉），返回 `missingTip` + 告警；秒/毫秒自动判别（cutoff `1e12`）；`ScanTableWhere` 逐行解析，**原始 JSON 从不留在堆上** |
| **OpenCode v2** | `$XDG_DATA_HOME/opencode` 或 `~/.local/share/opencode`（**所有平台都遵循 XDG，Windows 上落 `%USERPROFILE%\.local\share`**）；DB 解析顺序 `OPENCODE_DB` → `opencode.db` → 按 mtime 取最新 `opencode-<channel>.db` | SQLite | `session_v2{id,directory,time_created,time_updated}`（title/parent_id 宽松读取、**不进契约**）；`session_message{id,session_id,type,seq,time_created,data}`。**v2 把 v1 三表迁成两张**，本适配器只认 v2；分片不再有独立 part 表，assistant 分片内联在 `data.content`；压缩是独立消息类型 `type='compaction'` | `dbPath` 空或不存在 → **返回 nil 且不报任何告警**（没装 OpenCode 的机器上列出空列表不是问题）；只认 user/assistant/compaction，其余类型直接丢弃；**`PhaseSupported: false`** |
| **ZCode（智谱）** | `~/.zcode/cli/db/db.sqlite`；**刻意不读**旧 `~/.zcode/v2/sessions/*.json`（已弃用）与 `~/.zcode/cli/rollout/*.jsonl`（会被定期清理的非持久化 IO 流） | SQLite WAL | `session{id,directory,time_created,time_updated}` + `{title,task_type}`；`message{id,session_id,data}`；`part{message_id,data}`。压缩写**两个**标记 | **`task_type === "subagent_child"` 一律排除**（在 `List` 处过滤，search/extract 走的是已列出的 `Session`，结构上继承这条排除）；**没有「schema 不支持」告警档**（注释明写「别顺手补上——那会让告警的 code 与上游不一致」）；**不跳过空 id**；part 表**没有 `session_id`**，单会话读取要「先收出消息 id 再据此过滤」；`zcodeToISO` 比上游多一个上界判断（Infinity 会让 `toISOString()` 抛 RangeError 带崩命令，本实现退化成「没有时间戳」，理由是「一条荒谬的时间戳不该有中止整条命令的权力」） |
