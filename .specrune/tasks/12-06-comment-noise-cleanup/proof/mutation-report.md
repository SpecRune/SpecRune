# 守卫自检报告（mutate.mjs 生成）

基线 master，10 个变异，全部符合预期。

| 变异 | 文件 | 预期 | 实际 | |
|---|---|---|---|---|
| M0a 删一整行普通注释 | core/internal/ui/env.go | 通过 | 通过 | ✔ |
| M0b 删注释里的第一句 | core/internal/specrune/io.go | 通过 | 通过 | ✔ |
| M1 改一个代码 token（nil → false） | core/internal/ui/env.go | 失败（P1） | 失败（✘ P1） | ✔ |
| M2 改一个字符串字面量 | plugins/dsh/locate.js | 失败（P1） | 失败（✘ P1） | ✔ |
| M3 往注释里加字 | core/internal/specrune/io.go | 失败（P2） | 失败（✘ P1 ✘ P2） | ✔ |
| M4 删一行 req: | core/internal/specrune/io.go | 失败（P3） | 失败（✘ P5 ✘ P3） | ✔ |
| M5 改模板字面量内容 | plugins/dsh/panel/lib/client.js | 失败（P1） | 失败（✘ P1） | ✔ |
| M6 删 isolateHome 的理由行（被引原文） | core/internal/mem/api_test.go | 失败（P3） | 失败（✘ P3） | ✔ |
| M7 函数体内多一个空行 | core/internal/ui/env.go | 失败（P1） | 失败（✘ P1） | ✔ |
| M8 把注释里的字换掉（删一个词再加一个词） | core/internal/specrune/io.go | 失败（P2） | 失败（✘ P1 ✘ P2） | ✔ |
