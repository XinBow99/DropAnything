//go:build windows

package netif

import (
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

// platformInfo reads adapter descriptions and types from GetAdaptersAddresses.
// Failure is not fatal: classification falls back to names and subnets.
func platformInfo(_ []net.Interface) map[int]osInfo {
	out := map[int]osInfo{}
	size := uint32(16 * 1024)
	for range 3 {
		buf := make([]byte, size)
		first := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, windows.GAA_FLAG_INCLUDE_PREFIX, 0, first, &size)
		if err == windows.ERROR_BUFFER_OVERFLOW {
			continue // size now holds the required length
		}
		if err != nil {
			return out
		}
		for a := first; a != nil; a = a.Next {
			idx := int(a.IfIndex)
			if idx == 0 {
				idx = int(a.Ipv6IfIndex)
			}
			out[idx] = osInfo{
				description: windows.UTF16PtrToString(a.Description),
				wireless:    a.IfType == windows.IF_TYPE_IEEE80211,
			}
		}
		return out
	}
	return out
}
