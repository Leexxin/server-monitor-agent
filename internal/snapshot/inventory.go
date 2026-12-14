package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"net"
	"sort"
	"strings"

	"sma/internal/model"
)

func machineHash(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("sma-machine-v1\x00" + value))
	return hex.EncodeToString(sum[:])
}

func enrichHost(host *model.Host) {
	host.OSName, host.OSVersion, host.KernelVersion, host.Identity = platformInventory()
	ifaces, err := net.Interfaces()
	if err != nil {
		return
	}
	sort.Slice(ifaces, func(i, j int) bool { return ifaces[i].Name < ifaces[j].Name })
	for _, item := range ifaces {
		if item.Flags&net.FlagLoopback != 0 || len(host.Interfaces) >= 64 {
			continue
		}
		row := model.NetworkInterface{Name: item.Name, MAC: strings.ToLower(item.HardwareAddr.String()), Up: item.Flags&net.FlagUp != 0, Addresses: []string{}}
		addresses, err := item.Addrs()
		if err != nil {
			continue
		}
		for _, value := range addresses {
			ip, _, err := net.ParseCIDR(value.String())
			if err == nil && ip.IsGlobalUnicast() && len(row.Addresses) < 32 {
				row.Addresses = append(row.Addresses, ip.String())
			}
		}
		sort.Strings(row.Addresses)
		if row.MAC != "" || len(row.Addresses) > 0 {
			host.Interfaces = append(host.Interfaces, row)
		}
	}
}
