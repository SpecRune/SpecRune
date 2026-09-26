# 执行记录（2026-09-26）

## 交付（worktree 分支 feat/spec-hygiene）

- `docs/需求规格.md` §13「环境变量继承契约」：分类语义（strip-in-test / propagate /
  test-only / host-native / ts-side）、24 行契约表、扩展侧全量透传备注、守护机制说明。
- `core/internal/cli/env_contract_test.go`：
  - `TestEnvReadsAreContracted`——扫描 core 全部 .go 的 os.Getenv/LookupEnv 字面量，
    未登记变量即红；runtime.Caller 定位仓库根，worktree 与主检出都能跑；
  - `TestDynamicEnvReadsStayContracted`——钉住 4 处常量间接读取点的字面量
    （TRELLIS_CHANNEL_*、TRELLIS_DEVELOPER/CONTEXT_ID、platformProjectEnv 表首尾项）。

## 审计增量（人工盘点遗漏、由守护测试抓出）

- `MEM_UTF8_CORPUS`（utf8lossy_test 语料）
- `SPECRUNE_PLATFORM` / `TRELLIS_PLATFORM`（平台检测覆盖，会话身份依赖透传）
- `platformProjectEnv` 整表 14 个厂商 `*_PROJECT_DIR`（常量间接读取，表序敏感）

## 备注

- strip-in-test 类的剥离目前只覆盖 SPECRUNE_REPO（main_test.go）；其余 strip 类
  （TRELLIS_ALLOW_*、TRELLIS_CHANNEL_ROOT/PROJECT）是「应当剥离」的契约声明，
  尚无统一剥离设施——后续若做测试基建可加 helper，本任务不改运行时。
