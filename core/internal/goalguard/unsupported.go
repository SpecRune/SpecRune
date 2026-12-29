//go:build !darwin && !linux

package goalguard

import (
	"errors"
	"io"
)

var errUnsupported = errors.New("仅 macOS 和 Linux 支持 Codex 原生 Goal 守卫")

func InstallLock() error { return errUnsupported }

func RunStage(io.Writer) error       { return errUnsupported }
func Request(action, ref string) doc { return doc{"ok": false, "reason": errUnsupported.Error()} }
