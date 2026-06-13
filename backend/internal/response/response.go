package response

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type Response struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

type PageData struct {
	List     interface{} `json:"list"`
	Total    int64       `json:"total"`
	Page     int         `json:"page"`
	PageSize int         `json:"page_size"`
}

func Success(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, Response{
		Code:    0,
		Message: "success",
		Data:    data,
	})
}

func Error(c *gin.Context, code int, message string) {
	c.JSON(http.StatusOK, Response{
		Code:    code,
		Message: message,
	})
}

func ErrorWithStatus(c *gin.Context, httpStatus, code int, message string) {
	c.JSON(httpStatus, Response{
		Code:    code,
		Message: message,
	})
}

func Page(c *gin.Context, list interface{}, total int64, page, pageSize int) {
	c.JSON(http.StatusOK, Response{
		Code:    0,
		Message: "success",
		Data: PageData{
			List:     list,
			Total:    total,
			Page:     page,
			PageSize: pageSize,
		},
	})
}

const (
	CodeSuccess         = 0
	CodeParamError      = 400
	CodeUnauthorized    = 401
	CodeForbidden       = 403
	CodeNotFound        = 404
	CodeServerError     = 500
	CodeRateLimit       = 1001
	CodeBusinessError   = 2001
	CodePaymentError    = 3001
	CodeDuplicateError  = 4001
)

func ParamError(c *gin.Context, msg string) {
	Error(c, CodeParamError, msg)
}

func Unauthorized(c *gin.Context) {
	ErrorWithStatus(c, http.StatusUnauthorized, CodeUnauthorized, "未授权")
}

func Forbidden(c *gin.Context) {
	ErrorWithStatus(c, http.StatusForbidden, CodeForbidden, "无权限")
}

func ServerError(c *gin.Context, msg string) {
	ErrorWithStatus(c, http.StatusInternalServerError, CodeServerError, msg)
}

func Busy(c *gin.Context) {
	Error(c, CodeRateLimit, "系统繁忙请稍后")
}

func BusinessError(c *gin.Context, msg string) {
	Error(c, CodeBusinessError, msg)
}
