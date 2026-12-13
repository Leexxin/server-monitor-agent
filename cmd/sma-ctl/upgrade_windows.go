package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sma/internal/securefile"
	"sma/internal/winagent"
	"strconv"
)

// The management executable must exit before MSI replaces it. The detached worker
// runs a protected copy outside Program Files and reports its result in a log.
func onlineUpgrade(checkOnly bool) error {
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	script, err := os.ReadFile(filepath.Join(filepath.Dir(executable), "upgrade-sma.ps1"))
	if err != nil {
		return err
	}
	root := filepath.Join(winagent.DataDir(), "updates")
	if err = os.MkdirAll(root, 0700); err != nil {
		return err
	}
	if err = securefile.Protect(root, true); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(root, "worker-")
	if err != nil {
		return err
	}
	if err = securefile.Protect(stage, true); err != nil {
		return err
	}
	path := filepath.Join(stage, "upgrade-sma.ps1")
	if err = winagent.WriteProtected(path, script); err != nil {
		return err
	}
	logPath := filepath.Join(stage, "upgrade.log")
	output, err := os.OpenFile(filepath.Join(stage, "console.log"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer output.Close()
	powershell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	args := []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", path, "-WaitForProcessId", strconv.Itoa(os.Getpid()), "-LogPath", logPath}
	if checkOnly {
		args = append(args, "-CheckOnly")
	}
	command := exec.Command(powershell, args...)
	command.Stdout = output
	command.Stderr = output
	if err = command.Start(); err != nil {
		return err
	}
	fmt.Printf("Online upgrade worker started (PID %d). Result log: %s\n", command.Process.Pid, logPath)
	return command.Process.Release()
}
