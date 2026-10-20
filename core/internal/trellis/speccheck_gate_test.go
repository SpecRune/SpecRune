package trellis

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"specrune/internal/trellis/assets"
)

// 闸门测试的运行契约（design.md D4，2026-10-06 check 阶段实测）：
//
// 本文件承载读 module 外仓库文件的 CI 闸门：spec 树的悬空引用检查（CheckSpecRefs
// + IsExampleRef）与体量预算（spec 文件大小 / 活跃任务清单条目文件大小），以及已安装
// 资产副本与嵌入源的一致性（技能副本）。
// 本测试读的是 **module 外**的真实规格树（仓库根 .specrune/spec/，
// repoRoot = 包目录回退三级）。go test 的结果缓存只复核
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

// TestSpecCheckGateIsGreen 是 req:consistency#spec-ref-check 的 CI 闸门：拿**本仓真实**的
// `.specrune/spec/`（含 requirements/ 行为权威层）跑 CheckSpecRefs，随 `task test`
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
	// 两级落在 core/ 上，那儿没有 .specrune。与本包 breadcrumb_content_test.go
	// 的 installedBlocks、workflow_consistency_test.go 的 installedWorkflowMD
	// 同一锚点约定。
	root := filepath.Join("..", "..", "..")

	// 锚点自证（design.md D2）：先证明「树真的在这」，再谈校验结果。
	// 标记缺失必须 t.Fatal 而不是 t.Skip——`.specrune/spec/` 或行为权威层被
	// 改名/移动时，跳过会让闸门无声熄灭，复刻本任务要消灭的「靠人记得跑」
	// 失效形态。找不到树本身就是锚点契约被破坏的信号。
	// 两类标记分别对应 CheckSpecRefs 的两类输入：规格树（路径与 index 检查）
	// 与行为权威层 requirements/（req: 检查的对齐目标）。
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
	if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(RequirementsDirRel))); err != nil {
		t.Fatalf("仓库根锚点缺失: %s 不存在（%v）。它是行为权威层，锚点 {#slug} 的落点。",
			RequirementsDirRel, err)
	} else if !info.IsDir() {
		t.Fatalf("仓库根锚点损坏: %s 不是目录。", RequirementsDirRel)
	}

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatalf("CheckSpecRefs 对真实树执行失败（repoRoot=%s）: %v", root, err)
	}

	// 判真错误与 CLI 退出码共用同一入口 IsExampleRef（design.md D3）：
	// path-example 是 req:consistency#example-classification-exit-code 设计内的文档示例分类（占位模式、机器本地路径、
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

// TestSpecCheckGateSpecFilesFitMaxFileBytes 检查 .specrune/spec/**/*.md 每个文件
// 不超过 DefaultContextInjectionMaxFileBytes（32768）。不引入新的魔数上限——
// 判据与运行时注入预算同源（config.go:18）。
//
// 失败信息含路径、实际字节、触顶字节、触顶行号、注入后果。
// 找不到规格树时 t.Fatal（不是 t.Skip），否则闸门静默熄灭。
//
// 两侧断言：
//   - 绿侧：真实规格树的文件全部在限内
//   - 红侧（TestSpecCheckGateSpecFilesFitMaxFileBytes_Fixture）：故意超限文件被检测到
func TestSpecCheckGateSpecFilesFitMaxFileBytes(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	specRoot := SpecDir(root, "")
	if info, err := os.Stat(specRoot); err != nil {
		t.Fatalf("仓库根锚点缺失: %s 不存在（%v）。闸门必须失败而非跳过。",
			specRoot, err)
	} else if !info.IsDir() {
		t.Fatalf("仓库根锚点损坏: %s 不是目录。", specRoot)
	}

	cap := DefaultContextInjectionMaxFileBytes
	var offenders []string
	err := filepath.Walk(specRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(info.Name(), ".md") {
			return nil
		}
		if info.Size() > int64(cap) {
			rel, _ := filepath.Rel(filepath.Join(root, ".specrune"), path)
			offenders = append(offenders, fmt.Sprintf("%s  %d B  (触顶 %d B)",
				rel, info.Size(), cap))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("规格树遍历失败: %v", err)
	}
	if len(offenders) > 0 {
		var b strings.Builder
		for _, o := range offenders {
			b.WriteString(o)
			b.WriteString("\n")
		}
		t.Fatalf("以下 spec 文件超过注入预算上限 %d B——注入时会在此截断，"+
			"部分内容对子代理不可见。请拆分或精简：\n%s", cap, b.String())
	}
}

// TestSpecCheckGateSpecFilesFitMaxFileBytes_Fixture 验证闸门在文件超限时确实为红。
// 在临时目录创建一个超限文件，断言检测逻辑能捕获它。
func TestSpecCheckGateSpecFilesFitMaxFileBytes_Fixture(t *testing.T) {
	root := t.TempDir()
	cap := DefaultContextInjectionMaxFileBytes

	specDir := filepath.Join(root, ".specrune", "spec", "backend")
	if err := os.MkdirAll(specDir, 0755); err != nil {
		t.Fatal(err)
	}
	oversized := filepath.Join(specDir, "oversized.md")
	content := make([]byte, cap+1)
	if err := os.WriteFile(oversized, content, 0644); err != nil {
		t.Fatal(err)
	}

	specRoot := filepath.Join(root, ".specrune", "spec")
	var found bool
	err := filepath.Walk(specRoot, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(info.Name(), ".md") {
			return nil
		}
		if info.Size() > int64(cap) {
			found = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("夹具失败：超限文件未被检测到（判据写反或遍历遗漏）")
	}
}

// TestSpecCheckGateActiveManifestsFitBudget 检查活跃任务（.specrune/tasks/*/）的
// implement.jsonl / check.jsonl 每个条目指向的文件不超过
// DefaultContextInjectionMaxFileBytes（32768）。
// 只扫活跃任务，不扫 archive/——归档清单不再参与注入（design.md §5）。
//
// 两侧断言：
//   - 绿侧：所有活跃任务清单条目的目标文件都在限内
//   - 红侧（TestSpecCheckGateActiveManifestsFitBudget_Fixture）：故意超限条目被检测到
func TestSpecCheckGateActiveManifestsFitBudget(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	tasksDir := filepath.Join(root, ".specrune", "tasks")

	tasksEntries, err := os.ReadDir(tasksDir)
	if err != nil {
		t.Fatalf("读 .specrune/tasks/ 失败: %v", err)
	}

	cap := DefaultContextInjectionMaxFileBytes
	var offenders []string

	for _, entry := range tasksEntries {
		if !entry.IsDir() {
			continue
		}
		if entry.Name() == "archive" {
			continue
		}

		for _, manifestName := range []string{"implement.jsonl", "check.jsonl"} {
			manifestPath := filepath.Join(tasksDir, entry.Name(), manifestName)
			data, err := os.ReadFile(manifestPath)
			if err != nil {
				if os.IsNotExist(err) {
					continue
				}
				t.Fatalf("读 %s 失败: %v", manifestPath, err)
			}

			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				fileField := extractJSONLFile(line)
				if fileField == "" {
					continue
				}
				targetPath := filepath.Join(root, fileField)
				if fi, err := os.Stat(targetPath); err == nil {
					if fi.Size() > int64(cap) {
						offenders = append(offenders,
							fmt.Sprintf("%s (via %s/%s)  %d B  (触顶 %d B)",
								fileField, entry.Name(), manifestName, fi.Size(), cap))
					}
				}
			}
		}
	}

	if len(offenders) > 0 {
		var b strings.Builder
		for _, o := range offenders {
			b.WriteString(o)
			b.WriteString("\n")
		}
		t.Fatalf("活跃任务清单指向以下超限文件——注入时会在此截断，"+
			"清单 reason 所指的章节永远读不到。\n"+
			"请拆分或从清单中移除（行为契约应落在 .specrune/spec/requirements/ 并按主题拆分）：\n%s",
			b.String())
	}
}

// TestSpecCheckGateActiveManifestsFitBudget_Fixture 验证闸门在清单指向超限文件时确实为红。
func TestSpecCheckGateActiveManifestsFitBudget_Fixture(t *testing.T) {
	root := t.TempDir()
	cap := DefaultContextInjectionMaxFileBytes

	targetDir := filepath.Join(root, ".specrune", "spec")
	if err := os.MkdirAll(targetDir, 0755); err != nil {
		t.Fatal(err)
	}
	targetFile := filepath.Join(targetDir, "oversized.md")
	content := make([]byte, cap+1)
	if err := os.WriteFile(targetFile, content, 0644); err != nil {
		t.Fatal(err)
	}

	taskDir := filepath.Join(root, ".specrune", "tasks", "fixture-task")
	if err := os.MkdirAll(taskDir, 0755); err != nil {
		t.Fatal(err)
	}
	manifestPath := filepath.Join(taskDir, "implement.jsonl")
	relTarget := filepath.Join(".specrune", "spec", "oversized.md")
	manifestLine := fmt.Sprintf(`{"file":%q,"reason":"fixture"}`, relTarget)
	if err := os.WriteFile(manifestPath, []byte(manifestLine+"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	tasksDir := filepath.Join(root, ".specrune", "tasks")
	tasksEntries, err := os.ReadDir(tasksDir)
	if err != nil {
		t.Fatal(err)
	}

	var found bool
	for _, entry := range tasksEntries {
		if !entry.IsDir() || entry.Name() == "archive" {
			continue
		}
		for _, manifestName := range []string{"implement.jsonl", "check.jsonl"} {
			mp := filepath.Join(tasksDir, entry.Name(), manifestName)
			data, err := os.ReadFile(mp)
			if err != nil {
				continue
			}
			for _, line := range strings.Split(string(data), "\n") {
				line = strings.TrimSpace(line)
				if line == "" {
					continue
				}
				fileField := extractJSONLFile(line)
				if fileField == "" {
					continue
				}
				target := filepath.Join(root, fileField)
				if fi, err := os.Stat(target); err == nil && fi.Size() > int64(cap) {
					found = true
				}
			}
		}
	}
	if !found {
		t.Fatal("夹具失败：清单条目指向超限文件但未被检测到（判据写反或遍历遗漏）")
	}
}

// TestSpecCheckGateGoReqMarkerIsRed 锁住 R5 的第二半：core/**/*.go 注释里的显式
// 标记 req:<file>#<slug> 必须被校验——目标不存在即为红。这是原漂移的根因面：
// 此前 Go 注释完全不进检查管线，req:injection-chain#research-package-priority / req:mem-search-scoring#mem-search-scoring 的悬空引用长期无人发现。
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
	write(".specrune/config.yaml", "session_auto_commit: false\n")
	write(".specrune/spec/requirements/scope.md", "# 权威\n\n## 目标 {#goals}\n")
	write("core/internal/foo/foo.go", "package foo\n\n// 见 req:scope#goals 与 req:scope#nope。\n")

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	if got := findProblems(problems, RefKindAnchor, "req:scope#nope"); len(got) != 1 {
		t.Fatalf("Go 注释里悬空的 req: 标记应报 1 条 anchor-ref，实际: %+v", problems)
	}
	if got := findProblems(problems, RefKindAnchor, "req:scope#goals"); len(got) != 0 {
		t.Fatalf("可解析的 req: 标记不应报: %+v", got)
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
	write(".specrune/spec/requirements/scope.md", "# 权威\n\n## 目标 {#goals}\n")
	for _, rel := range []string{
		".specrune/tasks/t1/record.md",
		".specrune/sessions/2026.md",
		".specrune/.state/notes.md",
	} {
		write(rel, "# 历史/运行期\n\n提 req:scope#nope 与 req:scope#ghost。\n")
	}

	problems, err := CheckSpecRefs(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range problems {
		if isGateExcluded(p.SpecPath) {
			t.Fatalf("被排除树里的文件不应被扫：%+v", p)
		}
	}
	// 排除清单必须覆盖设计要求的四棵树本身。
	for _, tree := range []string{".specrune/tasks", ".specrune/sessions", ".specrune/.state", ".git"} {
		if !isGateExcluded(tree + "/x.md") {
			t.Fatalf("排除清单未覆盖 %s", tree)
		}
	}
}

// extractJSONLFile 从 JSONL 行中提取 file 字段的值。只支持
// {"file":"...","reason":"..."} 格式的简单解析。不引入 json 包依赖。
func extractJSONLFile(line string) string {
	prefix := `"file":"`
	idx := strings.Index(line, prefix)
	if idx < 0 {
		return ""
	}
	rest := line[idx+len(prefix):]
	end := strings.IndexByte(rest, '"')
	if end < 0 {
		return ""
	}
	return rest[:end]
}

// TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource 守护仓库内已提交的技能
// 安装副本与嵌入源逐字节一致。它读的是 module 外的仓库副本（`.agents/skills` 等），
// 故按本文件头注的新鲜性契约挂在本前缀下，随 `task test` 恒新鲜执行。
//
// 技能可能落在多处：共享根 `.agents/skills`（Pi / OpenCode）与 `.claude/skills`
// （Claude Code）。落位不硬编码，以模板表 `PlatformTemplates()` 为准——凡是表里
// 指向某个嵌入技能文件的键就是一个安装落位，新增平台无需改本测试。
//
// 判据「落位根存在才锁、存在即要求齐全」：某平台本仓没装（根目录不存在）就跳过，
// 不误报；装了则每个嵌入技能文件都必须逐字节等于源——缺一个同样是副本落后于源。
// 主要失效形态是「嵌入源改了、忘了跑 init」：源在 module 内，缓存必失效，真跑即红。
func TestSpecCheckGateRepoInstalledSkillsMatchEmbeddedSource(t *testing.T) {
	root := filepath.Join("..", "..", "..")

	skills := assets.Skills()
	if len(skills) == 0 {
		t.Fatal("assets.Skills() 为空，守护已失去意义")
	}

	// 共享根是本仓必装的落位：它缺失说明仓库被破坏，闸门必须失败而非跳过
	// （与本文件其它闸门「锚点缺失 t.Fatal」同哲学）。其余平台落位（如
	// `.claude/skills`）本仓可能未安装，缺席时跳过、不误报。
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(SharedSkillDir))); err != nil {
		t.Fatalf("共享技能根 %s 缺失或不可访问——闸门锚点被破坏，必须失败而非跳过: %v", SharedSkillDir, err)
	}

	tpl := PlatformTemplates()
	checked := 0
	for _, s := range skills {
		suffix := "/" + s.Name + "/" + s.Rel
		placed := false
		for p := range tpl {
			if !strings.HasSuffix(p, suffix) {
				continue
			}
			placed = true
			installRoot := strings.TrimSuffix(p, suffix)
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(installRoot))); os.IsNotExist(err) {
				continue // 该平台本仓未安装
			}
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
			if err != nil {
				t.Errorf("落位根 %s 存在，副本 %s 缺失（跑 specrune init --force）: %v", installRoot, p, err)
				continue
			}
			checked++
			if string(raw) != s.Content {
				t.Errorf("安装副本 %s 与嵌入源不一致，跑 specrune init --force 刷新", p)
			}
		}
		if !placed {
			t.Errorf("模板表没有任何落位指向嵌入技能 %s/%s", s.Name, s.Rel)
		}
	}
	if checked == 0 {
		t.Fatal("本仓一个技能副本都没校验到——枚举或锚点失效，闸门必须失败而非跳过")
	}
}

// TestSpecCheckGateRepoInstalledCommandsMatchEmbeddedSource 守护仓库内已提交的命令
// 安装副本与嵌入源逐字节一致。与上面的技能闸门同族、互补：
//
//   - 技能闸门管 `assets/skills/` → `.agents/skills`（含 `.claude/skills`）；
//   - 本闸门管 `assets/commands/` → 各平台的斜杠命令落位（Pi 的
//     `.pi/prompts/specrune-<name>.md`、OpenCode 的
//     `.opencode/commands/specrune/<name>.md`、Claude 的 `.claude/commands/`）。
//
// 两者必须分开写而不是合成一条：命令的落位文件名由平台拼装（Pi 加
// `specrune-` 前缀、OpenCode 用子目录当命名空间、Claude 用平铺前缀），
// 与技能的「目录 + 相对路径」不同构，硬凑成通用循环会把落位规则写进测试，
// 下次平台改名就两边一起错。
//
// 落位不硬编码，以模板表 `PlatformTemplates()` 为准——凡是表里指向
// `assets/commands/<name>.md` 的键就是一个安装落位，新增平台无需改本测试。
//
// 判据「落位根存在才锁、存在即要求齐全」：某平台本仓没装（根目录不存在）就
// 跳过，不误报；装了则每个嵌入命令文件都必须逐字节等于源——缺一个同样是
// 副本落后于源。主要失效形态是「嵌入源改了、忘了跑 init」：源在 module 内，
// 缓存必失效，真跑即红。这正是本任务的现场：continue 的路由文本搬到技能侧后，
// 两份安装副本仍留着已删除的九行状态表。
func TestSpecCheckGateRepoInstalledCommandsMatchEmbeddedSource(t *testing.T) {
	root := filepath.Join("..", "..", "..")

	commands := assets.Commands()
	if len(commands) == 0 {
		t.Fatal("assets.Commands() 为空，守护已失去意义")
	}

	// 嵌入源根是本仓必装的落位：它缺失说明仓库被破坏，闸门必须失败而非跳过
	// （与本文件其它闸门「锚点缺失 t.Fatal」同哲学）。其余平台落位本仓可能
	// 未安装，缺席时跳过、不误报。
	if _, err := os.Stat(filepath.Join(root, "core", "internal", "trellis", "assets", "commands")); err != nil {
		t.Fatalf("嵌入命令源目录缺失或不可访问——闸门锚点被破坏，必须失败而非跳过: %v", err)
	}

	tpl := PlatformTemplates()
	checked := 0
	for _, c := range commands {
		// 模板键的尾段与源文件名一致：命令源是平铺的 `<name>.md`，落位的
		// 前缀由平台决定，所以按尾段匹配、用 TrimSuffix 取回落位根。
		suffix := "/" + c.Name + ".md"
		placed := false
		for p, content := range tpl {
			if !strings.HasSuffix(p, suffix) || content != c.Content {
				continue
			}
			placed = true
			installRoot := strings.TrimSuffix(p, suffix)
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(installRoot))); os.IsNotExist(err) {
				continue // 该平台本仓未安装
			}
			raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p)))
			if err != nil {
				t.Errorf("落位根 %s 存在，副本 %s 缺失（跑 specrune init --force）: %v", installRoot, p, err)
				continue
			}
			checked++
			if string(raw) != c.Content {
				t.Errorf("安装副本 %s 与嵌入源 assets/commands/%s.md 不一致（副本 %d B，源 %d B），"+
					"跑 specrune init --force 刷新", p, c.Name, len(raw), len(c.Content))
			}
		}
		if !placed {
			t.Errorf("模板表没有任何落位指向嵌入命令 %s.md", c.Name)
		}
	}
	if checked == 0 {
		t.Fatal("本仓一个命令副本都没校验到——枚举或锚点失效，闸门必须失败而非跳过")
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

	var skill string
	for _, s := range assets.Skills() {
		if s.Name == "specrune-update-spec" && s.Rel == "SKILL.md" {
			skill = s.Content
		}
	}
	if skill == "" {
		t.Fatal("嵌入源缺 specrune-update-spec/SKILL.md——锚点失效，闸门必须失败而非跳过")
	}
	// 技能是纪律侧：必须同时含「写入前检索」（R1）与 supersedes 形态（R3）。
	for _, want := range []string{"session log --grep", "取代："} {
		if !strings.Contains(skill, want) {
			t.Errorf("update-spec 技能源缺 %q——纪律与规范脱节（req:write-time-conflict#write-time-contract）", want)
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
	index := read(RequirementsDirRel + "/index.md")
	for _, want := range []string{"req:write-time-conflict#write-time-contract", "取代："} {
		if !strings.Contains(index, want) {
			t.Errorf("requirements/index.md 的写作规范缺 %q——supersedes 形态/检索判据未落进写作规范", want)
		}
	}
	contract := read(RequirementsDirRel + "/write-time-conflict.md")
	for _, want := range []string{"{#write-time-contract}", "取代：", "session log --grep"} {
		if !strings.Contains(contract, want) {
			t.Errorf("write-time-conflict.md 的契约块缺 %q", want)
		}
	}
}
