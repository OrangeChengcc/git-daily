package auth

import (
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"
)

func (h *Handler) allowLogin(w http.ResponseWriter, r *http.Request, bucket string) bool {
	retry, err := h.service.AllowLogin(r.Context(), bucket, h.loginIdentity(r))
	if err != nil {
		w.Header().Set("Retry-After", "5")
		h.writeError(w, http.StatusServiceUnavailable, "登录服务暂时不可用，请稍后重试")
		return false
	}
	if retry > 0 {
		seconds := max(1, int((retry+time.Second-1)/time.Second))
		w.Header().Set("Retry-After", strconv.Itoa(seconds))
		h.writeError(w, http.StatusTooManyRequests, "登录请求过于频繁，请稍后重试")
		return false
	}
	return true
}

func (h *Handler) loginIdentity(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer, err := netip.ParseAddr(host)
	if err != nil {
		return "unknown"
	}
	peer = peer.Unmap().WithZone("")
	if !h.trustedProxy(peer) {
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
		if !h.trustedProxy(peer) {
			break
		}
	}
	return rateLimitIP(peer)
}

func (h *Handler) trustedProxy(addr netip.Addr) bool {
	for _, prefix := range h.options.TrustedProxies {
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
