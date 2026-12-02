//go:build !windows

package netif

import (
	"net"
	"os"
	"path/filepath"
)

// platformInfo marks wireless adapters on Linux via sysfs. macOS exposes no
// cheap equivalent, so there classification relies on names and subnets.
func platformInfo(ifaces []net.Interface) map[int]osInfo {
	out := map[int]osInfo{}
	for _, ifc := range ifaces {
		if _, err := os.Stat(filepath.Join("/sys/class/net", ifc.Name, "wireless")); err == nil {
			out[ifc.Index] = osInfo{wireless: true}
		}
	}
	return out
}
