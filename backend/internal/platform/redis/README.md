# Redis

redis.go 配置 go-redis 连接与短超时。项目缓存策略位于 internal/contexts/catalog/projects/adapters/redis/cache.go，Redis 故障时项目服务回退 PostgreSQL。
