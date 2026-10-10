package cli

import (
	"os"
	"testing"
)

// TestMain 唯一的职责：剥离仓库定位环境变量（req:engineering#runtime-directory-retired 测试隔离契约）。
//
// repoRoot() 的解析顺序是 --repo → SPECRUNE_REPO → 从 Cwd 向上找。测试全靠
// App.Cwd 指向 t.TempDir() 隔离，但在 SpecRune 自家会话（子代理）里跑 go test
// 时，环境带着 SPECRUNE_REPO 指向真实仓库根，所有隔离全部失效——2026-09-26
// 事故：生命周期测试对真实仓库执行了 uninstall --yes，删掉了整个 dogfood
// .specrune/。环境变量只能在进程级预设，TestMain 是唯一能赶在所有测试之前
// 剥掉它的位置。
//
// （曾经还负责「禁止拉起守护进程」标记与用户级仓库注册表残留清理，两者都
// 随守护进程与 repos.json 注册表删除而退休——没有进程可拉起，也没有注册表
// 可留残留。）
func TestMain(m *testing.M) {
	_ = os.Unsetenv("SPECRUNE_REPO")
	os.Exit(m.Run())
}

// 哨兵：TestMain 必须剥掉 SPECRUNE_REPO，否则继承自外层会话（如 SpecRune
// 子代理）的仓库根会劫持所有 repoRoot() 解析，测试隔离失效（事故见 TestMain
// 注释）。后续测试仍可用 t.Setenv 覆盖，这里只锁「套件启动时它是空的」。
func TestSuiteStartsWithoutRepoEnv(t *testing.T) {
	if v := os.Getenv("SPECRUNE_REPO"); v != "" {
		t.Fatalf("SPECRUNE_REPO 应被 TestMain 剥离，实际为 %q", v)
	}
}
