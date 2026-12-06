# 删除日志 C 评审：36 个文件、204 条删除——blocker 0 / major 0 / minor 2

统计口径：日志 `deletions-C.log` 共 208 条 `-` 行（123 条只有 `-`、85 条带 `+`）。其中 4 条是行号重锚、不是删除（见下方「日志本身的毛病」），实际删除 204 条 = 整行删 119 + 行内删 85。逐条对照 `git show master:<路径>` 的上下文判的，判据是 design.md §1「删掉这行注释，读者会不会做出错误改动」。

## 开项

| 级别 | 路径 | master 行号 | 被删的文字 | 为什么不该删（或哪里不对） | 建议动作 |
|---|---|---|---|---|---|
| minor | plugins/dsh/locate.js | 1 | `// CLI 二进制定位。` | 文件头的主题句。剩下的首行是「与面板（panel/lib/index.js）同一契约，与宿主桥 plugin.js 的调用点解耦：独立成文件是为了让上游 plugin.js 只留一行 import。」——「同一契约」没有主语，读者要读到第 4 行的「顺序（…）」才知道指的是定位顺序。不会导致错误改动，只是文件头读起来是半句。 | 只需改字，例如「二进制定位的契约与面板（panel/lib/index.js）一致，与宿主桥 plugin.js 的调用点解耦：……」 |
| minor | plugins/pi/src/install.mjs | 310 | `// installedAt 是互斥检测的探针：扩展、agents、prompts 与 settings 挂载都算。` | 整行删。`installedAt(root)` 这个名字读起来像「安装时间」，实际返回的是已落盘文件的相对路径数组（遍历 `templateFiles("")`，再按 `settingsHasOurMount` 补一条 settings）。唯一的调用点是 `detectOtherScope`（master :335）。函数体不长，看得懂；但名字本身在误导，这句话是唯一的纠偏。 | 还原从句：留一句返回值说明（如「返回 root 下已存在的受管文件相对路径；settings 挂载算一条」）。改名不属于本任务。 |

## 日志本身的毛病（不是删除问题，但影响统计）

下面 4 条在日志里只有 `-` 行、没有 `+` 行，看起来像整行删除，其实是行号重锚（hunk 头是 `@@ -N,1 +M,1 @@`）。已核对四处新行号都指向同一份内容：

- `plugins/dsh/panel/lib/client.js` master :3578 → :3567，`lifecycle.go:356` → `349`（`case skipAll:`）
- `plugins/dsh/panel/test/source.test.mjs` master :272 → `updater.go:918`（`oldPath := filepath.Join(...)`，master 在 :922）
- 同文件 master :287 → `lifecycle.go:223`（`fmt.Fprintln(a.Stdout, "═══")`，master 在 :228）
- 同文件 master :312 → `lifecycle.go:349`（同第一条）

A、B 两份日志有同样的毛病（A 1 条、B 14 条）。重出日志时把重锚的 `+` 行也打出来，或单独归成一类。

## 特别核对过、无开项的几类

- **非注释代码行改动**：0。日志 208 条 `-`、85 条 `+` 全是注释行；另拿真实的 `git diff -U0 master` 对过，多出来的只是随注释块一起删掉的空行（9 个文件）。
- **被引用的原文**（`req:` / `ponytail:` / 技能引文）：C 里没有任何 `req:`、`ponytail:`、`TODO` 行被删；断言消息里钉住的原文（`请重新安装本插件（npm i -g specrune-dsh-host）`、`首参必须是单个步骤对象`）都还在。
- **刻意不做什么 / 刻意不测什么**：C 里没有这类说明被删。`goal-host-contract.test.mjs` 的 skip 理由（master :817「交叉编译产物不该把测试判红」）、`source.test.mjs` master :721-722（localStorage 不可用也算通过）都保留。
- **空 catch / 空分支的理由**：没有被删的（`opencode/src/plugin.ts:114`、`pi/src/extension.ts:177`、`pi/src/install.mjs:317` 的理由都还在）。
- **jscompat 例外**：C 里没有出现。
- **实测依据 / 事故记录**：`client.js` master :2130-2131、:2243-2244 两条带日期的事故记录被删。前者无存活的约束；后者的约束在上一行 :2242「首参必须是单个步骤对象」，并且被 `wizard-chain.test.mjs` :97-100 和 `source.test.mjs` 的源码守卫锁着。`opencode/src/plugin.ts` master :573 的上游坑「OpenCode 可能按目录多次实例化插件」在 :1064-1065 原样保留。
- **导出符号的 doc**：C 里没有 Go 文件。JS/TS 导出符号上只删了「名字翻译」句，理由句都在；被删翻译句的 `findOnPathBinary`、`missingBinaryWarning`、`listMarkdown`、`readProfileManifest`、`selectBundle`、`deselectBundle`、`normalizeStateFiles`、`sameMount`、`installedAt` 均未导出。
- **「不再」**：17 条旧注释行含「不再」，改后一行都不剩。逐条看过，没有一处是版本相关的事实；`pi/src/extension.ts` master :263「windowsVerbatimArguments 下 Node 不再替我们转义」改成「不替我们转义」反而更准。
- **日期括注**：`client.js` 38 处（10-19、11-08、11-14 等）与 `panel/lib/index.js` :237、:293，只删日期，约束句都在。`Taskfile.yml` :14 的「（历史教训）」删了，紧跟的约束句保留。
- **「保持迁移前逐字一致」**：`pi/src/install.mjs` master :339、:453 两处。前者的措辞仍被测试锁着；后者的 JSON 字节级兼容理由在 :455-456，「迁移前」的实现已不在仓库里，人类可读输出没有被测试或文档引用，删了不影响判断。

## 评审重点

最值得主会话再看一眼的是 `plugins/dsh/panel/lib/client.js`（50 条，C 里最多）：38 处日期括注加两条带日期的事故记录，我核对后认为都该删，但它是唯一动了「实录」的文件。其次是 `plugins/dsh/plugin.js`（17 条）：master :296 删掉的「子代理派发走的是普通 CLI 子命令」与下一行「当前没有调用点（派发路径已改走桥）」互相矛盾，删掉等于消掉一处假话；:563 的「返回 undefined（不注入）」由 `createRepoRootResolver` 的 doc（:410-412）和实现（:417-438）兜住。五个 `bin/*.mjs` 的文件头、各测试文件里的横幅、三份 `src/install.mjs` 的名字翻译句不用再看。

## 顺带发现（master 即如此，不是这次删除造成的）

- `plugins/dsh/src/install.mjs:354`「形状不明的条目在这里丢掉」与代码不符：`normalizeStateFiles` 遇到任一不合格条目就整份返回 `null`（:359-363），不是逐条丢弃。同段被删掉的「只留下形状合格的条目」是同一个错，删得对；留下的这半句建议一并改准。
