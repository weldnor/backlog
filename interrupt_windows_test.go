package main_test

import (
	"os/exec"
	"syscall"
)

var generateConsoleCtrlEvent = syscall.NewLazyDLL("kernel32.dll").NewProc("GenerateConsoleCtrlEvent")

// prepareInterrupt starts cmd in a process group of its own, so that the
// Ctrl+Break interrupt sends it reaches the child alone and not this test.
func prepareInterrupt(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CreationFlags |= syscall.CREATE_NEW_PROCESS_GROUP
}

// interrupt sends Ctrl+Break, which Go delivers to the child as os.Interrupt.
// Windows has no other way to interrupt a process: os.Process.Signal does not
// support os.Interrupt there. The child must share this process's console.
func interrupt(cmd *exec.Cmd) error {
	const ctrlBreakEvent = 1
	if ok, _, err := generateConsoleCtrlEvent.Call(ctrlBreakEvent, uintptr(cmd.Process.Pid)); ok == 0 {
		return err
	}
	return nil
}
