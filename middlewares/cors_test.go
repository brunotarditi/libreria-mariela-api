package middlewares

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestCORSMiddlewareSetsPreflightMaxAgeForAllowedOrigin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	router.Use(CORSMiddleware([]string{"https://store.example"}))
	router.OPTIONS("/api", func(ctx *gin.Context) { ctx.Status(http.StatusNoContent) })

	request := httptest.NewRequest(http.MethodOptions, "/api", nil)
	request.Header.Set("Origin", "https://store.example")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Header().Get("Access-Control-Max-Age") != "86400" {
		t.Fatalf("expected 86400 max age, got %q", response.Header().Get("Access-Control-Max-Age"))
	}
}
