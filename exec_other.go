//go:build !windows

package main

import (
	"os/exec"
	"syscall"
	"time"
)

func hideWindow(cmd *exec.Cmd) {}

func prepareAgentCommand(cmd *exec.Cmd) {
	cmd.WaitDelay = 2 * time.Second
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
