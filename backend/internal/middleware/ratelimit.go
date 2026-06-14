package middleware

import (
	"fmt"
	"sync"
	"time"

	"swimming-championship/internal/config"
	"swimming-championship/internal/redis"
	"swimming-championship/internal/response"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

type RateLimiter struct {
	limiters map[string]*rate.Limiter
	mu       sync.Mutex
	rate     rate.Limit
	burst    int
}

var globalLimiter *RateLimiter

func InitRateLimiter() {
	globalLimiter = &RateLimiter{
		limiters: make(map[string]*rate.Limiter),
		rate:     rate.Limit(config.AppConfig.RateLimitQPS),
		burst:    config.AppConfig.RateLimitQPS * 2,
	}
}

func (rl *RateLimiter) getLimiter(key string) *rate.Limiter {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	limiter, exists := rl.limiters[key]
	if !exists {
		limiter = rate.NewLimiter(rl.rate, rl.burst)
		rl.limiters[key] = limiter
	}
	return limiter
}

func RateLimitMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		key := c.ClientIP() + ":" + c.FullPath()
		limiter := globalLimiter.getLimiter(key)

		if !limiter.Allow() {
			response.Busy(c)
			c.Abort()
			return
		}

		c.Next()
	}
}

func RedisRateLimit(key string, limit int, window time.Duration) (bool, error) {
	now := time.Now().Unix()
	windowKey := key + ":" + fmt.Sprintf("%d", now/int64(window.Seconds()))

	count, err := redis.Incr(windowKey)
	if err != nil {
		return true, nil
	}

	if count == 1 {
		redis.Expire(windowKey, window)
	}

	if count > int64(limit) {
		return false, nil
	}

	return true, nil
}

type CircuitBreaker struct {
	failureCount    int
	failureThreshold int
	timeout         time.Duration
	lastFailureTime time.Time
	state           int
	mu              sync.Mutex
}

const (
	StateClosed   = 0
	StateOpen     = 1
	StateHalfOpen = 2
)

func NewCircuitBreaker(threshold int, timeout time.Duration) *CircuitBreaker {
	return &CircuitBreaker{
		failureThreshold: threshold,
		timeout:          timeout,
		state:            StateClosed,
	}
}

func (cb *CircuitBreaker) Allow() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	switch cb.state {
	case StateClosed:
		return true
	case StateOpen:
		if time.Since(cb.lastFailureTime) > cb.timeout {
			cb.state = StateHalfOpen
			return true
		}
		return false
	case StateHalfOpen:
		return true
	default:
		return true
	}
}

func (cb *CircuitBreaker) Success() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.failureCount = 0
	cb.state = StateClosed
}

func (cb *CircuitBreaker) Failure() {
	cb.mu.Lock()
	defer cb.mu.Unlock()

	cb.failureCount++
	cb.lastFailureTime = time.Now()

	if cb.state == StateHalfOpen || cb.failureCount >= cb.failureThreshold {
		cb.state = StateOpen
	}
}

var serviceCircuitBreakers map[string]*CircuitBreaker

func InitCircuitBreakers() {
	serviceCircuitBreakers = map[string]*CircuitBreaker{
		"user":         NewCircuitBreaker(20, 30*time.Second),
		"registration": NewCircuitBreaker(20, 30*time.Second),
		"payment":      NewCircuitBreaker(20, 30*time.Second),
		"scheduling":   NewCircuitBreaker(20, 30*time.Second),
		"result":       NewCircuitBreaker(20, 30*time.Second),
	}
}

func GetCircuitBreaker(service string) *CircuitBreaker {
	if cb, ok := serviceCircuitBreakers[service]; ok {
		return cb
	}
	return NewCircuitBreaker(20, 30*time.Second)
}
