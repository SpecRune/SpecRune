# 对外回复定稿（用户 2026-12-11 过目）

发往 PR #157，建好本任务的 PR 后把 `#<PR>` 换成真实编号；issue #155 下另留一条短评指向同一 PR。合并后关闭二者。

---

接上次说的，技能连同规范、模板一起做完了：#<PR>（分支 `feature/review-verified-mutation-proof`）。

**和你 13:08 那版相比，最终形态有三处不同**，都是早上那条意见之外、做的时候才定下来的：

1. **谁留证据**：不是「只有主会话在两轮之间做」，而是**修复方自证**——implement 子代理或 inline 的主会话修完行为类 blocker/major 后，拿出「测试能抓到这个 bug」的证据：修复前测试因预期原因红，或事后改坏一次看到用例红在断言上，二选一，写进该 finding 的 fix 记录下一行 `Proof:`（带 `file:line`、测试名、哪个断言）。这样 check 轮保持零写入，不用给 Green 第 2 条开「变异不算编辑」的豁免，五宿主 check 定义也不用动。早上第 1 点写的「check 亲手做、逐字节还原不算编辑」作废，以这个为准。
2. **账本行叫 `Proof:`，不叫 `Mutations:`**，挂在 finding 下而不是 Round 级：一轮里多条 finding 各有各的证据，一行放不下；先红的证据也不是变异。
3. **细则拆进了 `references/`**：你那版 SKILL.md 约 13.3 KB，合进当前 master 会被 agent 文本的单文件预算（12288 B）拦红——这道闸门是 #153 之后才加的，你的基线看不到。规则本体留在 SKILL.md（11785 B），操作细节在 `references/mutation-proof.md`，顺手把只在在线模式用的 Cloud mirror 节也下沉了。

同步面：`phase2-review.md` 新增 R7、`subagents.md` 一句、两套模板的 review 与 fix 步骤各半句、安装副本；另加一个守护测试把这些面钉在一起，负例实测 12 处 token 逐一移除都会红。你那段「绿着不等于修好」的解释保留在了 `references/mutation-proof.md` 里。

这个 PR 和 #155 我们合并后关闭；提交说明里会写明 issue #155 的观察与六个案例是这条规则的来源。再次感谢把观察和数据摆出来。

---

issue #155 短评：

> 这条规则已经做进 `specrune-review` 技能与规范：#<PR>（接手自 #157）。范围收窄为「修复改变了运行时行为的 blocker/major」，证据由修复方以 `Proof:` 行留在账本里（先红或变异，二选一）。合并后关闭本 issue。
