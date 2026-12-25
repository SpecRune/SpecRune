# 会话记忆：SQLite 宿主（`internal/mem`）

> 范围：OpenCode v2 的路径、读取口径与特例。跨宿主总览、不对称性与加宿主流程见 req:core/memory-guidelines#adapter-matrix；读取器的打开策略、三轮回退与写禁令见 req:core/sqlite-reader#signatures。

---

## 范围与触发 {#sqlite-hosts-scope}

改 SQLite 适配器、查「宿主装了但 `mem list` 列不出」、查 `mem` 报 schema 不匹配、或新增 SQLite 宿主时读本文件；读取器复用 req:core/sqlite-reader，加宿主四件套见 req:core/memory-guidelines#adding-a-host。

验证：人工审阅（阅读触发说明，不可机械判定）。

---

## SQLite 宿主 {#sqlite-hosts}

| 宿主 | 路径 | 过滤与特例 |
|---|---|---|
| **OpenCode v2** | `$XDG_DATA_HOME/opencode` 或 `~/.local/share/opencode`（**所有平台遵循 XDG**，Windows 落 `%USERPROFILE%\.local\share`）；库路径可被 `OPENCODE_DB` 覆盖，其次 `opencode.db`，再按 mtime 取最新分片库 | 库不存在或路径空 → 返回空且不告警（没装不是问题）；只认 user/assistant/compaction 三类消息，其余丢弃；只支持 v2 两表结构（v1 三表不认）；压缩是独立消息类型；`PhaseSupported: false` |

验证：go test ./internal/mem（宿主夹具、过滤与告警断言）。
