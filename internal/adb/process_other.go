//go:build !windows

package adb

import "os/exec"

func hide(c *exec.Cmd) {}
