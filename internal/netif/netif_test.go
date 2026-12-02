package netif

import (
	"net/netip"
	"testing"
)

func TestClassify(t *testing.T) {
	tests := []struct {
		name, ifname, desc string
		wireless           bool
		ip                 string
		want               Kind
	}{
		{"home wifi", "Wi-Fi", "Intel(R) Wi-Fi 6E AX211", true, "192.168.1.23", KindWiFi},
		{"wifi by name only", "wlan0", "", false, "10.0.0.5", KindWiFi},
		{"joined iPhone hotspot", "Wi-Fi", "", true, "172.20.10.3", KindHotspot},
		{"joined Android hotspot", "Wi-Fi", "", true, "192.168.43.120", KindHotspot},
		{"iPhone USB tethering", "乙太網路 3", "Apple Mobile Device Ethernet", false, "172.20.10.2", KindUSB},
		{"Android RNDIS", "乙太網路 4", "Remote NDIS based Internet Sharing Device", false, "10.12.0.7", KindUSB},
		{"wired on iPhone subnet", "eth1", "", false, "172.20.10.4", KindUSB},
		{"Windows Mobile Hotspot host", "區域連線* 10", "Microsoft Wi-Fi Direct Virtual Adapter #2", true, "192.168.137.1", KindHotspot},
		{"macOS Internet Sharing", "bridge100", "", false, "192.168.2.1", KindHotspot},
		{"Hyper-V switch", "vEthernet (WSL)", "Hyper-V Virtual Ethernet Adapter", false, "172.28.0.1", KindVirtual},
		{"VirtualBox host-only", "VirtualBox Host-Only Network", "", false, "192.168.56.1", KindVirtual},
		{"docker bridge", "docker0", "", false, "172.17.0.1", KindVirtual},
		{"wired LAN", "乙太網路", "Realtek PCIe GbE Family Controller", false, "192.168.1.10", KindEthernet},
		{"linux wired", "enp3s0", "", false, "192.168.1.11", KindEthernet},
		{"unknown mac adapter", "en0", "", false, "192.168.1.12", KindOther},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := classify(tt.ifname, tt.desc, tt.wireless, netip.MustParseAddr(tt.ip))
			if got != tt.want {
				t.Errorf("classify(%q, %q, %v, %s) = %s, want %s", tt.ifname, tt.desc, tt.wireless, tt.ip, got, tt.want)
			}
		})
	}
}

func TestUsable(t *testing.T) {
	for ip, want := range map[string]bool{
		"192.168.1.2": true, "10.0.0.1": true, "172.20.10.2": true,
		"169.254.10.1": false, "8.8.8.8": false, "127.0.0.1": false,
	} {
		if got := usable(netip.MustParseAddr(ip)); got != want {
			t.Errorf("usable(%s) = %v, want %v", ip, got, want)
		}
	}
}

func TestPick(t *testing.T) {
	list := []Interface{
		{Name: "vEthernet (WSL)", IP: netip.MustParseAddr("172.28.0.1"), Kind: KindVirtual},
		{Name: "Wi-Fi", IP: netip.MustParseAddr("192.168.1.23"), Kind: KindWiFi},
		{Name: "乙太網路", IP: netip.MustParseAddr("192.168.1.10"), Kind: KindEthernet},
	}
	sortByPreference(list)

	t.Run("default skips virtual and prefers wifi", func(t *testing.T) {
		got, err := Pick(list, "")
		if err != nil || got.Name != "Wi-Fi" {
			t.Fatalf("Pick(\"\") = %v, %v; want Wi-Fi", got, err)
		}
	})
	t.Run("by name, case-insensitive", func(t *testing.T) {
		got, err := Pick(list, "wi-fi")
		if err != nil || got.Name != "Wi-Fi" {
			t.Fatalf("got %v, %v", got, err)
		}
	})
	t.Run("by IP", func(t *testing.T) {
		got, err := Pick(list, "192.168.1.10")
		if err != nil || got.Name != "乙太網路" {
			t.Fatalf("got %v, %v", got, err)
		}
	})
	t.Run("no match", func(t *testing.T) {
		if _, err := Pick(list, "nope"); err == nil {
			t.Fatal("want error")
		}
	})
	t.Run("only virtual still returns something", func(t *testing.T) {
		got, err := Pick(list[2:], "") // after sorting, index 2 is the virtual one
		if err != nil || got.Kind != KindVirtual {
			t.Fatalf("got %v, %v", got, err)
		}
	})
	t.Run("empty list", func(t *testing.T) {
		if _, err := Pick(nil, ""); err != ErrNoInterface {
			t.Fatalf("err = %v, want ErrNoInterface", err)
		}
	})
}
