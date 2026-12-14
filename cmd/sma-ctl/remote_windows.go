package main

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sma/internal/winagent"
	"strconv"
	"strings"
)

func scopedFirewall(address string, activate bool) error {
	_, port, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return fmt.Errorf("invalid firewall port")
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	program = filepath.Join(filepath.Dir(program), "sma.exe")
	existing := ""
	if activate {
		existing = fmt.Sprintf("else { Set-NetFirewallRule -Name 'SMA-Agent-Inbound' -Enabled True -Direction Inbound -Action Allow -Protocol TCP -LocalPort %d -Program '%s' | Out-Null }", n, strings.ReplaceAll(program, "'", "''"))
	}
	script := fmt.Sprintf("$ErrorActionPreference='Stop'; if (-not (Get-NetFirewallRule -Name 'SMA-Agent-Inbound' -ErrorAction SilentlyContinue)) { New-NetFirewallRule -Name 'SMA-Agent-Inbound' -DisplayName 'SMA Agent inbound' -Direction Inbound -Action Allow -Protocol TCP -LocalPort %d -RemoteAddress LocalSubnet -Profile Any -Program '%s' | Out-Null } %s", n, strings.ReplaceAll(program, "'", "''"), existing)
	powershell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if out, err := exec.Command(powershell, "-NoProfile", "-NonInteractive", "-Command", script).CombinedOutput(); err != nil {
		return fmt.Errorf("configure SMA firewall: %w: %s", err, out)
	}
	return nil
}
func enableRemote() error {
	old, err := winagent.ReadConfig()
	if err != nil {
		return err
	}
	c := old
	host, port, err := net.SplitHostPort(c.ListenAddress)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		c.ListenAddress = net.JoinHostPort("0.0.0.0", port)
	}
	if err = winagent.SaveConfig(c); err != nil {
		return err
	}
	if err = serviceAction("restart"); err != nil {
		return restoreConfig(old, err)
	}
	if err = doctor(); err != nil {
		return restoreConfig(old, err)
	}
	if err = scopedFirewall(c.ListenAddress, true); err != nil {
		return restoreConfig(old, err)
	}
	fmt.Println("Authenticated remote access enabled; existing firewall source restrictions retained, or LocalSubnet used for a new rule.")
	return nil
}
