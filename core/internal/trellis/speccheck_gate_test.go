package trellis

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 闸门测试的运行契约（design.md D4，2026-10-06 check 阶段实测）：
//
// 本测试读的是 **module 外**的真实规格树（仓库根 .trellis/spec/ 与
// docs/需求规格.md，repoRoot = 包目录回退三级）。go test 的结果缓存只复核
// module 内的文件——cmd/go 的 computeTestInputsID 对 testlog 里模块外的
// open/stat 条目直接跳过——所以「只改规格、不改 Go 代码」时，裸
// `go test ./...` 会回放陈旧绿，本测试被缓存跳过、根本不执行。
//
// 因此新鲜性不靠测试自身（缓存命中时测试代码一行都不跑，进程内无解），
// 而由调用层保证：Taskfile test 任务首行 `go test -run '^TestSpecCheckGate'
// -count=1 ./internal/trellis/`。`-count=1` 是 go help test 文档化的非缓存
// 旗标，该行恒真跑且先行红灯；后续全量 `go test ./...` 照常吃缓存，其余
// 测试零损失。守护测试 TestSpecCheckGateNamesMatchRunnerRegex 锁住这行的
// 存活与匹配面。
//
// 残余洞（明示接受）：绕过 task test 直接 `go test ./...`，对纯规格改动
// 仍可能看到陈旧绿——根因是 module 边界，测试内无解；门禁结论一律以
// task test / `specs --check` 为准。

// gateTestPrefix 是 Taskfile test 首行 `-run` 的匹配前缀：本文件的测试名
// 必须都落在这个前缀下，首行才能把本文件的测试一次跑全（见文件头注与
// TestSpecCheckGateNamesMatchRunnerRegex）。
const gateTestPrefix = "TestSpecCheckGate"

// TestSpecCheckGateIsGreen 是需求规格 §12 的 CI 闸门：拿**本仓真实**的
// `.trellis/spec/` 与 `docs/需求规格.md` 跑 CheckSpecRefs，随 `task test`
// 自动执行。
//
// 病根与单一机制（design.md D1）：此前 CheckSpecRefs 只有 speccheck_test.go
// 里的夹具覆盖，真实树全靠人记得跑 `specs --check`。本测试让闸门在
// `go test ./...` 里恒跑——不另设 Taskfile 目标、不接 ci.yml，两套机制必然
// 漂移，一套机制才无逃生口。
//
// 只读测试：CheckSpecRefs 对 repoRoot 只读不写，不需要清理。
func TestSpecCheckGateIsGreen(t *testing.T) {
	// go test 以包目录（core/internal/trellis）为 cwd，回退三级到仓库根；
	// 两级落在 core/ 上，那儿没有 .trellis。与本包 breadcrumb_content_test.go
	// 的 installedBlocks、workflow_consistency_test.go 的 installedWorkflowMD
	// 同一锚点约定。
	root := filepath.Join("..", "..", "..")

	// 锚点自证（design.md D2）：先证明「树真的在这」，再谈校验结果。
	// 标记缺失必须 t.Fatal 而不是 t.Skip——`.trellis/spec/` 或需求规格被
	// 改名/移动时，跳过会让闸门无声熄灭，复刻本任务要消灭的「靠人记得跑」
	// 失效形态。找不到树本身就是锚点契约被破坏的信号。
	// 两条标记分别对应 CheckSpecRefs 的两类输入：规格树（路径与 index 检查）
	// 与需求规格文档（§N 检查的对齐目标 RequirementDocRel）。文档缺失时
	// § 检查会静默跳过（§12.3），所以文档的存在性必须在这里单独钉住，
	// 否则「§ 检查恒生效」没有证据。
	specRoot := SpecDir(root, "")
	if info, err := os.Stat(specRoot); err != nil {
		t.Fatalf("仓库根锚点缺失: %s 不存在（%v）。本测试以包目录相对路径 %s 定位仓库根，"+
			"这是 CI 闸门的锚点契约：标记缺失说明仓库布局变了，闸门必须失败而非跳过，"+
			"否则规格引用检查会无声失效。请核对锚点或更新本测试。",
			specRoot, err, root)
	} else if !info.IsDir() {
		t.Fatalf("仓库根锚点损坏: %s 不是目录。锚点契约要求此处是规格树根，"+
			"闸门必须失败而非跳过。", specRoot)
	}
	reqDoc := filepath.Join(root, RequirementDocRel)
	if _, err := os.Stat(reqDoc); err != nil {
		t.Fatalf("仓库根锚点缺失: %s 不存在（%v）。需求规格是 §N 引用的对齐目标，"+
			"它缺失时 CheckSpecRefs 会静默跳过 § 检查（§12.3）——锚点契约的存在正是为了让"+
			"「检查被静默跳过」不可能发生。请核对仓库布局。", reqDoc, err)
	}

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatalf("CheckSpecRefs 对真实树执行失败（repoRoot=%s）: %v", root, err)
	}

	// 判真错误与 CLI 退出码共用同一入口 IsExampleRef（design.md D3）：
	// path-example 是 §12.5 设计内的文档示例分类（占位模式、机器本地路径、
	// 已核对过的行号锚点等），解析不出是应该的，不计入闸门。在测试里另写
	// 一份过滤逻辑，迟早与 CLI 漂移成两套标准。
	var real []RefProblem
	for _, p := range problems {
		if !IsExampleRef(p) {
			real = append(real, p)
		}
	}
	if len(real) == 0 {
		return
	}

	// 失败输出与 CLI 正文（cli/context.go specsCheck）逐列同形：
	// specPath:L行  [类型] 引用  说明。红的时候不用再跑一遍 CLI；
	// 示例分类项一并列出（§12.5：分类不是隐藏，供人眼审计）。
	var b strings.Builder
	for _, p := range problems {
		b.WriteString(p.SpecPath)
		if p.Line > 0 {
			fmt.Fprintf(&b, ":L%d", p.Line)
		}
		fmt.Fprintf(&b, "  [%s] %s  %s\n", p.Kind, p.Ref, p.Message)
	}
	t.Fatalf("规格树存在 %d 条悬空引用——CI 闸门红线（§12）。\n%s"+
		"以上共 %d 条：真错误 %d（闸门失败原因）、文档示例 %d（§12.5 豁免，不计入）。"+
		"修复规格文件里的悬空引用后重跑；全量分类视图也可用 "+
		"`go run ./cmd/specrune specs --check` 查看。",
		len(real), b.String(), len(problems), len(real), len(problems)-len(real))
}

// TestSpecCheckGateNamesMatchRunnerRegex 锁住闸门的新鲜性契约（文件头注）：
//
//  1. 本文件所有测试函数名都以 gateTestPrefix 开头——Taskfile test 首行的
//     `-run '^TestSpecCheckGate'` 只跑这个前缀，谁改了名谁就把测试从首行
//     的匹配面里摘出去，闸门静默熄灭（本任务要消灭的失效形态的变体）。
//  2. Taskfile 的闸门前置行存在，且 `-count=1` 与包路径与 `-run` **同一行**——
//     断言按行收紧而非全文 Contains：Taskfile 的注释里也有 `-count=1` 字样，
//     全文匹配时「命令行丢了 -count=1、注释还在」的破坏照样绿（2026-10-06
//     变异实测）。新鲜性契约的载体是那一行命令，三要素缺一不可。
//
// 本测试读的是 module 内的自己 + module 外的 Taskfile.yml：前者在缓存键里
// （改本文件必触发新鲜跑），后者不在（只改 Taskfile 时本测试可能吃缓存绿），
// 所以第 2 条是尽力防护而非硬保证——真正的硬保证是首行恒真跑这一事实本身。
// 验证本测试的红灯也必须 -count=1，理由同上。
func TestSpecCheckGateNamesMatchRunnerRegex(t *testing.T) {
	src, err := os.ReadFile("speccheck_gate_test.go")
	if err != nil {
		t.Fatalf("读闸门测试自身失败（文件名被改？Taskfile 首行按包级 -run 前缀匹配，"+
			"改名须同批核对契约）: %v", err)
	}
	funcRe := regexp.MustCompile(`(?m)^func (Test\w+)\(t \*testing\.T\)`)
	var offenders []string
	for _, m := range funcRe.FindAllStringSubmatch(string(src), -1) {
		if !strings.HasPrefix(m[1], gateTestPrefix) {
			offenders = append(offenders, m[1])
		}
	}
	if len(offenders) > 0 {
		t.Fatalf("本文件的测试名必须以 %s 开头，脱钩者: %v。"+
			"Taskfile test 首行用 `-run '^%s' -count=1` 保证本文件的测试恒新鲜执行"+
			"（原因见本文件头注的缓存契约），改名等于把它摘出匹配面。",
			gateTestPrefix, offenders, gateTestPrefix)
	}

	taskfile, err := os.ReadFile(filepath.Join("..", "..", "..", "Taskfile.yml"))
	if err != nil {
		t.Fatalf("读 Taskfile.yml 失败: %v", err)
	}
	// 先定位前置行（含 -run 正则的那一行），再要求三要素同行齐全；
	// 行整体被删时找不到前置行，同样红。
	var runnerLine string
	for _, line := range strings.Split(string(taskfile), "\n") {
		if strings.Contains(line, "-run '^"+gateTestPrefix+"'") {
			runnerLine = line
			break
		}
	}
	if runnerLine == "" {
		t.Fatalf("Taskfile.yml 里找不到 -run '^%s' 的闸门前置行——新鲜性契约被破坏。"+
			"test 任务首行的 `-run '^%s' -count=1` 不是冗余：本测试读的规格树在 "+
			"module 外，go test 结果缓存看不见它，没有这一行就会回放陈旧绿"+
			"（详见本文件头注）。要动这行先读缓存契约再动手。",
			gateTestPrefix, gateTestPrefix)
	}
	for _, token := range []string{"-count=1", "./internal/trellis/"} {
		if !strings.Contains(runnerLine, token) {
			t.Fatalf("Taskfile 闸门前置行缺 %q（行内容: %s）。"+
				"新鲜性契约要求 -run、-count=1、包路径同行齐全——注释里的字样不算数，"+
				"缺 -count=1 时前置行会被缓存回放成陈旧绿（详见本文件头注）。",
				token, runnerLine)
		}
	}
}
