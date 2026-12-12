package httpapi

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

type ErrorResponse struct {
	Error   string         `json:"error"`
	Details map[string]any `json:"details,omitempty"`
}

func WriteError(c *gin.Context, status int, message string, details map[string]any) {
	c.AbortWithStatusJSON(status, ErrorResponse{
		Error:   message,
		Details: details,
	})
}

func WriteInternalError(c *gin.Context) {
	WriteError(c, http.StatusInternalServerError, "An internal error occurred", nil)
}
