package specrune

import (
	"fmt"
	"go/scanner"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"specrune/internal/config"
	"specrune/internal/disk"
	"specrune/internal/install"
	"specrune/internal/install/assets"
	"specrune/internal/spec"
	"specrune/internal/task"
)

// 闸门测试的运行契约（design.md D4，2026-10-06 check 阶段实测）：
//
// 本文件承载读 module 外仓库文件的 CI 闸门：spec 树的悬空引用检查（spec.CheckSpecRefs
// + spec.IsExampleRef）与体量预算（spec 文件大小 / 活跃任务清单条目文件大小），以及已安装
// 资产副本与嵌入源的一致性（技能副本）。
// 本测试读的是 **module 外**的真实规格树（仓库根 .specrune/spec/，
// repoRoot = 包目录回退三级）。go test 的结果缓存只复核
// module 内的文件——cmd/go 的 computeTestInputsID 对 testlog 里模块外的
// open/stat 条目直接跳过——所以「只改规格、不改 Go 代码」时，裸
// `go test ./...` 会回放陈旧绿，本测试被缓存跳过、根本不执行。
//
// 因此新鲜性不靠测试自身（缓存命中时测试代码一行都不跑，进程内无解），
// 而由调用层保证：Taskfile test 任务首行 `go test -run '^TestSpecCheckGate'
// -count=1 ./internal/specrune/`。`-count=1` 是 go help test 文档化的非缓存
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

// TestSpecCheckGateIsGreen 是 req:consistency#spec-ref-check 的 CI 闸门：拿**本仓真实**的
// `.specrune/spec/`（单层：根目录是行为权威）跑 spec.CheckSpecRefs，随 `task test`
// 自动执行。Go 注释里的 req: 标记由 TestSpecCheckGateRepoGoCommentsAreGreen
// 单独守护，不属于产品 specs --check 的扫描面。
//
// 病根与单一机制（design.md D1）：此前 CheckSpecRefs 只有 speccheck_test.go
// 里的夹具覆盖，真实树全靠人记得跑 `specs --check`。本测试让闸门在
// `go test ./...` 里恒跑——不另设 Taskfile 目标、不接 ci.yml，两套机制必然
// 漂移，一套机制才无逃生口。
//
// 只读测试：CheckSpecRefs 对 repoRoot 只读不写，不需要清理。
func TestSpecCheckGateIsGreen(t *testing.T) {
	// go test 以包目录（core/internal/specrune）为 cwd，回退三级到仓库根；
	// 两级落在 core/ 上，那儿没有 .specrune。与本包 breadcrumb_content_test.go
	// 的 installedBlocks、workflow_consistency_test.go 的 installedWorkflowMD
	// 同一锚点约定。
	root := filepath.Join("..", "..", "..")

	// 锚点自证（design.md D2）：先证明「树真的在这」，再谈校验结果。
	// 标记缺失必须 t.Fatal 而不是 t.Skip——`.specrune/spec/` 或行为权威层被
	// 改名/移动时，跳过会让闸门无声熄灭，复刻本任务要消灭的「靠人记得跑」
	// 失效形态。找不到树本身就是锚点契约被破坏的信号。
	// 单层规格树：`spec/` 既是规格树根，也是行为权威（散文文件就住在它下面）。
	// req: 检查的对齐目标因此就是 specRoot 本身——这两次 Stat 现在是同一个目录，
	// 但两次断言各说各的契约（「树在」与「权威落点在」），合并会丢掉后者的语义。
	specRoot := disk.SpecDir(root, "")
	if info, err := os.Stat(specRoot); err != nil {
		t.Fatalf("仓库根锚点缺失: %s 不存在（%v）。本测试以包目录相对路径 %s 定位仓库根，"+
			"这是 CI 闸门的锚点契约：标记缺失说明仓库布局变了，闸门必须失败而非跳过，"+
			"否则规格引用检查会无声失效。请核对锚点或更新本测试。",
			specRoot, err, root)
	} else if !info.IsDir() {
		t.Fatalf("仓库根锚点损坏: %s 不是目录。锚点契约要求此处是规格树根，"+
			"闸门必须失败而非跳过。", specRoot)
	}
	if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(spec.RequirementsDirRel))); err != nil {
		t.Fatalf("仓库根锚点缺失: %s 不存在（%v）。它是行为权威，锚点 {#slug} 的落点。",
			spec.RequirementsDirRel, err)
	} else if !info.IsDir() {
		t.Fatalf("仓库根锚点损坏: %s 不是目录。", spec.RequirementsDirRel)
	}

	problems, err := spec.CheckSpecRefs(root)
	if err != nil {
		t.Fatalf("spec.CheckSpecRefs 对真实树执行失败（repoRoot=%s）: %v", root, err)
	}

	// 判真错误与 CLI 退出码共用同一入口 IsExampleRef（design.md D3）：
	// path-example 是 req:consistency#example-classification-exit-code 设计内的文档示例分类（占位模式、机器本地路径、
	// 已核对过的行号锚点等），解析不出是应该的，不计入闸门。在测试里另写
	// 一份过滤逻辑，迟早与 CLI 漂移成两套标准。
	var real []spec.RefProblem
	for _, p := range problems {
		if !spec.IsExampleRef(p) {
			real = append(real, p)
		}
	}
	if len(real) == 0 {
		return
	}

	// 失败输出与 CLI 正文（cli/context.go specsCheck）逐列同形：
	// specPath:L行  [类型] 引用  说明。红的时候不用再跑一遍 CLI；
	// 示例分类项一并列出（req:consistency#example-classification-exit-code：分类不是隐藏，供人眼审计）。
	var b strings.Builder
	for _, p := range problems {
		b.WriteString(p.SpecPath)
		if p.Line > 0 {
			fmt.Fprintf(&b, ":L%d", p.Line)
		}
		fmt.Fprintf(&b, "  [%s] %s  %s\n", p.Kind, p.Ref, p.Message)
	}
	t.Fatalf("规格树存在 %d 条真错误——CI 闸门红线（req:consistency#spec-ref-check）。\n%s"+
		"以上共 %d 条：真错误 %d（闸门失败原因）、文档示例 %d（req:consistency#example-classification-exit-code 豁免，不计入）。"+
		"真错误既可能是悬空引用（index-ref / path-ref / anchor-ref），也可能是判定为假的"+
		"规格断言（assertion，req:spec-assertion#spec-assertion）——两类按上面逐条的"+
		"[类型] 列区分。修好后重跑；全量分类视图也可用 "+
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
	// 行整体被删时找不到前置行，同样红。
	var runnerLine string
	for line := range strings.SplitSeq(string(taskfile), "\n") {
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
	for _, token := range []string{"-count=1", "./internal/specrune/"} {
		if !strings.Contains(runnerLine, token) {
			t.Fatalf("Taskfile 闸门前置行缺 %q（行内容: %s）。"+
				"新鲜性契约要求 -run、-count=1、包路径同行齐全——注释里的字样不算数，"+
				"缺 -count=1 时前置行会被缓存回放成陈旧绿（详见本文件头注）。",
				token, runnerLine)
		}
	}
}

// injectedBodyBytes 返回一份 spec 文件**参与注入的正文**字节数与文件总字节数。
//
// 附录（`## 附录` / `## Appendix` 及其后全部内容）在注入前就被切走
// （req:injection-chain#injection-core-mechanisms），它的体积不占 max_file_bytes——
// 判据与实现同源：直接调 splitAppendix，不另算一套口径。否则把说明搬进附录会让
// 闸门变红，而注入时正文根本没变。
func injectedBodyBytes(t *testing.T, path string) (body, total int64) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读 %s 失败: %v", path, err)
	}
	bodyPart, _, _ := spec.SplitAppendix(data)
	return int64(len(bodyPart)), int64(len(data))
}

// TestSpecCheckGateSpecFilesFitMaxFileBytes 检查 .specrune/spec/**/*.md 每个文件
// 的**注入正文**不超过 DefaultContextInjectionMaxFileBytes（24576）。不引入新的魔数上限——
// 判据与运行时注入预算同源（config.go:19）。
//
// 失败信息含路径、正文字节、文件总字节、触顶阈值、注入后果。
// 找不到规格树时 t.Fatal（不是 t.Skip），否则闸门静默熄灭。
//
// 两侧断言：
//   - 绿侧：真实规格树的文件全部在限内
//   - 红侧（TestSpecCheckGateSpecFilesFitMaxFileBytes_Fixture）：故意超限文件被检测到，
//     含附录超限但正文在限内→绿的子用例
func TestSpecCheckGateSpecFilesFitMaxFileBytes(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	specRoot := disk.SpecDir(root, "")
	if info, err := os.Stat(specRoot); err != nil {
		t.Fatalf("仓库根锚点缺失: %s 不存在（%v）。闸门必须失败而非跳过。",
			specRoot, err)
	} else if !info.IsDir() {
		t.Fatalf("仓库根锚点损坏: %s 不是目录。", specRoot)
	}

	cap := config.DefaultContextInjectionMaxFileBytes
	offenders, err := specOversizeOffenders(t, specRoot, root, cap)
	if err != nil {
		t.Fatalf("规格树遍历失败: %v", err)
	}
	if len(offenders) > 0 {
		var b strings.Builder
		for _, o := range offenders {
			b.WriteString(o)
			b.WriteString("\n")
		}
		t.Fatalf("以下 spec 文件正文超过注入预算上限 %d B——注入时会在此截断，"+
			"部分内容对子代理不可见。请拆分或精简（把说明与实测搬进 `## 附录` 也算）：\n%s", cap, b.String())
	}
}

// specOversizeOffenders 是闸门的判定本体，抽出来让夹具能直接测它（而不是在
// 夹具里另写一种遍历，那种影子实现迟早与闸门漂移成两套判据）。
// 判据＝注入正文字节（附录不算），与真实注入同源。
func specOversizeOffenders(t *testing.T, specRoot string, root string, cap int) ([]string, error) {
	t.Helper()
	var offenders []string
	err := filepath.Walk(specRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(info.Name(), ".md") {
			return nil
		}
		body, total := injectedBodyBytes(t, path)
		if body > int64(cap) {
			rel, _ := filepath.Rel(filepath.Join(root, ".specrune"), path)
			offenders = append(offenders, fmt.Sprintf("%s  正文 %d B（文件 %d B）(触顶 %d B)",
				rel, body, total, cap))
		}
		return nil
	})
	return offenders, err
}

// TestSpecCheckGateSpecFilesFitMaxFileBytes_Fixture 验证闸门在正文超限时为红、
// 在只有附录超限时为绿。两个方向都要钉住：只钉红侧的话，把判据误改成
// 「总是通过」或「看总字节」都不会被这条用例发现。
func TestSpecCheckGateSpecFilesFitMaxFileBytes_Fixture(t *testing.T) {
	tests := []struct {
		name     string
		body     []byte
		appendix []byte
		wantRed  bool
	}{
		{
			name:    "正文超限",
			body:    make([]byte, config.DefaultContextInjectionMaxFileBytes+1),
			wantRed: true,
		},
		{
			name:     "只有附录超限",
			body:     []byte("# 规格 {#spec}\n\n正文\n"),
			appendix: make([]byte, config.DefaultContextInjectionMaxFileBytes+1),
			wantRed:  false,
		},
		{
			name:    "正文恰好卡线",
			body:    make([]byte, config.DefaultContextInjectionMaxFileBytes),
			wantRed: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			specDir := filepath.Join(root, ".specrune", "spec", "backend")
			if err := os.MkdirAll(specDir, 0755); err != nil {
				t.Fatal(err)
			}
			content := tc.body
			if len(tc.appendix) > 0 {
				content = append(append(append([]byte{}, tc.body...), []byte("\n## 附录\n\n")...), tc.appendix...)
			}
			if err := os.WriteFile(filepath.Join(specDir, "probe.md"), content, 0644); err != nil {
				t.Fatal(err)
			}

			offenders, err := specOversizeOffenders(t, filepath.Join(root, ".specrune", "spec"), root, config.DefaultContextInjectionMaxFileBytes)
			if err != nil {
				t.Fatal(err)
			}
			if gotRed := len(offenders) > 0; gotRed != tc.wantRed {
				t.Fatalf("判据与期望不符: 期望 red=%v，实际 red=%v（offenders=%v）",
					tc.wantRed, gotRed, offenders)
			}
		})
	}
}

// TestSpecCheckGateActiveManifestsFitBudget 检查活跃任务（.specrune/tasks/*/）的
// implement.jsonl / check.jsonl 每个条目指向的文件不超过
// DefaultContextInjectionMaxFileBytes（24576）。
//
// 「活跃」用 IsActiveTask 判定：completed / done / canceled 的任务在等归档，
// 不会再被派发，清单不再参与注入——不跳过会让「任务忘了归档」把 CI 长期打红，
// 且红的原因与代码无关（issue #100）。task.json 缺失或读不出时按活跃处理：
// 宁多查，不因坏文件静默放行。archive/ 不扫——归档清单不再参与注入（design.md §5）。
//
// 两侧断言：
//   - 绿侧：所有活跃任务清单条目的目标文件都在限内
//   - 红侧（TestSpecCheckGateActiveManifestsFitBudget_Fixture）：故意超限条目被检测到
//   - terminal 侧（..._SkipsTerminalTasks）：completed / canceled / done 被跳过，
//     缺失或损坏 task.json 的任务仍被检查
func TestSpecCheckGateActiveManifestsFitBudget(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	offenders, err := activeManifestOversizeOffenders(t, root, config.DefaultContextInjectionMaxFileBytes)
	if err != nil {
		t.Fatal(err)
	}
	if len(offenders) > 0 {
		var b strings.Builder
		for _, o := range offenders {
			b.WriteString(o)
			b.WriteString("\n")
		}
		t.Fatalf("活跃任务清单指向以下超限文件——注入时会在此截断，"+
			"清单 reason 所指的章节永远读不到。\n"+
			"请拆分或从清单中移除（行为契约应落在 .specrune/spec/ 根目录并按主题拆分）：\n%s",
			b.String())
	}
}

// activeManifestOversizeOffenders 扫描 .specrune/tasks/*/ 中仍会被派发的任务，
// 返回 implement.jsonl / check.jsonl 里指向**注入正文**超过 cap 字节文件的条目。
//
// 判据是正文字节（附录不算，它在注入前被切走），与真实注入同口径——否则把清单
// 指向的文件的说明搬进附录，清单会被闸门挡住而注入根本没超。
//
// 跳过判据用 IsActiveTask：完成与取消的任务都不会再被派发，其清单不再参与
// 注入，字节预算对它们没有意义（issue #100）。task.json 缺失/读不出时按活跃
// 处理——坏元数据不是放行超限清单的理由。
func activeManifestOversizeOffenders(t *testing.T, root string, cap int) ([]string, error) {
	tasksDir := filepath.Join(root, disk.DirWorkflow, "tasks")
	tasksEntries, err := os.ReadDir(tasksDir)
	if err != nil {
		return nil, fmt.Errorf("读 %s 失败: %w", tasksDir, err)
	}

	var offenders []string
	for _, entry := range tasksEntries {
		if !entry.IsDir() || entry.Name() == disk.DirArchive {
			continue
		}
		taskDir := filepath.Join(tasksDir, entry.Name())
		if ti, err := task.LoadTask(taskDir); err == nil && ti != nil && !task.IsActiveTask(ti.Status) {
			continue
		}

		for _, manifestName := range []string{"implement.jsonl", "check.jsonl"} {
			manifestPath := filepath.Join(taskDir, manifestName)
			data, err := os.ReadFile(manifestPath)
			if err != nil {
				if os.IsNotExist(err) {
					continue
				}
				return nil, fmt.Errorf("读 %s 失败: %w", manifestPath, err)
			}

			for line := range strings.SplitSeq(string(data), "\n") {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				fileField := extractJSONLFile(line)
				if fileField == "" {
					continue
				}
				targetPath := filepath.Join(root, fileField)
				fi, err := os.Stat(targetPath)
				if err != nil {
					continue
				}
				body, total := injectedBodyBytes(t, targetPath)
				if body > int64(cap) {
					offenders = append(offenders,
						fmt.Sprintf("%s (via %s/%s)  正文 %d B（文件 %d B）(触顶 %d B)",
							fileField, entry.Name(), manifestName, body, total, cap))
				} else if fi.Size() > int64(cap) {
					// 附录把总量推过线：不算犯规，但必须在 verbose 里看得见，
					// 否则「文件 30KB 闸门却绿」看起来像闸门坏了。
					t.Logf("%s (via %s/%s) 文件 %d B 超 cap，但注入正文 %d B 在限内（附录被切走）",
						fileField, entry.Name(), manifestName, fi.Size(), body)
				}
			}
		}
	}
	return offenders, nil
}

// writeOversizedTaskFixture 创建一份超限目标文件与任务清单，返回目标文件的
// 仓库相对路径。status 为空时不写 task.json；"malformed" 写坏 JSON；其余按
// 给定状态写 task.json。
func writeOversizedTaskFixture(t *testing.T, root, taskName, status, targetName string, cap int) string {
	t.Helper()
	target := filepath.Join(root, disk.DirWorkflow, disk.DirSpec, targetName)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, make([]byte, cap+1), 0o644); err != nil {
		t.Fatal(err)
	}

	taskDir := filepath.Join(root, disk.DirWorkflow, "tasks", taskName)
	if err := os.MkdirAll(taskDir, 0o755); err != nil {
		t.Fatal(err)
	}
	switch status {
	case "":
		// 不写 task.json：模拟半创建/坏元数据，闸门按活跃处理
	case "malformed":
		if err := os.WriteFile(filepath.Join(taskDir, disk.FileTaskJSON), []byte("{"), 0o644); err != nil {
			t.Fatal(err)
		}
	default:
		body := fmt.Sprintf("{\"name\":%q,\"status\":%q}\n", taskName, status)
		if err := os.WriteFile(filepath.Join(taskDir, disk.FileTaskJSON), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	rel, err := filepath.Rel(root, target)
	if err != nil {
		t.Fatal(err)
	}
	rel = filepath.ToSlash(rel)
	manifest := fmt.Sprintf("{\"file\":%q,\"reason\":\"fixture\"}\n", rel)
	if err := os.WriteFile(filepath.Join(taskDir, "implement.jsonl"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	return rel
}

// TestSpecCheckGateActiveManifestsFitBudget_Fixture 验证闸门在清单指向超限文件时确实为红。
func TestSpecCheckGateActiveManifestsFitBudget_Fixture(t *testing.T) {
	root := t.TempDir()
	cap := config.DefaultContextInjectionMaxFileBytes
	rel := writeOversizedTaskFixture(t, root, "fixture-task", task.StatusPlanning, "oversized.md", cap)

	offenders, err := activeManifestOversizeOffenders(t, root, cap)
	if err != nil {
		t.Fatal(err)
	}
	if len(offenders) != 1 || !strings.Contains(offenders[0], rel) {
		t.Fatalf("夹具失败：清单条目指向超限文件但未被检测到，实际: %+v", offenders)
	}
}

// TestSpecCheckGateActiveManifestsFitBudget_SkipsTerminalTasks 锁住 issue #100：
// 完成/取消的任务在等归档，清单不再参与注入，不该继续卡字节预算；缺失或损坏
// task.json 的任务仍按活跃检查，不能借坏元数据静默放行超限条目。
func TestSpecCheckGateActiveManifestsFitBudget_SkipsTerminalTasks(t *testing.T) {
	root := t.TempDir()
	cap := config.DefaultContextInjectionMaxFileBytes
	active := writeOversizedTaskFixture(t, root, "active", task.StatusInProgress, "active.md", cap)
	completed := writeOversizedTaskFixture(t, root, "completed", task.StatusCompleted, "completed.md", cap)
	canceled := writeOversizedTaskFixture(t, root, "canceled", task.StatusCanceled, "canceled.md", cap)
	done := writeOversizedTaskFixture(t, root, "done", task.StatusDone, "done.md", cap)
	missing := writeOversizedTaskFixture(t, root, "missing-meta", "", "missing.md", cap)
	malformed := writeOversizedTaskFixture(t, root, "malformed-meta", "malformed", "malformed.md", cap)

	offenders, err := activeManifestOversizeOffenders(t, root, cap)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(offenders, "\n")
	for _, rel := range []string{active, missing, malformed} {
		if !strings.Contains(joined, rel) {
			t.Errorf("非 terminal 任务 %q 的超限清单应被检查，实际: %+v", rel, offenders)
		}
	}
	for _, rel := range []string{completed, canceled, done} {
		if strings.Contains(joined, rel) {
			t.Errorf("terminal 任务 %q 的清单不该再卡预算，实际: %+v", rel, offenders)
		}
	}
}

// TestSpecCheckGateGoReqMarkerIsRed 是**本仓库测试专用**的负例：Go 注释里的
// req:<file>#<slug> 标记能解析/悬空。它不属于产品 specs --check——下游项目
// 不假设使用 Go，也不假设注释里写 req:。
func TestSpecCheckGateGoReqMarkerIsRed(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".specrune/spec/scope.md", "# 权威\n\n## 目标 {#goals}\n")
	write("core/internal/foo/foo.go", "package foo\n\n// 见 req:scope#goals 与 req:scope#nope。\n")

	problems := checkGoSourceAnchorsInRoot(root, "core")
	if got := findProblems(problems, spec.RefKindAnchor, "req:scope#nope"); len(got) != 1 {
		t.Fatalf("Go 注释里悬空的 req: 标记应报 1 条 anchor-ref，实际: %+v", problems)
	}
	if got := findProblems(problems, spec.RefKindAnchor, "req:scope#goals"); len(got) != 0 {
		t.Fatalf("可解析的 req: 标记不应报: %+v", got)
	}
}

// TestSpecCheckGateRepoGoCommentsAreGreen 是本仓库 dogfood 测试：真实
// core/**/*.go 注释里的 req: 标记必须全部可解析。它只在仓库测试里跑，
// 不属于产品 specs --check 的扫描面。
func TestSpecCheckGateRepoGoCommentsAreGreen(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	if info, err := os.Stat(filepath.Join(root, "core", "go.mod")); err != nil || info.IsDir() {
		t.Fatalf("仓库根锚点缺失: core/go.mod 不存在（%v）", err)
	}
	problems := checkGoSourceAnchorsInRoot(root, "core")
	var real []spec.RefProblem
	for _, p := range problems {
		if !spec.IsExampleRef(p) {
			real = append(real, p)
		}
	}
	if len(real) > 0 {
		t.Fatalf("真实 core/**/*.go 里有 %d 条悬空的 req: 标记: %+v", len(real), real)
	}
}

// TestSpecCheckGateExcludesHistoryTrees 锁住闸门的显式排除（R8）：tasks/ sessions/
// .state/ .git/ 是冻结的历史 / 运行期树，其中的 req: 引用即使悬空也不得进闸门。
func TestSpecCheckGateExcludesHistoryTrees(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".specrune/config.yaml", "session_auto_commit: false\n")
	write(".specrune/spec/scope.md", "# 权威\n\n## 目标 {#goals}\n")
	for _, rel := range []string{
		".specrune/tasks/t1/record.md",
		".specrune/sessions/2026.md",
		".specrune/.state/notes.md",
	} {
		write(rel, "# 历史/运行期\n\n提 req:scope#nope 与 req:scope#ghost。\n")
	}

	problems, err := spec.CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		if spec.IsGateExcluded(p.SpecPath) {
			t.Fatalf("被排除树里的文件不应被扫：%+v", p)
		}
	}
	// 排除清单必须覆盖设计要求的四棵树本身。
	for _, tree := range []string{".specrune/tasks", ".specrune/sessions", ".specrune/.state", ".git"} {
		if !spec.IsGateExcluded(tree + "/x.md") {
			t.Fatalf("排除清单未覆盖 %s", tree)
		}
	}
}

// extractJSONLFile 从 JSONL 行中提取 file 字段的值。只支持
// {"file":"...","reason":"..."} 格式的简单解析。不引入 json 包依赖。
func extractJSONLFile(line string) string {
	prefix := `"file":"`
	_, after, ok := strings.Cut(line, prefix)
	if !ok {
		return ""
	}
	rest := after
	before0, _, ok0 := strings.Cut(rest, "\"")
	if !ok0 {
		return ""
	}
	return before0
}

// TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource 守护仓库内已提交的技能
// 安装副本与嵌入源逐字节一致。平台安装层下线后，CLI 只安装共享根
// `.agents/skills`，故本闸门只核对这一处。
//
// 主要失效形态是「嵌入源改了、忘了跑 init」：源在 module 内，缓存必失效，
// 真跑即红。
func TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource(t *testing.T) {
	root := filepath.Join("..", "..", "..")

	skills := assets.Skills()
	if len(skills) == 0 {
		t.Fatal("assets.Skills() 为空，守护已失去意义")
	}

	// 共享根是本仓必装的落位：它缺失说明仓库被破坏，闸门必须失败而非跳过
	// （与本文件其它闸门「锚点缺失 t.Fatal」同哲学）。
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(install.SharedSkillDir))); err != nil {
		t.Fatalf("共享技能根 %s 缺失或不可访问——闸门锚点被破坏，必须失败而非跳过: %v", install.SharedSkillDir, err)
	}

	checked := 0
	for _, s := range skills {
		p := install.SharedSkillDir + "/" + s.Name + "/" + s.Rel
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
		if err != nil {
			t.Errorf("安装副本 %s 缺失（跑 specrune init --force）: %v", p, err)
			continue
		}
		checked++
		if string(raw) != s.Content {
			t.Errorf("安装副本 %s 与嵌入源不一致，跑 specrune init --force 刷新", p)
		}
	}
	if checked == 0 {
		t.Fatal("本仓一个技能副本都没校验到——枚举或锚点失效，闸门必须失败而非跳过")
	}
}

// TestSpecCheckGateWriteTimeConflictConventionMatchesSkill 把「写入时冲突检查」的多处载体
// 钉在一起：update-spec 技能源（纪律）与 requirements 层写作规范 + 契约块（权威）。
//
// req:write-time-conflict#write-time-contract 是权威，update-spec 技能是它的执行入口。
// 两者分开演进时的失效形态是「技能教一套、规范说另一套」，读者照技能做却不满足规范
// ——与 req:task-workflow#prd-skeleton-alignment 的「三处各说各话」同族。断言只锁
// 稳定 token（检索命令 `session log --grep`、`取代：` 形态、契约锚点），不锁逐字措辞，
// 免得 reword 变成假红；技能本身刻意**不**点名本仓的契约锚点（它是分发给别的仓库的产品技能）。
func TestSpecCheckGateWriteTimeConflictConventionMatchesSkill(t *testing.T) {
	root := filepath.Join("..", "..", "..")

	skills := map[string]string{}
	for _, s := range assets.Skills() {
		if s.Rel == "SKILL.md" {
			skills[s.Name] = s.Content
		}
	}
	skill := skills["specrune-update-spec"]
	if skill == "" {
		t.Fatal("嵌入源缺 specrune-update-spec/SKILL.md——锚点失效，闸门必须失败而非跳过")
	}
	// 技能是纪律侧：必须同时含「写入前检索」（R1）与 supersedes 形态（R3）。
	for _, want := range []string{"session log --grep", "取代："} {
		if !strings.Contains(skill, want) {
			t.Errorf("update-spec 技能源缺 %q——纪律与规范脱节（req:write-time-conflict#write-time-contract）", want)
		}
	}
	// 术语块的触发权在 agent：使用中（读规范、评审）就要对齐与记录，不靠用户点名。
	for _, tc := range []struct{ name, want string }{
		{"specrune-before-dev", "specs --terms"},
		{"specrune-before-dev", "{#term-<word>}"},
		{"specrune-review", "Naming drift"},
	} {
		if !strings.Contains(skills[tc.name], tc.want) {
			t.Errorf("%s 技能源缺 %q——术语块触发未落到使用时的技能入口（req:write-time-conflict#naming-drift）", tc.name, tc.want)
		}
	}

	// 权威侧：写作规范（index.md）指向契约文件；契约文件含锚点、取代形态与检索命令。
	read := func(rel string) string {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("读 %s 失败（仓库布局变了？闸门必须失败而非跳过）: %v", rel, err)
		}
		return string(raw)
	}
	index := read(spec.RequirementsDirRel + "/index.md")
	for _, want := range []string{"req:write-time-conflict#write-time-contract", "取代："} {
		if !strings.Contains(index, want) {
			t.Errorf("spec/index.md 的写作规范缺 %q——supersedes 形态/检索判据未落进写作规范", want)
		}
	}
	contract := read(spec.RequirementsDirRel + "/write-time-conflict.md")
	for _, want := range []string{"{#write-time-contract}", "取代：", "session log --grep"} {
		if !strings.Contains(contract, want) {
			t.Errorf("write-time-conflict.md 的契约块缺 %q", want)
		}
	}
}

// TestSpecCheckGateRepoLevelDocsReferenceLiveSpecFiles 补上闸门的第二个盲区：CheckSpecRefs
// 只遍历 .specrune/spec/**，于是根目录 md、docs/ 与 .github/ 里的规范路径和 req: 标记从
// 不受任何检查。11-23 把 guides/ 两份文档搬进 backend/ 时，CONTRIBUTING.md:71 与
// .github/actions/setup/action.yml:5 就那样静默指向了旧位置——产品侧的扫描面是为下游项目
// 定的（只认 .specrune/spec/**），本仓库自己的外围文档得由本仓库的测试守护。
func TestSpecCheckGateRepoLevelDocsReferenceLiveSpecFiles(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	if info, err := os.Stat(filepath.Join(root, "core", "go.mod")); err != nil || info.IsDir() {
		t.Fatalf("仓库根锚点缺失: core/go.mod 不存在（%v）", err)
	}

	var files []string
	for _, rel := range []string{"CONTRIBUTING.md", "README.md", "AGENTS.md"} {
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			files = append(files, rel)
		}
	}
	for _, dir := range []string{"docs", ".github"} {
		base := filepath.Join(root, dir)
		if _, err := os.Stat(base); err != nil {
			continue
		}
		err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			switch strings.ToLower(filepath.Ext(p)) {
			case ".md", ".yml", ".yaml":
				rel, rerr := filepath.Rel(root, p)
				if rerr != nil {
					return rerr
				}
				files = append(files, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatalf("遍历 %s 失败: %v", dir, err)
		}
	}

	specPathRe := regexp.MustCompile(`\.specrune/spec/[A-Za-z0-9._/-]+\.md`)
	var problems []string
	for _, rel := range files {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("读 %s 失败: %v", rel, err)
		}
		for i, line := range strings.Split(string(raw), "\n") {
			for _, p := range specPathRe.FindAllString(line, -1) {
				if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err != nil {
					problems = append(problems, fmt.Sprintf("%s:%d 规范路径不存在: %s", rel, i+1, p))
				}
			}
			for _, m := range spec.ReqAnyRe.FindAllStringSubmatch(line, -1) {
				file, slug := m[1], m[2]
				if strings.ContainsAny(file, "<>") || strings.ContainsAny(slug, "<>") {
					continue // `<file>` 占位形态是写法示例
				}
				var hit string
				for _, cand := range spec.SpecRefCandidates(root, file) {
					if info, err := os.Stat(cand); err == nil && !info.IsDir() {
						hit = cand
						break
					}
				}
				if hit == "" {
					problems = append(problems, fmt.Sprintf("%s:%d req: 指向的规范文件不存在: req:%s", rel, i+1, file))
					continue
				}
				if slug == "" {
					continue
				}
				cand, err := os.ReadFile(hit)
				if err != nil {
					t.Fatalf("读 %s 失败: %v", hit, err)
				}
				if !spec.FileHasAnchor(cand, slug) {
					problems = append(problems, fmt.Sprintf("%s:%d req: 指向的锚点不存在: req:%s#%s", rel, i+1, file, slug))
				}
			}
		}
	}
	if len(problems) > 0 {
		t.Fatalf("仓库外围文档（根目录 md / docs / .github）里有 %d 条悬空的规范引用:\n%s",
			len(problems), strings.Join(problems, "\n"))
	}
}

// findProblems 过滤出指定 kind 与 ref 的问题条目（与 spec 包测试同形，供本文件断言用）。
func findProblems(problems []spec.RefProblem, kind, ref string) []spec.RefProblem {
	var out []spec.RefProblem
	for _, p := range problems {
		if p.Kind == kind && p.Ref == ref {
			out = append(out, p)
		}
	}
	return out
}

// checkGoSourceAnchorsInRoot 是 SpecRune 仓库自己的 dogfood 测试实现，不属于
// 产品 `specs --check`：下游项目不假设使用 Go，也不假设注释里写 `req:`。
// 用 go/scanner 抽取注释，而不是逐行嗅探 `//`——字符串 / 字符 / 原始字符串
// 字面量里的 `req:` 是夹具数据，不是活引用。
//
// 判据（排除树、锚点解析、req: 标记形态）全部走 spec 的导出 API，不在测试里
// 另立一套口径。
func checkGoSourceAnchorsInRoot(repoRoot, sourceRoot string) []spec.RefProblem {
	var problems []spec.RefProblem
	_ = filepath.WalkDir(filepath.Join(repoRoot, filepath.FromSlash(sourceRoot)), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(repoRoot, path)
		if d.IsDir() {
			if spec.IsGateExcluded(rel) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".go") {
			return nil
		}
		rel = filepath.ToSlash(rel)
		raw, rerr := os.ReadFile(path)
		if rerr != nil {
			return nil
		}
		for _, c := range goCommentsInFile(raw) {
			for _, m := range spec.ReqMarkerRe.FindAllStringSubmatchIndex(c.Text, -1) {
				file, slug := c.Text[m[2]:m[3]], c.Text[m[4]:m[5]]
				if spec.AnchorTargetExists(repoRoot, file+"#"+slug) {
					continue
				}
				problems = append(problems, spec.RefProblem{
					SpecPath: rel,
					// 块注释可跨行：命中处相对注释起点的换行数换成绝对行号。
					Line:    c.Line + strings.Count(c.Text[:m[0]], "\n"),
					Kind:    spec.RefKindAnchor,
					Ref:     "req:" + file + "#" + slug,
					Message: "req: 标记指向的锚点不存在",
				})
			}
		}
		return nil
	})
	return problems
}

// goComment 是一段注释：起始行（1 基）与正文（含 `//` 或 `/* */` 定界符）。
type goComment struct {
	Line int
	Text string
}

// goCommentsInFile 返回 raw 里全部注释。
//
// 用 go/scanner（ScanComments 模式）而不是正则匹配 `//`：扫描器按 Go 词法区分注释与
// 字符串字面量，字符串里的 `req:` 因此不会混进活引用面。
// 错误处理器传 nil——坏文件不该让整轮检查失败。
func goCommentsInFile(raw []byte) []goComment {
	fset := token.NewFileSet()
	file := fset.AddFile("", fset.Base(), len(raw))
	var s scanner.Scanner
	s.Init(file, raw, nil, scanner.ScanComments)
	var out []goComment
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok != token.COMMENT {
			continue
		}
		out = append(out, goComment{Line: fset.Position(pos).Line, Text: lit})
	}
	return out
}
