//go:build !linux && !windows

package snapshot

import "sma/internal/model"

func platformInventory() (string, string, string, *model.HostIdentity) { return "", "", "", nil }
