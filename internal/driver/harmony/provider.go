package harmony

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"sync"

	"github.com/DIYgod/pinky/internal/driver"
)

// Provider discovers native HarmonyOS devices without passing them to adb.
// Discovery never installs an app, changes a setting, or authorizes a phone.
type Provider struct {
	wifi    *wifiRoster
	find    func() (string, error)
	run     func(context.Context, string, ...string) ([]byte, error)
	usb     func(context.Context) ([]string, error)
	server  func(context.Context) bool
	mu      sync.Mutex
	facts   map[string]driver.Info
	allowed func(string) bool
}

func NewProvider() *Provider {
	return &Provider{find: findHDC, run: runHDC, usb: usbTargets, server: hdcServerRunning, facts: map[string]driver.Info{}}
}

func (*Provider) Platform() driver.Platform { return driver.HarmonyOS }

// Limit restricts device-specific discovery and opening to the selected phones.
func (p *Provider) Limit(allowed func(string) bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.allowed = allowed
}

func (p *Provider) permits(id string) bool {
	p.mu.Lock()
	allowed := p.allowed
	p.mu.Unlock()
	return allowed == nil || allowed(id)
}

// List includes USB devices when the SDK is missing, so plugging in a
// native HarmonyOS phone no longer appears to do nothing.
func (p *Provider) List(ctx context.Context) ([]driver.Info, error) {
	path, err := p.find()
	if err != nil {
		ids, err := p.usb(ctx)
		if err != nil {
			return nil, err
		}
		var infos []driver.Info
		for _, id := range ids {
			if !p.permits(id) {
				continue
			}
			info := baseInfo(id, "usb")
			info.State, info.Setup = driver.StateNeedsSetup, "hdc"
			info.SetupCheck = driver.CheckHost
			info.Detail = "Experimental HarmonyOS support needs hdc from DevEco Studio or the official Command Line Tools. Restart Pinky after installing them; Android ADB does not apply."
			infos = append(infos, info)
		}
		return infos, nil
	}
	// Listing targets starts HDC if it is not running. Do not start a
	// server for users who have no native HarmonyOS phone connected.
	if !p.server(ctx) && (p.wifi == nil || !p.wifi.enabled()) {
		ids, err := p.usb(ctx)
		if err != nil {
			return nil, err
		}
		found := false
		for _, id := range ids {
			if p.permits(id) {
				found = true
				break
			}
		}
		if !found {
			return nil, nil
		}
	}
	out, err := p.run(ctx, path, "list", "targets", "-v")
	if err != nil {
		return nil, err
	}
	infos := parseTargets(string(out))
	if p.wifi != nil {
		infos = p.reconcile(ctx, path, infos)
	}
	filtered := infos[:0]
	for _, info := range infos {
		if p.permits(info.ID) {
			filtered = append(filtered, info)
		}
	}
	infos = filtered
	for i := range infos {
		if infos[i].State != driver.StateOnline {
			continue
		}
		p.mu.Lock()
		fact, ok := p.facts[infos[i].ID]
		p.mu.Unlock()
		if !ok {
			fact = infos[i]
			addr, err := p.endpoint(fact.ID)
			if err != nil {
				return nil, err
			}
			props, err := p.run(ctx, path, "-t", addr, "shell", "param get const.product.model; param get const.ohos.fullname; uitest --version")
			if err != nil {
				return nil, err
			}
			lines := strings.FieldsFunc(strings.TrimSpace(string(props)), func(r rune) bool { return r == '\n' || r == '\r' })
			if len(lines) < 3 || containsFailure(string(props)) {
				infos[i].State, infos[i].Setup = driver.StateNeedsSetup, "harmony_backend"
				infos[i].SetupCheck = "harmony_control"
				infos[i].Detail = "The phone's native UITest control tools are not available."
				continue
			}
			fact.Model, fact.OSVersion = strings.TrimSpace(lines[0]), strings.TrimSpace(lines[1])
			fact.Name = "Huawei " + fact.Model
			p.mu.Lock()
			p.facts[fact.ID] = fact
			p.mu.Unlock()
		}
		infos[i].Name, infos[i].Model, infos[i].OSVersion = fact.Name, fact.Model, fact.OSVersion
	}
	return infos, nil
}

func baseInfo(id, connection string) driver.Info {
	return driver.Info{ID: id, Platform: driver.HarmonyOS, Name: "HarmonyOS phone", Connection: connection, Backend: "hdc"}
}

func parseTargets(out string) []driver.Info {
	var infos []driver.Info
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 3 || (fields[1] != "USB" && fields[1] != "TCP") || seen[fields[0]] {
			continue
		}
		seen[fields[0]] = true
		connection := "usb"
		if fields[1] == "TCP" {
			connection = "wifi"
		}
		info := baseInfo(fields[0], connection)
		switch strings.ToLower(fields[2]) {
		case "unauthorized":
			info.State, info.Setup = driver.StateUnauthorized, driver.FixAuthorize
			info.Detail = "Unlock the HarmonyOS phone and allow USB debugging from this computer."
		case "connected":
			info.State = driver.StateOnline
		default:
			info.State = driver.StateOffline
			info.Detail = "The HarmonyOS phone is not connected through HDC."
		}
		infos = append(infos, info)
	}
	return infos
}

func (p *Provider) Open(ctx context.Context, id string) (driver.Device, error) {
	if !p.permits(id) {
		return nil, driver.ErrNotFound
	}
	infos, err := p.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, info := range infos {
		if info.ID == id {
			if info.State == driver.StateUnauthorized {
				return nil, fmt.Errorf("HarmonyOS phone needs debugging authorization: %w", driver.ErrOffline)
			}
			if info.State != driver.StateOnline {
				return nil, fmt.Errorf("native HarmonyOS control tools are unavailable: %w", driver.ErrUnsupported)
			}
			path, err := p.find()
			if err != nil {
				return nil, err
			}
			return &Device{endpoint: p.endpoint, info: info, path: path, run: p.run, labels: map[string]string{}}, nil
		}
	}
	return nil, driver.ErrNotFound
}

var _ driver.Provider = (*Provider)(nil)

func (p *Provider) ConnectHarmonyWiFi(ctx context.Context, addr string) (driver.Info, error) {
	target, err := netip.ParseAddrPort(addr)
	if err != nil || !target.Addr().Is4() || target.Port() == 0 {
		return driver.Info{}, fmt.Errorf("invalid HDC IPv4 address and port: %q", addr)
	}
	addr = target.String()
	if !p.permits(addr) {
		return driver.Info{}, driver.ErrNotFound
	}
	path, err := p.find()
	if err != nil {
		return driver.Info{}, err
	}
	if _, err = p.run(ctx, path, "tconn", addr); err != nil {
		return driver.Info{}, err
	}
	out, err := p.run(ctx, path, "list", "targets", "-v")
	if err != nil {
		return driver.Info{}, err
	}
	for _, info := range parseTargets(string(out)) {
		if info.ID == addr && info.Connection == "wifi" && info.State == driver.StateOnline {
			id, err := p.enroll(ctx, path, addr)
			info.ID = id
			return info, err
		}
	}
	return driver.Info{}, driver.ErrOffline
}
