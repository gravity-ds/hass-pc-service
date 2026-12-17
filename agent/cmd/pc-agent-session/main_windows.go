//go:build windows

// pc-agent-session is the logon launcher for the Windows session helper.
//
// The helper itself is a console program so it can log to a terminal when run
// by hand. Windows starts Run entries from Explorer, where a console program
// would get a visible Windows Terminal window even if it hides its console
// afterwards. This launcher has the GUI subsystem, so it creates no console
// itself, and starts the helper with CREATE_NO_WINDOW so Windows allocates no
// console window for it either.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const createNoWindow = 0x08000000

func main() {
	executable, err := os.Executable()
	if err != nil {
		os.Exit(1)
	}
	dir := filepath.Dir(executable)
	helper := exec.Command(filepath.Join(dir, "pc-agent.exe"), "-mode", "session")
	helper.Dir = dir
	helper.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
	if err := helper.Start(); err != nil {
		os.Exit(1)
	}
	_ = helper.Process.Release()
}
