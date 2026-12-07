package harmony

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/DIYgod/pinky/internal/driver"
)

func TestKnownHarmonyPhoneRoams(t *testing.T) {
	const lan = "192.168.1.132:5555"
	const hotspot = "192.168.43.1:5555"
	const mac = "02:00:00:00:00:01"
	file := filepath.Join(t.TempDir(), "wifi.json")
	p := NewProvider()
	if err := p.EnableWiFiRoaming(file); err != nil {
		t.Fatal(err)
	}
	r := p.wifi
	fp := sha256.Sum256(make([]byte, 32))
	r.phones[lan] = wifiPhone{Fingerprint: hex.EncodeToString(fp[:]), Addresses: []string{lan}, MACs: []string{mac}}
	n := localNetwork{subnets: []netip.Prefix{netip.MustParsePrefix("192.168.43.4/24")}, gateway: netip.MustParseAddr("192.168.43.1")}
	r.network = func(context.Context) localNetwork { return n }
	if got := n.candidates(r.phones[lan]); !slices.Equal(got, []string{hotspot}) {
		t.Fatal(got)
	}
	peer := strings.Repeat("11", 32)
	p.run = func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if !slices.Equal(args, []string{"-t", hotspot, "shell", "bm get --udid"}) {
			t.Fatalf("unexpected HDC call %q", args)
		}
		return []byte(peer), nil
	}
	info := baseInfo(hotspot, "wifi")
	info.State = driver.StateOnline
	check := func(want driver.State) {
		delete(r.next, lan)
		rows := p.reconcile(context.Background(), "hdc", []driver.Info{info})
		if rows[0].ID != lan || rows[0].State != want {
			t.Fatalf("unexpected devices: %+v", rows)
		}
	}
	check(driver.StateOffline)
	peer = strings.Repeat("00", 32)
	p.SetPaused(lan, true)
	check(driver.StateOffline)
	p.SetPaused(lan, false)
	check(driver.StateOnline)
	if addr, err := p.endpoint(lan); err != nil || addr != hotspot {
		t.Fatalf("route %s %v", addr, err)
	}
	p = NewProvider()
	if err := p.EnableWiFiRoaming(file); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(p.wifi.phones[lan].Addresses, hotspot) {
		t.Fatal("hotspot was not saved")
	}
	n.subnets = []netip.Prefix{netip.MustParsePrefix("192.168.1.9/24")}
	n.neighbors = map[string][]netip.Addr{mac: {netip.MustParseAddr("192.168.1.133"), netip.MustParseAddr("192.168.1.53")}}
	if got := n.candidates(p.wifi.phones[lan]); !slices.Equal(got, []string{"192.168.1.133:5555", "192.168.1.53:5555", lan}) {
		t.Fatalf("LAN candidates %v", got)
	}
}

func TestAuthorizedHDCMovesToUnknownLANAddress(t *testing.T) {
	const old = "192.0.2.132:5555"
	const current = "192.0.2.53:5555"
	p := NewProvider()
	if err := p.EnableWiFiRoaming(filepath.Join(t.TempDir(), "phones.json")); err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(make([]byte, 32))
	p.wifi.phones[old] = wifiPhone{Fingerprint: hex.EncodeToString(digest[:]), Addresses: []string{old}}
	p.wifi.network = func(context.Context) localNetwork { return localNetwork{} }
	p.run = func(_ context.Context, _ string, args ...string) ([]byte, error) {
		if !slices.Equal(args, []string{"-t", current, "shell", "bm get --udid"}) {
			t.Fatalf("unexpected %q", args)
		}
		return []byte(strings.Repeat("00", 32)), nil
	}
	info := baseInfo(current, "wifi")
	info.State = driver.StateOnline
	rows := p.reconcile(context.Background(), "hdc", []driver.Info{info})
	if len(rows) != 1 || rows[0].ID != old || rows[0].WiFi.Endpoint != current || rows[0].State != driver.StateOnline {
		t.Fatalf("rows: %+v", rows)
	}
}
