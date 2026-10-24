# 研究：为什么「捡回 canceled 需要两条命令」当初判错

来源：`req:consistency#breadcrumb-contract` 的 R5 历史段，2026-10-24 规格清淤时从规格正文搬出。
规格只留现行指引（一条命令），历史留在这里。任务本体见 `../prd.md` 的 F1–F3。

## 当时的判断

`canceled` 块给的是 `set-status in_progress` + `task start` **两条都要**，理由是
「`recordStartState` 只翻 `planning`」。

## 为什么这个判断错

- **前提本身对，结论错。** `recordStartState` 当时确实只翻 `planning`；但那条缺口要补的是
  **实现**（给 `recordStartState` 加 `canceled → in_progress` 分支），而不是把缺口写成
  使用者必须照做的两条命令。观察到的现象被当成了契约。
- **两条命令的乘法是死路。** `task start` 一个 canceled 任务会保留 canceled（指针绑上了、
  状态没翻）；而 `FinishTask` 拒绝 canceled。模型按 `start` 开工，干完活收尾时被守卫挡回来，
  块又没给出下一步。单给 `set-status in_progress` 也不行——它只翻状态不绑指针，`DeriveWorkflowStatus`
  从指针读，面包屑仍落 `no_task`。
- **错在把「各解决一半」当成设计。** 两条命令各自补丁化地绕过一处实现缺口，合起来才走通，
  于是被记录成「必须两条」。正确落点是把两半并在一次写入里（`req:task-workflow#start-revives-contract` R1）。

## 教训

**观察到两条命令才能走通时，先问「这是契约还是两个 bug 相乘」。** 使用者必须记住的命令组合，
通常标记的是实现缺了一处状态转换，而不是流程真的需要两步。
