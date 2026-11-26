package httpx

import (
	"net"
	"net/http"
	"net/netip"
	"strings"
)

func ClientIdentity(r *http.Request, proxies []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	peer = peer.Unmap().WithZone("")
	if !trustedProxy(peer, proxies) {
		return rateLimitIP(peer)
	}
	// Walk from the nearest proxy to the first untrusted hop. Never accept a
	// client-controlled leftmost value without validating the intervening hops.
	forwarded := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	hops := strings.Split(forwarded, ",")
	if len(forwarded) > 4096 || len(hops) > 32 {
		return rateLimitIP(peer)
	}
	addresses := make([]netip.Addr, len(hops))
	for i, hop := range hops {
		addr, err := netip.ParseAddr(strings.TrimSpace(hop))
		if err != nil || addr.Zone() != "" {
			return rateLimitIP(peer)
		}
		addresses[i] = addr.Unmap()
	}
	for i := len(addresses) - 1; i >= 0; i-- {
		peer = addresses[i]
		if !trustedProxy(peer, proxies) {
			break
		}
	}
	return rateLimitIP(peer)
}

func trustedProxy(addr netip.Addr, proxies []netip.Prefix) bool {
	for _, prefix := range proxies {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func rateLimitIP(addr netip.Addr) string {
	if addr.Is6() {
		// Group IPv6 privacy addresses from one network to prevent trivial rotation.
		return netip.PrefixFrom(addr, 64).Masked().String()
	}
	return addr.String()
}
