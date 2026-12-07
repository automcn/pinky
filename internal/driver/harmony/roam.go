// Native HDC addresses change when the computer joins the phone's hotspot.
// Keep the first wireless ID as the gateway key and resolve it at use time.
package harmony

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/DIYgod/pinky/internal/driver"
)

type wifiPhone struct {
	Fingerprint string
	LastAddress string
	Addresses   []string
	MACs        []string
}

type wifiRoster struct {
	sync.Mutex
	network           func(context.Context) localNetwork
	file              string
	phones            map[string]wifiPhone
	route             map[string]string
	next              map[string]time.Time
	paused, forgotten map[string]bool
}

func (p *Provider) EnableWiFiRoaming(file string) error {
	r := &wifiRoster{network: readNetwork, file: file, phones: map[string]wifiPhone{}, route: map[string]string{}, next: map[string]time.Time{}, paused: map[string]bool{}, forgotten: map[string]bool{}}
	data, err := os.ReadFile(file)
	if err == nil {
		if err = json.Unmarshal(data, &r.phones); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if r.phones == nil {
		return errors.New("invalid HarmonyOS Wi-Fi roster")
	}
	p.wifi = r
	return nil
}

func (r *wifiRoster) save() error {
	data, err := json.MarshalIndent(r.phones, "", "  ")
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(r.file), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(r.file), ".harmony-wifi-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), r.file)
}

func (p *Provider) fingerprint(ctx context.Context, path, addr string) string {
	out, err := p.run(ctx, path, "-t", addr, "shell", "bm get --udid")
	if err != nil {
		return ""
	}
	for _, s := range strings.Fields(string(out)) {
		raw, err := hex.DecodeString(s)
		if err == nil && len(raw) == 32 {
			sum := sha256.Sum256(raw)
			return hex.EncodeToString(sum[:])
		}
	}
	return ""
}

func addUnique(a []string, s string) []string {
	if !slices.Contains(a, s) {
		return append(a, s)
	}
	return a
}

func (p *Provider) enroll(ctx context.Context, path, addr string) (string, error) {
	r := p.wifi
	if r == nil {
		return addr, nil
	}
	r.Lock()
	defer r.Unlock()
	fp := p.fingerprint(ctx, path, addr)
	if fp == "" {
		if _, exists := r.phones[addr]; exists {
			return "", driver.ErrOffline
		}
		return addr, nil // Older phones can still connect manually.
	}
	id := addr
	for key, ph := range r.phones {
		if ph.Fingerprint == fp {
			id = key
			break
		}
	}
	ph := r.phones[id]
	if ph.Fingerprint != "" && ph.Fingerprint != fp {
		return "", errors.New("another HarmonyOS phone uses this address")
	}
	ph.LastAddress = addr
	ph.Fingerprint = fp
	ph.Addresses = addUnique(ph.Addresses, addr)
	// Remember the phone's own network interfaces, including the hotspot interface.
	out, _ := p.run(ctx, path, "-t", addr, "shell", "ifconfig")
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 3 || !strings.HasPrefix(f[0], "wlan") {
			continue
		}
		mac, err := net.ParseMAC(f[len(f)-1])
		if err == nil {
			ph.MACs = addUnique(ph.MACs, mac.String())
		}
	}
	r.phones[id] = ph
	if err := r.save(); err != nil {
		return "", err
	}
	delete(r.forgotten, id)
	r.route[id] = addr
	return id, nil
}

type localNetwork struct {
	subnets   []netip.Prefix
	gateway   netip.Addr
	neighbors map[string][]netip.Addr
}

func readNetwork(ctx context.Context) localNetwork {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var n localNetwork
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if pr, err := netip.ParsePrefix(a.String()); err == nil && pr.Addr().Is4() && !pr.Addr().IsLoopback() {
			n.subnets = append(n.subnets, pr)
		}
	}
	out, _ := exec.CommandContext(ctx, "/sbin/route", "-n", "get", "default").Output()
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && f[0] == "gateway:" {
			n.gateway, _ = netip.ParseAddr(f[1])
		}
	}
	n.neighbors = networkNeighbors()
	return n
}

func (n localNetwork) candidates(ph wifiPhone) []string {
	var targets []string
	add := func(a netip.Addr, port uint16) {
		if !a.Is4() || !a.IsPrivate() || port == 0 {
			return
		}
		for _, s := range n.subnets {
			if s.Contains(a) && s.Addr() != a {
				targets = addUnique(targets, netip.AddrPortFrom(a, port).String())
				break
			}
		}
	}
	for _, s := range append([]string{ph.LastAddress}, ph.Addresses...) {
		ap, err := netip.ParseAddrPort(s)
		if err != nil {
			continue
		}
		add(ap.Addr(), ap.Port())
		for _, mac := range ph.MACs {
			for _, ip := range n.neighbors[mac] {
				add(ip, ap.Port())
			}
		}
		add(n.gateway, ap.Port())
	}
	return targets
}

func (r *wifiRoster) enabled() bool {
	r.Lock()
	defer r.Unlock()
	for id := range r.phones {
		if !r.paused[id] && !r.forgotten[id] {
			return true
		}
	}
	return false
}

// reconcile serializes discovery and manual enrollment. A new endpoint is
// exposed under the saved ID only after the handset fingerprint matches.
func (p *Provider) reconcile(ctx context.Context, path string, infos []driver.Info) []driver.Info {
	r := p.wifi
	r.Lock()
	defer r.Unlock()
	live := map[string]bool{}
	for _, i := range infos {
		if i.State == driver.StateOnline {
			live[i.ID] = true
		}
	}
	hidden := map[string]bool{}
	var rows []driver.Info
	var network *localNetwork
	for id, ph := range r.phones {
		for _, a := range ph.Addresses {
			hidden[a] = true
		}
		route := r.route[id]
		if !live[route] {
			delete(r.route, id)
			route = ""
		}
		if route == "" && !r.paused[id] && !r.forgotten[id] && !time.Now().Before(r.next[id]) {
			r.next[id] = time.Now().Add(15 * time.Second)
			if network == nil {
				n := r.network(ctx)
				network = &n
			}
			// An authorized HDC transport may appear before ARP learns the
			// new address, or after the handset changes its private MAC.
			var candidates []string
			for _, info := range infos {
				if info.State == driver.StateOnline && info.Connection == "wifi" {
					candidates = addUnique(candidates, info.ID)
				}
			}
			for _, a := range network.candidates(ph) {
				candidates = addUnique(candidates, a)
			}
			for _, addr := range candidates {
				if !live[addr] {
					d := net.Dialer{Timeout: 350 * time.Millisecond}
					c, err := d.DialContext(ctx, "tcp4", addr)
					if err != nil {
						continue
					}
					c.Close()
					if _, err = p.run(ctx, path, "tconn", addr); err != nil {
						continue
					}
				}
				fp := p.fingerprint(ctx, path, addr)
				if fp != ph.Fingerprint || fp == "" {
					if !live[addr] {
						p.run(ctx, path, "tconn", addr, "-remove")
					}
					continue
				}
				live[addr] = true
				r.route[id] = addr
				route = addr
				changed := ph.LastAddress != addr || !slices.Contains(ph.Addresses, addr)
				ph.LastAddress = addr
				ph.Addresses = addUnique(ph.Addresses, addr)
				ap, _ := netip.ParseAddrPort(addr)
				for mac, ips := range network.neighbors {
					if slices.Contains(ips, ap.Addr()) && !slices.Contains(ph.MACs, mac) {
						ph.MACs = append(ph.MACs, mac)
						changed = true
					}
				}
				if changed {
					r.phones[id] = ph
					_ = r.save()
				}
				break
			}
		}
		if r.forgotten[id] {
			continue
		}
		i := baseInfo(id, "wifi")
		i.WiFi.Endpoint = ph.LastAddress
		i.State = driver.StateOffline
		if route != "" {
			i.State = driver.StateOnline
			hidden[route] = true
		}
		rows = append(rows, i)
	}
	for _, i := range infos {
		if !hidden[i.ID] {
			rows = append(rows, i)
		}
	}
	return rows
}

func (p *Provider) endpoint(id string) (string, error) {
	if p.wifi != nil {
		r := p.wifi
		r.Lock()
		defer r.Unlock()
		if _, ok := r.phones[id]; ok {
			if addr := r.route[id]; addr != "" && !r.forgotten[id] {
				return addr, nil
			}
			return "", driver.ErrOffline
		}
	}
	return id, nil
}

func (p *Provider) Forget(id string) {
	if r := p.wifi; r != nil {
		r.Lock()
		defer r.Unlock()
		r.forgotten[id] = true
	}
}
func (p *Provider) Remember(id string) {
	if r := p.wifi; r != nil {
		r.Lock()
		defer r.Unlock()
		delete(r.forgotten, id)
	}
}
func (p *Provider) SetPaused(id string, on bool) {
	if r := p.wifi; r != nil {
		r.Lock()
		defer r.Unlock()
		r.paused[id] = on
	}
}
func (p *Provider) Disconnect(ctx context.Context, id string) error {
	r := p.wifi
	if r == nil {
		return nil
	}
	r.Lock()
	defer r.Unlock()
	addr := r.route[id]
	if _, ok := r.phones[id]; !ok {
		return nil
	}
	delete(r.phones, id)
	delete(r.route, id)
	delete(r.next, id)
	if err := r.save(); err != nil {
		return err
	}
	if addr == "" {
		return nil
	}
	path, err := p.find()
	if err != nil {
		return err
	}
	_, err = p.run(ctx, path, "tconn", addr, "-remove")
	return err
}
