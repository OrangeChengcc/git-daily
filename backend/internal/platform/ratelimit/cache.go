// Package ratelimit implements shared, bounded fixed-window quotas in Redis.
package ratelimit

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type Limiter struct {
	client redis.Scripter
	prefix string
}

func New(client redis.Scripter) *Limiter {
	return &Limiter{client: client, prefix: "gitdaily:limits:v1:"}
}

// Check global first: attackers cannot allocate new identity keys after exhaustion.
// Redis TIME makes quotas consistent across application instances and clock skew.
var take = redis.NewScript(`
local now=tonumber(redis.call('TIME')[1])
local window=tonumber(ARGV[1])
local slot=math.floor(now/window)
local ttl=window-now%window
local global=KEYS[1]..':'..slot
local identity=KEYS[2]..':'..slot
if tonumber(redis.call('GET',global) or '0')>=tonumber(ARGV[2]) then return ttl end
if tonumber(redis.call('GET',identity) or '0')>=tonumber(ARGV[3]) then return ttl end
redis.call('INCR',global); redis.call('EXPIRE',global,ttl+1)
redis.call('INCR',identity); redis.call('EXPIRE',identity,ttl+1)
return 0
`)

func (l *Limiter) Allow(ctx context.Context, bucket, identity string, perIdentity, global int, window time.Duration) (time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()
	key := l.prefix + bucket
	seconds, err := take.Run(ctx, l.client, []string{key + ":global", fmt.Sprintf("%s:ip:%x", key, sha256.Sum256([]byte(identity)))}, int64(window/time.Second), global, perIdentity).Int64()
	return time.Duration(seconds) * time.Second, err
}

// AllowEmbedding charges only cache misses. Exhaustion degrades to keyword search.
func (l *Limiter) AllowEmbedding(ctx context.Context) (bool, error) {
	retry, err := l.Allow(ctx, "query-embedding-day", "shared", 1000, 1000, 24*time.Hour)
	return retry == 0 && err == nil, err
}
