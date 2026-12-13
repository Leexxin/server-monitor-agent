//go:build linux

package snapshot

import (
	"golang.org/x/sys/unix"
	"os"
	"sma/internal/model"
	"strings"
)

func readInventoryFile(path string) string {
	b, err := os.ReadFile(path)
	if err != nil || len(b) > 65536 {
		return ""
	}
	return strings.TrimSpace(string(b))
}
func osRelease(value string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(value, "\n") {
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		if key == "PRETTY_NAME" || key == "VERSION_ID" {
			out[key] = strings.Trim(val, "\"'")
		}
	}
	return out
}
func platformInventory() (string, string, string, *model.HostIdentity) {
	release := osRelease(readInventoryFile("/etc/os-release"))
	identity := &model.HostIdentity{MachineIDHash: machineHash(readInventoryFile("/etc/machine-id")), SystemUUID: strings.ToLower(readInventoryFile("/sys/class/dmi/id/product_uuid"))}
	if identity.MachineIDHash == "" && identity.SystemUUID == "" {
		identity = nil
	}
	var info unix.Utsname
	kernel := ""
	if unix.Uname(&info) == nil {
		for _, b := range info.Release {
			if b == 0 {
				break
			}
			kernel += string(byte(b))
		}
	}
	return release["PRETTY_NAME"], release["VERSION_ID"], kernel, identity
}
