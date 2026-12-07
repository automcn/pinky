//go:build device

package ui

import (
	"github.com/DIYgod/pinky/cmd/pinky/locales"
	"github.com/DIYgod/pinky/internal/driver"
	"github.com/DIYgod/pinky/internal/driver/harmony"
	mg "github.com/egoist/mygo/ui"
	"os"
	"os/exec"
	"testing"
)

// Run with the phone lock and an already connected HDC wireless target.
func TestDeviceHarmonyWiFiReconnectButton(t *testing.T) {
	addr, hdc := os.Getenv("PINKY_DEVICE"), os.Getenv("PINKY_HDC")
	if addr == "" || hdc == "" {
		t.Skip("set PINKY_DEVICE and PINKY_HDC")
	}
	p := harmony.NewProvider()
	p.Limit(func(id string) bool { return id == addr })
	ga := newStepsApp(t, p)
	ga.waitFor(t, "online", func() bool { return ga.device(addr).Info.State == driver.StateOnline })
	ga.selectPhone(addr)
	if out, err := exec.Command(hdc, "tconn", addr, "-remove").CombinedOutput(); err != nil {
		t.Fatalf("%s: %v", out, err)
	}
	ga.waitFor(t, "offline", func() bool {
		return ga.device(addr).Info.State == driver.StateOffline || ga.device(addr).Status == "offline"
	})
	tt := mg.NewTester(ga.view, 1280, 820)
	tt.Frame()
	tt.Frame()
	if err := tt.Click(locales.PhoneReconnect()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	ga.waitFor(t, "button reconnect", func() bool {
		if msg := ga.add.pair.formErr; msg != "" {
			t.Fatal(msg)
		}
		return ga.page == pagePhones && ga.sel == addr && ga.device(addr).Info.State == driver.StateOnline
	})
}
