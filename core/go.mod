module specrune

go 1.27

// go fix 门禁依赖 1.27.3 起 errorsastype 的 error 约束判断：更低版本会对
// 非 error 的 errors.As 目标（internal/mem/sqlite.go 的 primaryCodeOf）
// 给出编译不过的建议，且 cmd/fix 无逐行抑制。
toolchain go1.27.3

require (
	github.com/klauspost/compress v1.20.3
	golang.org/x/sys v0.48.0
	golang.org/x/text v0.41.0
)
