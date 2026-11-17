# Design — PR#111 修评审意见

## 架构与边界

三处改动，都在 panel 层：

| 改动 | 文件 | 性质 |
|---|---|---|
| clone 失败补 ok:false | `plugins/dsh/panel/lib/index.js` | 路由返回契约（与已有「多/零新增」分支对齐） |
| 三节规范 | `.specrune/spec/backend/dsh-panel-state.md` | 文档（从主线搬回） |
| 落点判定测试 | `plugins/dsh/panel/test/` 新增 | 测试 |

前端 `client.js` **不改**——它的判定 `if (r.ok === false || r.error) throw` 已经是对的，
缺的是后端没给这两个字段。

## 数据流

```
前端 onClick → chain(steps(...))
  → api.cloneProject(url, parent)          client.js:81
  → POST /specrune/project/clone           index.js:1227
  → runGitLong(parent, "clone", url_)
  → 失败分支 return reply(res, 500, {...})   ← 这里缺 ok:false / error
  → api.post 不看 HTTP 状态                  client.js:69
  → chain 判定 if (r.ok === false || r.error) throw   client.js:2075
```

修法就是让失败分支带上 `ok:false` + `error`，让链路的既有判定生效。

## 契约

**clone 路由的返回形状统一**（成功与三种失败）：

```
成功：            { ok: true, dir, exitCode, out, err }
git 失败：        { ok: false, error, exitCode, out, err }     ← 本次补
多新增目录：      { ok: false, error, exitCode, out, err }     ← 已有
零可判定：        { ok: false, error, exitCode, out, err }     ← 已有
parent 不可用：   { error }（400）                              ← 已有
```

## 备选方案

| 方案 | 为什么不选 |
|---|---|
| **A. 后端补 ok:false/error**（采用） | 与已有两个失败分支一致；前端判定已就绪，零前端改动。评审给的就是这条。 |
| B. 前端改成看 HTTP 状态码 | 要改 `api.post` 的通用封装，影响所有调用方；且与既有 `ok:false` 约定不一致。 |
| C. 两边都改 | 冗余；`ok:false` 已足够表达，改封装是过度设计。 |

**三节规范**：直接从主线 `fix/panel-wizard-step-fn` 的 `dsh-panel-state.md` 搬
（`#wizard-chain`、`#panel-deploy-to-runtime`、`#panel-git-timeout`），因为那份是经
四轮评审、与实现逐条核对过的。搬完需核对三节内容与本分支代码一致（本分支的
`runGitLong`/`advanceDir` 与主线相同）。

## 风险与回滚

| 风险 | 处置 |
|---|---|
| 补 ok:false 改变失败时的前端行为（原来静默继续，现在抛错） | 这正是要修的行为；但需确认没有调用方依赖「失败也继续」 |
| 规范从主线搬可能带上主线特有的内容 | 搬完核对：只留与本分支代码相关的断言，去掉主线私有细节 |
| 新测试可能与既有 hosts.test.mjs 冲突 | 复用它已有的假 ctx / 假 subprocess 模式 |
| 回滚 | `git revert` 单提交 |
