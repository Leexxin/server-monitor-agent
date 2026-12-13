package snapshot

import (
	"encoding/json"
	"sma/internal/model"
	"strings"
	"testing"
)

func TestInventoryDoesNotExposeRawMachineID(t *testing.T) {
	value := "machine-guid-private-value"
	got := machineHash(value)
	if len(got) != 64 || strings.Contains(got, value) || got != machineHash(" "+value+"\n") || machineHash("") != "" {
		t.Fatal("invalid stable machine hash")
	}
}
func TestHostInventoryBoundsAndCompatibility(t *testing.T) {
	host := hostInfo("test-host")
	if host.Hostname != "test-host" || host.OS == "" || host.SystemMountpoint == "" {
		t.Fatal("existing fields lost")
	}
	if len(host.Interfaces) > 64 {
		t.Fatal("too many interfaces")
	}
	for _, i := range host.Interfaces {
		if len(i.Addresses) > 32 {
			t.Fatal("too many addresses")
		}
	}
	value, err := json.Marshal(host)
	if err != nil {
		t.Fatal(err)
	}
	var legacy struct {
		Hostname string `json:"hostname"`
		OS       string `json:"os"`
	}
	if json.Unmarshal(value, &legacy) != nil || legacy.Hostname != "test-host" {
		t.Fatal("additive JSON incompatible")
	}
	var roundtrip model.Host
	if json.Unmarshal(value, &roundtrip) != nil {
		t.Fatal("invalid JSON")
	}
}
