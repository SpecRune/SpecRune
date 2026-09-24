package channel

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// =============================================================================
// channel 定位
// =============================================================================

// ResolveErrorKind 说明定位失败的类别。
//
// CLI 靠它决定该说什么（以及退出码），但**不**靠它拼消息——消息在构造时
// 就写好了，与上游逐字一致。分类与文案分开的理由很实际：同一类失败在不同
// 调用点需要不同的补救提示（`send` 提示 `--scope`，`rm` 提示目录位置），
// 而「找不到」这个事实只有一个。
type ResolveErrorKind string

const (
	// ResolveNotFound 是任何作用域里都没有这个 channel。
	ResolveNotFound ResolveErrorKind = "not-found"
	// ResolveAmbiguous 是同一个名字落在多个桶里。
	ResolveAmbiguous ResolveErrorKind = "ambiguous"
	// ResolveScopeConflict 是全局与项目里各有一个同名 channel。
	ResolveScopeConflict ResolveErrorKind = "scope-conflict"
)

// ResolveError 是 channel 定位失败。
type ResolveError struct {
	Kind    ResolveErrorKind
	Message string
}

func (e *ResolveError) Error() string { return e.Message }

// ResolveOptions 覆盖定位时的作用域与工作目录。
type ResolveOptions struct {
	// Scope 非空时只在该作用域里找。
	Scope Scope
	// Cwd 非空时用它派生项目桶，而不是当前工作目录。
	Cwd string
}

// projectForScope 算出给定作用域对应的桶。
func projectForScope(scope Scope, cwd string) string {
	if scope == ScopeGlobal {
		return GlobalProjectKey
	}
	if cwd != "" {
		return ProjectKey(cwd)
	}
	return CurrentProjectKey()
}

// ResolveRefForCreate 为一次**新建**算出目标位置。
//
// 与 ResolveExistingRef 的区别在于它不检查存在性：新建的语义就是「这里本来
// 还没有」，拿存在性去拦它等于永远建不出来。它只负责把名字校验掉——名字会
// 变成路径段。
func ResolveRefForCreate(name string, opts ResolveOptions) (Ref, error) {
	if err := AssertSafeName(name, "channel"); err != nil {
		return Ref{}, err
	}
	scope := opts.Scope
	if scope == "" {
		scope = ScopeProject
	}
	project := projectForScope(scope, opts.Cwd)
	dir, err := ChannelDir(name, project)
	if err != nil {
		return Ref{}, err
	}
	return Ref{Name: name, Scope: scope, Project: project, Dir: dir}, nil
}

// ResolveExistingRef 为一个**已存在**的 channel 定位。
//
// 定位顺序刻意是「显式作用域 → 全局 → 当前桶 → 全盘唯一匹配」，而不是
// 「当前桶优先」：用户在一个新 cwd 里跑 `channel send <name>` 时，如果当前
// 桶里恰好也有一个同名 channel，按「当前桶优先」会静默地把消息写进另一个
// 事件流——两条流各自看都正常，但对方永远收不到。宁可报「多个桶里都有，
// 请用 --scope」，也不要猜。
func ResolveExistingRef(name string, opts ResolveOptions) (Ref, error) {
	if err := AssertSafeName(name, "channel"); err != nil {
		return Ref{}, err
	}
	MigrateLegacyChannels()

	if opts.Scope != "" {
		project := projectForScope(opts.Scope, opts.Cwd)
		dir, err := ChannelDir(name, project)
		if err != nil {
			return Ref{}, err
		}
		ref := Ref{Name: name, Scope: opts.Scope, Project: project, Dir: dir}
		if !fileExists(ref.EventsPath()) {
			return Ref{}, &ResolveError{
				Kind: ResolveNotFound,
				Message: fmt.Sprintf("Channel '%s' not found in %s scope (%s)",
					name, opts.Scope, project),
			}
		}
		pinProject(project)
		return ref, nil
	}

	current := CurrentProjectKey()

	var projectMatches []string
	for _, project := range ListProjects() {
		if project == GlobalProjectKey {
			continue
		}
		if eventsExistIn(name, project) {
			projectMatches = append(projectMatches, project)
		}
	}
	globalExists := eventsExistIn(name, GlobalProjectKey)

	if globalExists && len(projectMatches) > 0 {
		return Ref{}, &ResolveError{
			Kind: ResolveScopeConflict,
			Message: fmt.Sprintf(
				"Channel '%s' exists in global and project scopes. Use --scope global or --scope project.",
				name),
		}
	}

	if globalExists {
		return refFor(name, ScopeGlobal, GlobalProjectKey)
	}
	if eventsExistIn(name, current) {
		return refFor(name, ScopeProject, current)
	}
	if len(projectMatches) == 1 {
		return refFor(name, ScopeProject, projectMatches[0])
	}
	if len(projectMatches) > 1 {
		return Ref{}, &ResolveError{
			Kind: ResolveAmbiguous,
			Message: fmt.Sprintf(
				"Channel '%s' exists in multiple project buckets: %s. Run from the owning project cwd or use --scope.",
				name, strings.Join(projectMatches, ", ")),
		}
	}

	return Ref{}, &ResolveError{
		Kind: ResolveNotFound,
		Message: fmt.Sprintf(
			"Channel '%s' not found in current project bucket (%s) or any known scope",
			name, current),
	}
}

func refFor(name string, scope Scope, project string) (Ref, error) {
	dir, err := ChannelDir(name, project)
	if err != nil {
		return Ref{}, err
	}
	pinProject(project)
	return Ref{Name: name, Scope: scope, Project: project, Dir: dir}, nil
}

// pinProject 把刚解析出的桶写回 TRELLIS_CHANNEL_PROJECT。
//
// 这条**副作用**是协议的一部分，不是实现细节：解析可能命中「当前 cwd 的桶
// 里没有、但全盘只有一个别的桶里有」这条分支，而后续步骤（尤其是派发
// supervisor）会再算一次 CurrentProjectKey。不把它钉住的话，子进程的工作
// 目录一变就会落到另一个桶，写进一条不存在的事件流——两边的日志各自看都
// 正常，就是互相看不见。
func pinProject(project string) {
	_ = os.Setenv(envChannelProject, project)
}

// eventsFileFor 拼出某个桶里某个名字的 events.jsonl 路径。
//
// 名字非法时返回 ok=false 而不是报错：调用方是「扫遍所有桶找同名 channel」，
// 遇到一个历史上建出来的非法目录应当跳过它继续找，而不是让整次定位失败。
func eventsFileFor(name, project string) (string, bool) {
	if !IsSafeName(name) {
		return "", false
	}
	return filepath.Join(ProjectDir(project), name, "events.jsonl"), true
}

// eventsExistIn 判断某桶里是否存在这个名字的 channel。
func eventsExistIn(name, project string) bool {
	path, ok := eventsFileFor(name, project)
	return ok && fileExists(path)
}

// IsNotFound 判断错误是否是「找不到 channel」。
func IsNotFound(err error) bool {
	var re *ResolveError
	return errors.As(err, &re) && re.Kind == ResolveNotFound
}

// IsAmbiguous 判断错误是否是「同名 channel 落在多个桶」。
func IsAmbiguous(err error) bool {
	var re *ResolveError
	return errors.As(err, &re) &&
		(re.Kind == ResolveAmbiguous || re.Kind == ResolveScopeConflict)
}
