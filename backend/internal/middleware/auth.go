package middleware

import (
	"net/http"
	"strings"
	"swimming-championship/internal/config"
	"swimming-championship/internal/response"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

type UserClaims struct {
	UserID   int64  `json:"user_id"`
	Username string `json:"username"`
	OrgID    int64  `json:"org_id"`
	Role     int    `json:"role"`
	jwt.RegisteredClaims
}

func JWTAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		tokenStr := c.GetHeader("Authorization")
		if tokenStr == "" {
			response.Unauthorized(c)
			c.Abort()
			return
		}

		parts := strings.SplitN(tokenStr, " ", 2)
		if !(len(parts) == 2 && parts[0] == "Bearer") {
			response.Unauthorized(c)
			c.Abort()
			return
		}

		claims := &UserClaims{}
		token, err := jwt.ParseWithClaims(parts[1], claims, func(token *jwt.Token) (interface{}, error) {
			return []byte(config.AppConfig.JWTSecret), nil
		})

		if err != nil || !token.Valid {
			response.Unauthorized(c)
			c.Abort()
			return
		}

		c.Set("user_id", claims.UserID)
		c.Set("username", claims.Username)
		c.Set("org_id", claims.OrgID)
		c.Set("role", claims.Role)

		c.Next()
	}
}

func GenerateToken(userID int64, username string, orgID int64, role int) (string, error) {
	claims := UserClaims{
		UserID:   userID,
		Username: username,
		OrgID:    orgID,
		Role:     role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Issuer:    "swimming-championship",
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(config.AppConfig.JWTSecret))
}

func GetUserID(c *gin.Context) int64 {
	if v, exists := c.Get("user_id"); exists {
		return v.(int64)
	}
	return 0
}

func GetOrgID(c *gin.Context) int64 {
	if v, exists := c.Get("org_id"); exists {
		return v.(int64)
	}
	return 0
}

func GetRole(c *gin.Context) int {
	if v, exists := c.Get("role"); exists {
		return v.(int)
	}
	return 0
}

func GetUsername(c *gin.Context) string {
	if v, exists := c.Get("username"); exists {
		return v.(string)
	}
	return ""
}

func RoleAuth(roles ...int) gin.HandlerFunc {
	return func(c *gin.Context) {
		role := GetRole(c)
		hasRole := false
		for _, r := range roles {
			if role == r {
				hasRole = true
				break
			}
		}
		if !hasRole {
			response.Forbidden(c)
			c.Abort()
			return
		}
		c.Next()
	}
}

func CORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		c.Writer.Header().Set("Access-Control-Max-Age", "86400")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}
