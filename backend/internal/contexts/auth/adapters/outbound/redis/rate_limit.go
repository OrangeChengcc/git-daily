package redis

import (
	"context"
	"fmt"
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
	keys := []string{prefix + "global", prefix + "ip:" + Digest(identity)}
	retryMS, err := loginLimitScript.Run(ctx, s.client, keys, global, perIP, time.Minute.Milliseconds()).Int64()
	return time.Duration(retryMS) * time.Millisecond, err
}
