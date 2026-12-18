//go:build darwin

package player

import "os/exec"

func hideCmdWindow(_ *exec.Cmd) {}
