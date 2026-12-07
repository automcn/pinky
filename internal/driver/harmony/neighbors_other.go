//go:build !darwin

package harmony

import "net/netip"

func networkNeighbors() map[string][]netip.Addr { return nil }
