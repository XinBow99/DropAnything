// Package netif lists the computer's usable network interfaces and labels each
// one (Wi-Fi, phone hotspot, USB tethering, Ethernet, virtual) so the user can
// choose which IP address goes into the QR code.
//
// Labels are best effort: the OS tells us little about what an adapter really
// is, so classify combines OS hints (Windows adapter type and description,
// Linux sysfs) with interface names and the well-known subnets that phones
// hand out when tethering.
package netif

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
)

// Kind is the label shown next to an interface.
type Kind string

const (
	KindWiFi     Kind = "wifi"
	KindHotspot  Kind = "hotspot"
	KindUSB      Kind = "usb"
	KindEthernet Kind = "ethernet"
	KindOther    Kind = "other"
	KindVirtual  Kind = "virtual"
)

// Interface is one IPv4 address on one network adapter.
type Interface struct {
	Name        string // OS name, e.g. "Wi-Fi" or "en0"
	Description string // adapter description when the OS provides one
	IP          netip.Addr
	Kind        Kind
}

func (i Interface) String() string {
	return fmt.Sprintf("%s (%s, %s)", i.IP, i.Name, i.Kind)
}

// osInfo is what the platform-specific code can tell us about an adapter.
type osInfo struct {
	description string
	wireless    bool
}

// ErrNoInterface is returned when no usable LAN address exists.
var ErrNoInterface = errors.New("netif: no usable network interface found")

// List returns every up, non-loopback interface that has a private or
// tethering IPv4 address, best candidates first (virtual adapters last).
func List() ([]Interface, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, fmt.Errorf("netif: list interfaces: %w", err)
	}
	info := platformInfo(ifaces)

	var out []Interface
	for _, ifc := range ifaces {
		if ifc.Flags&net.FlagUp == 0 || ifc.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := ifc.Addrs()
		if err != nil {
			continue // adapter vanished or is unreadable; skip it
		}
		for _, a := range addrs {
			ip, ok := ipv4Of(a)
			if !ok || !usable(ip) {
				continue
			}
			oi := info[ifc.Index]
			out = append(out, Interface{
				Name:        ifc.Name,
				Description: oi.description,
				IP:          ip,
				Kind:        classify(ifc.Name, oi.description, oi.wireless, ip),
			})
		}
	}
	sortByPreference(out)
	return out, nil
}

// Pick selects the interface to advertise. want may be an interface name
// (case-insensitive) or an IP address; empty means "best non-virtual one".
func Pick(list []Interface, want string) (Interface, error) {
	if len(list) == 0 {
		return Interface{}, ErrNoInterface
	}
	if want == "" {
		for _, i := range list {
			if i.Kind != KindVirtual {
				return i, nil
			}
		}
		return list[0], nil
	}
	for _, i := range list {
		if strings.EqualFold(i.Name, want) || i.IP.String() == want {
			return i, nil
		}
	}
	return Interface{}, fmt.Errorf("netif: no interface matches %q", want)
}

var kindRank = map[Kind]int{
	KindWiFi: 0, KindHotspot: 1, KindUSB: 2, KindEthernet: 3, KindOther: 4, KindVirtual: 5,
}

func sortByPreference(list []Interface) {
	slices.SortStableFunc(list, func(a, b Interface) int {
		return kindRank[a.Kind] - kindRank[b.Kind]
	})
}

func ipv4Of(a net.Addr) (netip.Addr, bool) {
	var ip net.IP
	switch v := a.(type) {
	case *net.IPNet:
		ip = v.IP
	case *net.IPAddr:
		ip = v.IP
	default:
		return netip.Addr{}, false
	}
	addr, ok := netip.AddrFromSlice(ip.To4())
	return addr, ok && addr.Is4()
}

// usable reports whether a phone on the same link could reach ip.
// Link-local (169.254/16) addresses mean DHCP failed, so they are skipped.
func usable(ip netip.Addr) bool {
	return ip.IsPrivate() && !ip.IsLinkLocalUnicast()
}

var (
	iPhoneTether   = netip.MustParsePrefix("172.20.10.0/28")   // iPhone hotspot and USB
	androidUSB     = netip.MustParsePrefix("192.168.42.0/24")  // older Android USB tethering
	androidHotspot = netip.MustParsePrefix("192.168.43.0/24")  // older Android hotspot
	windowsICS     = netip.MustParsePrefix("192.168.137.0/24") // Windows Mobile Hotspot / ICS host
)

var (
	hostedHotspotHints = []string{"wi-fi direct virtual adapter", "hosted network virtual adapter"}
	usbHints           = []string{"rndis", "remote ndis", "apple mobile device ethernet", "usb ethernet", "usb tethering"}
	virtualHints       = []string{
		"vethernet", "hyper-v", "virtualbox", "vmware", "wsl", "docker", "tailscale", "zerotier",
		"wireguard", "tap-windows", "openvpn", "vpn", "loopback", "virtual",
		"utun", "awdl", "llw", "veth", "virbr", "br-", "lxc", "tun", "tap",
	}
	wifiNameHints     = []string{"wi-fi", "wifi", "wlan", "wireless", "wlp", "無線"}
	ethernetNameHints = []string{"ethernet", "乙太網路", "eth", "enp", "eno", "ens"}
)

// classify labels one address. It is pure so it can be table-tested.
func classify(name, desc string, wireless bool, ip netip.Addr) Kind {
	n, d := strings.ToLower(name), strings.ToLower(desc)

	// The computer itself is the hotspot (Windows Mobile Hotspot, macOS Internet Sharing).
	// Checked before the virtual rule because these adapters call themselves "virtual".
	if containsAny(d, hostedHotspotHints) || windowsICS.Contains(ip) || strings.HasPrefix(n, "bridge1") {
		return KindHotspot
	}
	if containsAny(d, usbHints) {
		return KindUSB
	}
	if containsAny(n, virtualHints) || containsAny(d, virtualHints) {
		return KindVirtual
	}

	phoneSubnet := iPhoneTether.Contains(ip) || androidUSB.Contains(ip) || androidHotspot.Contains(ip)
	wifi := wireless || containsAny(n, wifiNameHints)
	switch {
	case wifi && phoneSubnet:
		return KindHotspot // computer joined the phone's hotspot
	case wifi:
		return KindWiFi
	case iPhoneTether.Contains(ip) || androidUSB.Contains(ip):
		return KindUSB // wired adapter on a phone subnet: USB tethering
	case containsAny(n, ethernetNameHints) || containsAny(d, ethernetNameHints):
		return KindEthernet
	default:
		return KindOther
	}
}

func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
