package harmony

import (
	"golang.org/x/net/route"
	"net"
	"net/netip"
	"syscall"
)

// Read the kernel's IPv4 neighbor routes without parsing localized arp output.
func networkNeighbors() map[string][]netip.Addr {
	const kind = route.RIBType(syscall.NET_RT_FLAGS)
	data, err := route.FetchRIB(syscall.AF_INET, kind, syscall.RTF_LLINFO)
	if err != nil {
		return nil
	}
	messages, err := route.ParseRIB(kind, data)
	if err != nil {
		return nil
	}
	peers := map[string][]netip.Addr{}
	for _, message := range messages {
		r, ok := message.(*route.RouteMessage)
		if !ok || len(r.Addrs) <= syscall.RTAX_GATEWAY {
			continue
		}
		ip, ok := r.Addrs[syscall.RTAX_DST].(*route.Inet4Addr)
		link, valid := r.Addrs[syscall.RTAX_GATEWAY].(*route.LinkAddr)
		if !ok || !valid || len(link.Addr) != 6 {
			continue
		}
		mac := net.HardwareAddr(link.Addr).String()
		peers[mac] = append(peers[mac], netip.AddrFrom4(ip.IP))
	}
	return peers
}
