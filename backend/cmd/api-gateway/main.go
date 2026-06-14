package main

import (
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"

	"swimming-championship/internal/config"
	"swimming-championship/internal/middleware"
	"swimming-championship/internal/redis"
	"swimming-championship/internal/response"

	"github.com/gin-gonic/gin"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	httpRequestsTotal = prometheus.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests",
		},
		[]string{"path", "method", "status"},
	)

	httpRequestDuration = prometheus.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request duration in seconds",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"path", "method"},
	)
)

func init() {
	prometheus.MustRegister(httpRequestsTotal)
	prometheus.MustRegister(httpRequestDuration)
}

func main() {
	config.LoadConfig()
	redis.InitRedis()
	middleware.InitRateLimiter()
	middleware.InitCircuitBreakers()
	defer redis.CloseRedis()

	r := gin.Default()

	r.Use(middleware.CORSMiddleware())
	r.Use(middleware.RateLimitMiddleware())
	r.Use(prometheusMiddleware())

	r.GET("/health", healthCheck)
	r.GET("/metrics", gin.WrapH(promhttp.Handler()))

	api := r.Group("/api")
	{
		api.Any("/user/*path", proxyHandler("user"))
		api.Any("/registration/*path", proxyHandler("registration"))
		api.Any("/payment/*path", proxyHandler("payment"))
		api.Any("/scheduling/*path", proxyHandler("scheduling"))
		api.Any("/result/*path", proxyHandler("result"))
	}

	log.Printf("API Gateway starting on port %s", config.AppConfig.ServicePort)
	r.Run(":" + config.AppConfig.ServicePort)
}

func healthCheck(c *gin.Context) {
	response.Success(c, gin.H{
		"status": "ok",
		"service": "api-gateway",
	})
}

func prometheusMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		timer := prometheus.NewTimer(httpRequestDuration.WithLabelValues(c.FullPath(), c.Request.Method))
		defer timer.ObserveDuration()

		c.Next()

		status := c.Writer.Status()
		httpRequestsTotal.WithLabelValues(c.FullPath(), c.Request.Method, fmt.Sprintf("%d", status)).Inc()
	}
}

func proxyHandler(service string) gin.HandlerFunc {
	return func(c *gin.Context) {
		cb := middleware.GetCircuitBreaker(service)
		if !cb.Allow() {
			response.Busy(c)
			return
		}

		serviceURL, ok := config.AppConfig.ServiceURLs[service]
		if !ok {
			response.ServerError(c, "Service not found")
			cb.Failure()
			return
		}

		target, err := url.Parse(serviceURL)
		if err != nil {
			response.ServerError(c, "Invalid service URL")
			cb.Failure()
			return
		}

		proxy := httputil.NewSingleHostReverseProxy(target)
		proxy.Director = func(req *http.Request) {
			req.URL.Scheme = target.Scheme
			req.URL.Host = target.Host
			req.URL.Path = c.Param("path")
			req.Header = c.Request.Header.Clone()
			if c.Request.Body != nil {
				bodyBytes, _ := io.ReadAll(c.Request.Body)
				req.Body = io.NopCloser(bytes.NewBuffer(bodyBytes))
				req.ContentLength = int64(len(bodyBytes))
			}
		}

		proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("Proxy error for service %s: %v", service, err)
			cb.Failure()
			response.Busy(c)
		}

		proxy.ModifyResponse = func(resp *http.Response) error {
			if resp.StatusCode < 500 {
				cb.Success()
			} else {
				cb.Failure()
			}
			return nil
		}

		proxy.ServeHTTP(c.Writer, c.Request)
		c.Abort()
	}
}
