package redis

import (
	"context"
	"encoding/json"
	application "gitdaily/api/internal/contexts/search/search/application"
	"time"

	"github.com/redis/go-redis/v9"
)

type Cache struct {
	client *redis.Client
	index  string
}

func NewCache(client *redis.Client) *Cache {
	return &Cache{client: client, index: "gitdaily:search:query:v2:index"}
}
func (c *Cache) Get(ctx context.Context, key string) ([]float32, bool) {
	if c.client == nil {
		return nil, false
	}
	ctx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	data, err := c.client.Get(ctx, key).Bytes()
	if err != nil {
		return nil, false
	}
	var v []float32
	if json.Unmarshal(data, &v) != nil || !application.ValidVector(v) {
		return nil, false
	}
	return v, true
}

func (c *Cache) Set(ctx context.Context, key string, v []float32) {
	if c.client == nil {
		return
	}
	data, err := json.Marshal(v)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 150*time.Millisecond)
	defer cancel()
	_ = boundedVectorSet.Run(ctx, c.client, []string{c.index, key}, data).Err()
}

// Keep at most 5,000 query vectors. Expired keys are removed from the index too.
var boundedVectorSet = redis.NewScript(`
local now=tonumber(redis.call('TIME')[1])
redis.call('ZREMRANGEBYSCORE',KEYS[1],'-inf',now-86400)
redis.call('SET',KEYS[2],ARGV[1],'EX',86400)
redis.call('ZADD',KEYS[1],now,KEYS[2])
local count=redis.call('ZCARD',KEYS[1])
if count>5000 then
 local old=redis.call('ZRANGE',KEYS[1],0,count-5001)
 for _,key in ipairs(old) do redis.call('DEL',key);redis.call('ZREM',KEYS[1],key) end
end
redis.call('EXPIRE',KEYS[1],86401)
return 1
`)
