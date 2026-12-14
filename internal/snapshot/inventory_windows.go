//go:build windows

package snapshot

import (
	"golang.org/x/sys/windows/registry"
	"sma/internal/model"
)

func registryText(path, name string) string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return ""
	}
	defer k.Close()
	value, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return value
}
func platformInventory() (string, string, string, *model.HostIdentity) {
	const osPath = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	identity := &model.HostIdentity{MachineIDHash: machineHash(registryText(`SOFTWARE\Microsoft\Cryptography`, "MachineGuid"))}
	if identity.MachineIDHash == "" {
		identity = nil
	}
	return registryText(osPath, "ProductName"), registryText(osPath, "DisplayVersion"), registryText(osPath, "CurrentBuildNumber"), identity
}
