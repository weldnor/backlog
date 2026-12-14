//go:build !windows

package main_test

import (
	"os"
	"os/exec"
)

func prepareInterrupt(cmd *exec.Cmd) {}

// interrupt sends SIGINT, the signal Ctrl+C sends.
func interrupt(cmd *exec.Cmd) error { return cmd.Process.Signal(os.Interrupt) }
