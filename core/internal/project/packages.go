package project

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"specrune/internal/disk"
	"specrune/internal/spec"
)

// packagesLineRe 匹配 config.yaml 顶层的 `packages:` 行。
//
// 判决条件是「已经声明过就什么都不做」：用户手写的包声明比任何探测结果都
// 准确，重复 init 不该把它覆盖成探测值。
var packagesLineRe = regexp.MustCompile(`(?m)^packages\s*:`)

// SubmodulePaths 解析 `.gitmodules`，返回 path → name。
//
// 只在 init 时用来给包声明标 `type: submodule`，所以不追求完整实现：读的是
// `[submodule "x"]` 段与其中的 `path = ...` 两行。解析不出来时返回空，而不是
// 报错——一个格式怪异的 `.gitmodules` 不该让 init 失败。
func SubmodulePaths(repoRoot string) map[string]string {
	raw, err := os.ReadFile(filepath.Join(repoRoot, ".gitmodules"))
	if err != nil {
		return nil
	}
	out := map[string]string{}
	name := ""
	for line := range strings.SplitSeq(string(raw), "\n") {
		t := strings.TrimSpace(line)
		if m := submoduleHeaderRe.FindStringSubmatch(t); m != nil {
			name = m[1]
			continue
		}
		if name != "" && strings.HasPrefix(t, "path") {
			if _, v, ok := strings.Cut(t, "="); ok {
				if p := normalizePkgPath(v); p != "" && p != "." {
					out[p] = name
				}
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

var submoduleHeaderRe = regexp.MustCompile(`^\[submodule\s+"([^"]+)"\]`)

func normalizePkgPath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	p = strings.TrimPrefix(p, "./")
	return strings.TrimRight(p, "/")
}

// isGitRepoDir 判断某个包目录里有自己的 `.git`。
//
// `.git` 既可能是目录（普通仓库）也可能是文件（worktree / submodule 的
// gitdir 指针），两种都算。
func isGitRepoDir(abs string) bool {
	_, err := os.Stat(filepath.Join(abs, ".git"))
	return err == nil
}

// EnsureMonorepoConfig 把包声明写进 `.specrune/config.yaml`。
//
// 为什么必须写：`--package` 只影响 init 铺哪些目录，而读取侧
// （`context --mode packages`、`task create --package`、构建期校验）走的是
// config.yaml 的 `packages:`。两边不一致的症状是「init 出来的规范目录有
// api/，但 task create --package api 说这个包不存在」。
//
// 与上游同样**追加而不是重写**：config.yaml 是用户的文件，他们已经写进去的
// 注释与取值都要保住。
func EnsureMonorepoConfig(repoRoot string, packages map[string]string) error {
	if len(packages) == 0 {
		return nil
	}
	cfgPath := filepath.Join(disk.WorkflowDir(repoRoot), disk.FileConfig)
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		// 配置还没落盘（init 的调用顺序变化）：这里什么都不做，
		// 让 init 自己的写入步骤去建它，而不是抢先生成一份半成品。
		return nil
	}
	content := string(raw)
	if packagesLineRe.MatchString(content) {
		return nil
	}

	submodules := SubmodulePaths(repoRoot)
	names := make([]string, 0, len(packages))
	for name := range packages {
		names = append(names, name)
	}
	sort.Strings(names)

	lines := []string{"", "# Auto-detected monorepo packages", "packages:"}
	defaultPkg := ""
	for _, name := range names {
		dir := spec.SanitizePkgName(name)
		if dir == "" {
			continue
		}
		p := normalizePkgPath(packages[name])
		lines = append(lines, "  "+dir+":")
		lines = append(lines, "    path: "+p)
		if _, ok := submodules[p]; ok {
			lines = append(lines, "    type: submodule")
		} else if p != "" && isGitRepoDir(filepath.Join(repoRoot, filepath.FromSlash(p))) {
			lines = append(lines, "    git: true")
		}
		// 默认包取第一个非 submodule 的包：submodule 常常是一个只读的
		// 外部仓库，把新任务默认记到它名下是错的方向。
		if _, isSub := submodules[p]; defaultPkg == "" && !isSub {
			defaultPkg = dir
		}
	}
	if defaultPkg != "" {
		lines = append(lines, "default_package: "+defaultPkg)
	}

	out := strings.TrimRight(content, " \t\r\n") + "\n" + strings.Join(lines, "\n") + "\n"
	return disk.WriteFileAtomic(cfgPath, []byte(out), 0o644)
}
