package server

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestNewRouterReturnsJSONForMissingRouteAndPanic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	router := NewRouter(logger, nil)
	router.GET("/panic", func(*gin.Context) {
		panic("internal detail")
	})

	tests := []struct {
		name     string
		path     string
		method   string
		status   int
		wantBody string
	}{
		{
			name:     "missing route",
			path:     "/not-registered",
			method:   http.MethodGet,
			status:   http.StatusNotFound,
			wantBody: `{"error":"Not Found"}`,
		},
		{
			name:     "panic",
			path:     "/panic",
			method:   http.MethodGet,
			status:   http.StatusInternalServerError,
			wantBody: `{"error":"An internal error occurred"}`,
		},
		{
			name:     "method not allowed",
			path:     "/api/ping",
			method:   http.MethodPost,
			status:   http.StatusMethodNotAllowed,
			wantBody: `{"error":"Method Not Allowed"}`,
		},
		{
			name:     "calculate no longer accepts GET",
			path:     "/api/calculate",
			method:   http.MethodGet,
			status:   http.StatusMethodNotAllowed,
			wantBody: `{"error":"Method Not Allowed"}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))

			if response.Code != test.status {
				t.Fatalf("status = %d, want %d", response.Code, test.status)
			}
			if body := strings.TrimSpace(response.Body.String()); body != test.wantBody {
				t.Fatalf("body = %q, want %q", body, test.wantBody)
			}
		})
	}
}
