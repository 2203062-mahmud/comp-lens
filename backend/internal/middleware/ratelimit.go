package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

type ipBucket struct {
	tokens     float64
	lastRefill time.Time
}

type RateLimiter struct {
	mu       sync.Mutex
	buckets  map[string]*ipBucket
	capacity float64
	ratePerS float64
}

func NewRateLimiter(requestsPerMinute int, burst int) *RateLimiter {
	return &RateLimiter{
		buckets:  make(map[string]*ipBucket),
		capacity: float64(burst),
		ratePerS: float64(requestsPerMinute) / 60.0,
	}
}

func (rl *RateLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		now := time.Now()

		rl.mu.Lock()
		b, ok := rl.buckets[ip]
		if !ok {
			b = &ipBucket{tokens: rl.capacity, lastRefill: now}
			rl.buckets[ip] = b
		}
		elapsed := now.Sub(b.lastRefill).Seconds()
		b.tokens = min(rl.capacity, b.tokens+(elapsed*rl.ratePerS))
		b.lastRefill = now

		if b.tokens < 1.0 {
			rl.mu.Unlock()
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": "rate limit exceeded, please retry shortly",
			})
			return
		}
		b.tokens -= 1.0
		rl.mu.Unlock()

		c.Next()
	}
}
