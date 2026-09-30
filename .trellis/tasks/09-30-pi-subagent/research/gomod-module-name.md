# core/go.mod 模块名

- 来源：`core/go.mod` 第 1 行（直接读取，2026-09-30）
- 模块名：`specrune`

与 `directory-structure.md` 一致：`core/go.mod`（`module specrune`）是唯一 module，
仓库根没有 `go.mod`；所有 go 命令需 `cd core` 后执行。

验证命令：

```bash
head -n 1 core/go.mod   # → module specrune
```
