//go:build !windows && !(linux && cgo)

package pob

import (
	"fmt"
	"os"
	"os/exec"
)

// RunEngine needs Path of Building's Windows runtime (LuaJIT's lua51.dll).
func RunEngine(dir string) int {
	fmt.Fprintln(os.Stderr, "bridge: engine: Path of Building runs on Windows only")
	return 1
}

func hideConsole(*exec.Cmd) {}
