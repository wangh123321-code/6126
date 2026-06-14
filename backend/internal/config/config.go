package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	ServicePort     string
	DBHosts         []string
	DBUser          string
	DBPassword      string
	RedisAddrs      []string
	RedisPassword   string
	RocketMQNamesrv string
	JWTSecret       string
	RateLimitQPS    int
	ServiceURLs     map[string]string
}

var AppConfig *Config

func LoadConfig() {
	AppConfig = &Config{
		ServicePort:     getEnv("SERVICE_PORT", "8080"),
		DBHosts:         getEnvArray("DB_HOSTS", []string{}),
		DBUser:          getEnv("DB_USER", "root"),
		DBPassword:      getEnv("DB_PASSWORD", "root123"),
		RedisAddrs:      getEnvArray("REDIS_ADDRS", []string{}),
		RedisPassword:   getEnv("REDIS_PASSWORD", ""),
		RocketMQNamesrv: getEnv("ROCKETMQ_NAMESRV", "localhost:9876"),
		JWTSecret:       getEnv("JWT_SECRET", "swimming-championship-secret-key-2024"),
		RateLimitQPS:    getEnvInt("RATE_LIMIT_QPS", 10000),
		ServiceURLs: map[string]string{
			"user":         getEnv("USER_SERVICE_URL", "http://localhost:8001"),
			"registration": getEnv("REGISTRATION_SERVICE_URL", "http://localhost:8002"),
			"payment":      getEnv("PAYMENT_SERVICE_URL", "http://localhost:8003"),
			"scheduling":   getEnv("SCHEDULING_SERVICE_URL", "http://localhost:8004"),
			"result":       getEnv("RESULT_SERVICE_URL", "http://localhost:8005"),
		},
	}
}

func getEnv(key, defaultValue string) string {
	if value, exists := os.LookupEnv(key); exists {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value, exists := os.LookupEnv(key); exists {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}

func getEnvArray(key string, defaultValue []string) []string {
	if value, exists := os.LookupEnv(key); exists && value != "" {
		return strings.Split(value, ",")
	}
	return defaultValue
}

func GetShardIndex(orgID int64) int {
	return int(orgID % 4)
}

func GetShardDBName(shardIndex int) string {
	return "swimming_shard_" + fmt.Sprintf("%d", shardIndex)
}
