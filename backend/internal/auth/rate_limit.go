package auth

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// Both counters are checked and incremented atomically. Rejections neither
// extend the window nor create new identity keys after the global cap is hit.
var loginLimitScript = redis.NewScript(`
local retry = 0
for i = 1, 2 do
  local count = tonumber(redis.call('GET', KEYS[i]) or '0')
  if count >= tonumber(ARGV[i]) then
    local ttl = redis.call('PTTL', KEYS[i])
    if ttl < 0 then
      redis.call('PEXPIRE', KEYS[i], ARGV[3])
      ttl = tonumber(ARGV[3])
    end
    retry = math.max(retry, math.max(1, ttl))
  end
end
if retry > 0 then return retry end
for i = 1, 2 do
  local count = redis.call('INCR', KEYS[i])
  if count == 1 then redis.call('PEXPIRE', KEYS[i], ARGV[3]) end
end
return 0
`)

func (s *RedisStore) AllowLogin(ctx context.Context, bucket, identity string) (time.Duration, error) {
	var perIP, global int
	switch bucket {
	case "start":
		perIP, global = 10, 100
	case "callback":
		perIP, global = 30, 300
	default:
		return 0, fmt.Errorf("unknown login rate limit bucket")
	}
	// A shared hash tag keeps the two keys in one slot on Redis Cluster.
	prefix := s.prefix + "limit:{login-" + bucket + "}:"
	keys := []string{prefix + "global", prefix + "ip:" + digest(identity)}
	retryMS, err := loginLimitScript.Run(ctx, s.client, keys, global, perIP, time.Minute.Milliseconds()).Int64()
	return time.Duration(retryMS) * time.Millisecond, err
}

func (h *Handler) allowLogin(w http.ResponseWriter, r *http.Request, bucket string) bool {
	retry, err := h.store.AllowLogin(r.Context(), bucket, h.loginIdentity(r))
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
