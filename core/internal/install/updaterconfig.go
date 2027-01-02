package install

// updaterconfig.go 是 `specrune update` 的配置与版本面：版本号比较、

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"specrune/internal/config"
	"specrune/internal/disk"
)

// CompareVersions 比较两个点分版本号，返回 -1 / 0 / 1。比较规则与上游一致：逐段数值比较，
// 段数不等时缺位按 0，非数字段按字面比较。
func CompareVersions(left, right string) int {
	l := versionSegments(left)
	r := versionSegments(right)
	n := max(len(r), len(l))
	for i := range n {
		lv, rv := 0, 0
		if i < len(l) {
			lv = l[i]
		}
		if i < len(r) {
			rv = r[i]
		}
		if lv != rv {
			if lv < rv {
				return -1
			}
			return 1
		}
	}
	return 0
}

// versionSegments 把版本串拆成「尽量数值化」的段。
func versionSegments(v string) []int {
	trimmed := strings.TrimSpace(v)
	if trimmed == "" || trimmed == "unknown" {
		return nil
	}
	trimmed = strings.TrimPrefix(trimmed, "v")
	if i := strings.Index(trimmed, "-"); i >= 0 {
		trimmed = trimmed[:i]
	}
	parts := strings.Split(trimmed, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		n := 0
		for _, c := range p {
			if c < '0' || c > '9' {
				n = 0
				break
			}
			n = n*10 + int(c-'0')
		}
		out = append(out, n)
	}
	return out
}

// PreserveExistingConfigSections 把用户在 `.specrune/config.yaml` 里新增的顶层段落追加到
// 模板内容上。
//
// 必须做：init 会往 config.yaml 追加 monorepo 包声明，用户也可能手写 update.skip；整份
// 覆盖会让这些段落消失，而症状很隐蔽（包声明没了，`task create --package api` 只是说包
// 不存在）。
//
// 判据是「顶层键在模板里没出现过」：模板里被注释掉的示例（`# packages:`）不算出现过，
// 因此用户真正启用的那一版会被保留。
func PreserveExistingConfigSections(cwd, template string) string {
	raw, err := os.ReadFile(filepath.Join(cwd, disk.DirWorkflow, disk.FileConfig))
	if err != nil {
		return template
	}
	blocks := ExtractUserConfigBlocks(string(raw), template)
	if strings.TrimSpace(blocks) == "" {
		return template
	}
	separator := "\n"
	if strings.HasSuffix(template, "\n") {
		separator = "\n"
	}
	return strings.TrimRight(template, " \t\r\n") + separator + blocks
}

// MergeConfigForForce 在 `init --force` 时把用户的 `.specrune/config.yaml` 与出厂模板合并。
//
// 方向与 update 的 PreserveExistingConfigSections 相反：config.yaml 是用户数据，磁盘内容
// 逐字保留，只把模板里未注释的顶层键中磁盘缺的那些，连同模板中紧贴其上的连续注释行
// （遇空行停）追加到末尾。注释掉的模板示例是「用户可选启用」，不算模板键。
//
// 文件不存在时返回模板；磁盘内容无法解析时报错且不改动原文件——校验器与 LoadConfig
// 同一套，能通过这里的文件必然能被 LoadConfig 读出来。没有缺键时返回磁盘原字节。
func MergeConfigForForce(cwd, template string) (string, error) {
	path := filepath.Join(cwd, disk.DirWorkflow, disk.FileConfig)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return template, nil
		}
		return "", fmt.Errorf("读取 %s 失败: %w", path, err)
	}
	existing := string(raw)
	if _, err := config.ParseYAMLSubset(existing); err != nil {
		return "", fmt.Errorf("解析 %s 失败: %w", path, err)
	}

	present := topLevelKeys(existing)
	var blocks []string
	templateLines := strings.Split(template, "\n")
	for i, line := range templateLines {
		trimmed := strings.TrimRight(line, " \t\r")
		// 只认顶格、未注释的键：缩进的子键不是顶层键，注释掉的示例不算模板键。
		if trimmed == "" || strings.HasPrefix(trimmed, "#") ||
			strings.HasPrefix(trimmed, " ") || strings.HasPrefix(trimmed, "\t") ||
			!topLevelKeyRe.MatchString(trimmed) {
			continue
		}
		key, _, _ := strings.Cut(trimmed, ":")
		if present[key] {
			continue
		}
		// 同一次合并里重复出现的键只搬一次：模板若有重复定义，第二次不再追加。
		present[key] = true
		// 注释回溯：只认紧贴在上方、且上一行是列为模板里未被搬走的键/注释的连续 "#" ——
		// 实用上就用「遇空行或非注释行停」。只可能把注释搬走一次，因为被搬走的键
		// 下次已在 present 里，不会再触发回溯。
		start := i
		for start > 0 {
			prev := strings.TrimRight(templateLines[start-1], " \t\r")
			if prev == "" || !strings.HasPrefix(prev, "#") {
				break
			}
			start--
		}
		block := make([]string, 0, i-start+1)
		for _, l := range templateLines[start : i+1] {
			block = append(block, strings.TrimRight(l, " \t\r"))
		}
		blocks = append(blocks, strings.Join(block, "\n"))
	}
	if len(blocks) == 0 {
		// 缺键一个也没有：返回磁盘原字节（不 TrimRight、不改行尾），
		// 让调用方的 `merged == 磁盘` 判定准确反映「无事可做」。
		return existing, nil
	}

	eol := config.FileEOL(existing)
	var b strings.Builder
	if prefix := strings.TrimRight(existing, " \t\r\n"); prefix != "" {
		b.WriteString(prefix)
		b.WriteString(eol)
		b.WriteString(eol)
	}
	b.WriteString(strings.Join(blocks, eol+eol))
	b.WriteString(eol)
	return b.String(), nil
}

var topLevelKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*\s*:`)

// ExtractUserConfigBlocks 抽出磁盘内容里那些模板没有的顶层段落。
func ExtractUserConfigBlocks(diskContent, templateContent string) string {
	templateKeys := topLevelKeys(templateContent)

	var captured []string
	var pending []string // 紧邻的注释行先攒着，只有后面的键确实要保留才一起收
	keepCurrent := false
	flush := func() {
		if keepCurrent {
			captured = append(captured, pending...)
		}
		pending = nil
		keepCurrent = false
	}

	configLineIter(diskContent, func(line, trimmed string) bool {
		if topLevelKeyRe.MatchString(trimmed) {
			flush()
			key, _, _ := strings.Cut(trimmed, ":")
			keepCurrent = !templateKeys[key]
			pending = []string{}
			if keepCurrent {
				pending = append(pending, trimmed)
			}
			return true
		}
		if trimmed == "" {
			// 空行：段落内的空行保留，段落之间的空行随 flush 一起处理。
			if keepCurrent {
				pending = append(pending, "")
			}
			return true
		}
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if keepCurrent {
				pending = append(pending, trimmed)
			}
			return true
		}
		// 顶格注释：可能是下一个键的说明，攒起来。
		if strings.HasPrefix(trimmed, "#") {
			pending = append(pending, trimmed)
			return true
		}
		return true
	})
	flush()

	return strings.TrimRight(strings.Join(captured, "\n"), "\n") + "\n"
}

func topLevelKeys(content string) map[string]bool {
	out := map[string]bool{}
	configLineIter(content, func(_, trimmed string) bool {
		if topLevelKeyRe.MatchString(trimmed) {
			key, _, _ := strings.Cut(trimmed, ":")
			out[key] = true
		}
		return true
	})
	return out
}
