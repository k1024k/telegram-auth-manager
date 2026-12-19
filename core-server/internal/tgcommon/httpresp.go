package tgcommon

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gotd/td/rpc"
	"github.com/gotd/td/tgerr"
)

// WriteRetryLimitError 把 rpc.RetryLimitReachedErr 转成统一的 JSON 响应。
func WriteRetryLimitError(c *gin.Context, err error) bool {
	var limitErr *rpc.RetryLimitReachedErr
	if !errors.As(err, &limitErr) || limitErr == nil {
		return false
	}
	c.JSON(http.StatusOK, gin.H{
		"status":  "error",
		"code":    http.StatusBadGateway,
		"type":    "retry_limit_reached",
		"retries": limitErr.Retries,
		"message": err.Error(),
	})
	return true
}

// WriteContextError 把 context deadline/canceled 错误转成稳定的 JSON 响应，
// 避免把原始 "context deadline exceeded" 透给调用方。
func WriteContextError(c *gin.Context, err error, sessionID string) bool {
	var (
		code    int
		kind    string
		message string
	)
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		code, kind, message = http.StatusGatewayTimeout, "timeout", "telegram request timeout"
	case errors.Is(err, context.Canceled):
		code, kind, message = http.StatusRequestTimeout, "canceled", "telegram request canceled"
	default:
		return false
	}
	response := gin.H{
		"status":  "error",
		"code":    code,
		"type":    kind,
		"message": message,
	}
	if sessionID != "" {
		response["session"] = sessionID
	}
	c.JSON(http.StatusOK, response)
	return true
}

// WriteTelegramRPCError 处理重试上限、context 超时与 tgerr.Error 三类错误，
// 写出统一响应；err 不属于这些类型时返回 false。
func WriteTelegramRPCError(c *gin.Context, err error, sessionID string) bool {
	if WriteRetryLimitError(c, err) {
		return true
	}
	if WriteContextError(c, err, sessionID) {
		return true
	}
	var rpcErr *tgerr.Error
	if !errors.As(err, &rpcErr) || rpcErr == nil {
		return false
	}

	status := rpcErr.Code
	if status < http.StatusBadRequest || status >= http.StatusInternalServerError {
		status = http.StatusBadGateway
	}
	message := rpcErr.Message
	if message == "" {
		message = rpcErr.Type
	}
	response := gin.H{
		"status":      "error",
		"code":        status,
		"rpc_code":    rpcErr.Code,
		"rpc_type":    rpcErr.Type,
		"rpc_message": rpcErr.Message,
		"message":     message,
	}
	if wait, ok := tgerr.AsFloodWait(err); ok {
		response["retry_after_seconds"] = int64(wait / time.Second)
	}
	if sessionID != "" {
		response["session"] = sessionID
	}
	c.JSON(http.StatusOK, response)
	return true
}
