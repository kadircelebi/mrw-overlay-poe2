//go:build !windows

package app

import (
	"os/exec"
	"runtime"
)

func openURL(url string) error {
	return openTarget(url)
}

func openFolder(dir string) error {
	return openTarget(dir)
}

func openTarget(target string) error {
	cmd := "xdg-open"
	if runtime.GOOS == "darwin" {
		cmd = "open"
	}
	return exec.Command(cmd, target).Start()
}
