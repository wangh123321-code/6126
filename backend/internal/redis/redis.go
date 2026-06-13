package redis

import (
	"context"
	"log"
	"swimming-championship/internal/config"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
)

var (
	clusterClient *redis.ClusterClient
	redisOnce     sync.Once
	ctx           = context.Background()
)

func InitRedis() {
	redisOnce.Do(func() {
		if len(config.AppConfig.RedisAddrs) == 0 {
			log.Println("Warning: No Redis addresses configured")
			return
		}

		clusterClient = redis.NewClusterClient(&redis.ClusterOptions{
			Addrs:    config.AppConfig.RedisAddrs,
			Password: config.AppConfig.RedisPassword,
			PoolSize: 100,
		})

		err := clusterClient.Ping(ctx).Err()
		if err != nil {
			log.Printf("Warning: Failed to connect to Redis cluster: %v", err)
			return
		}

		log.Println("Redis cluster connected successfully")
	})
}

func GetClient() *redis.ClusterClient {
	return clusterClient
}

func Set(key string, value interface{}, expiration time.Duration) error {
	if clusterClient == nil {
		return nil
	}
	return clusterClient.Set(ctx, key, value, expiration).Err()
}

func Get(key string) (string, error) {
	if clusterClient == nil {
		return "", nil
	}
	return clusterClient.Get(ctx, key).Result()
}

func Del(key string) error {
	if clusterClient == nil {
		return nil
	}
	return clusterClient.Del(ctx, key).Err()
}

func Exists(key string) (bool, error) {
	if clusterClient == nil {
		return false, nil
	}
	n, err := clusterClient.Exists(ctx, key).Result()
	return n > 0, err
}

func SetNX(key string, value interface{}, expiration time.Duration) (bool, error) {
	if clusterClient == nil {
		return false, nil
	}
	return clusterClient.SetNX(ctx, key, value, expiration).Result()
}

func Incr(key string) (int64, error) {
	if clusterClient == nil {
		return 0, nil
	}
	return clusterClient.Incr(ctx, key).Result()
}

func Decr(key string) (int64, error) {
	if clusterClient == nil {
		return 0, nil
	}
	return clusterClient.Decr(ctx, key).Result()
}

func HSet(key, field string, value interface{}) error {
	if clusterClient == nil {
		return nil
	}
	return clusterClient.HSet(ctx, key, field, value).Err()
}

func HGet(key, field string) (string, error) {
	if clusterClient == nil {
		return "", nil
	}
	return clusterClient.HGet(ctx, key, field).Result()
}

func HGetAll(key string) (map[string]string, error) {
	if clusterClient == nil {
		return nil, nil
	}
	return clusterClient.HGetAll(ctx, key).Result()
}

func ZAdd(key string, score float64, member string) error {
	if clusterClient == nil {
		return nil
	}
	return clusterClient.ZAdd(ctx, key, &redis.Z{Score: score, Member: member}).Err()
}

func ZRevRange(key string, start, stop int64) ([]string, error) {
	if clusterClient == nil {
		return nil, nil
	}
	return clusterClient.ZRevRange(ctx, key, start, stop).Result()
}

func LPush(key string, values ...interface{}) error {
	if clusterClient == nil {
		return nil
	}
	return clusterClient.LPush(ctx, key, values...).Err()
}

func RPop(key string) (string, error) {
	if clusterClient == nil {
		return "", nil
	}
	return clusterClient.RPop(ctx, key).Result()
}

func LLen(key string) (int64, error) {
	if clusterClient == nil {
		return 0, nil
	}
	return clusterClient.LLen(ctx, key).Result()
}

func Expire(key string, expiration time.Duration) error {
	if clusterClient == nil {
		return nil
	}
	return clusterClient.Expire(ctx, key, expiration).Err()
}

func CloseRedis() {
	if clusterClient != nil {
		clusterClient.Close()
	}
}
