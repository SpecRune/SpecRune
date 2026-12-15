# 实施：派生图在中心页的操作收口

> 定案见 design.md：方案 A。

## 第 1 步：host 守卫

- [x] `rpc/graph.ts`：`versionSave` / `versionLoad` / `versionDelete` 在调用 repository 前判派生图 → `blocked`（文案「跟随 SpecRune 任务的派生图实时生成，不存版本」）。
- [x] `rpc/graph.ts`：`rename` 判**源**是派生图 → `blocked`（「派生图名由任务标题决定，不能改名」）。
- [x] `rpc/pack.ts`：`pack/scan` / `pack/export` 判派生图 → `blocked`（「派生图不能导出为包」）。

## 第 2 步：客户端右栏

- [x] `HubWorkflows.tsx`：`derived = selected.source === 'specrune'`；派生图时不渲染 `VersionList`/`TitleEdit`/`TagRow`/`DeleteButton`/导出按钮，改为说明文字 + 「打开」。
- [x] i18n：`hub.derivedLive`（跟随任务实时生成，进度见画布）/ `hub.derivedNoVersion`（不存版本）。

## 第 3 步：测试

- [x] host：五处 `blocked`（版本三端点、rename 源、pack/scan）+ 文件图不变。
- [x] 客户端：SSR 断言派生图右栏无版本/标签/改名/删除/导出，有说明。

## 第 4 步：验证

```bash
cd /Users/dae/Downloads/codes/dsh-workflow-lite
pnpm --config.verify-deps-before-run=false test
pnpm --config.verify-deps-before-run=false exec biome check src/ tests/
pnpm --config.verify-deps-before-run=false exec tsc --noEmit
```

基线：watchKit 1 + listView 2。

## 回滚

- 删守卫 + 恢复右栏渲染；文件图不受影响。
