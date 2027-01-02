package middlewares

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/brunotarditi/peak-auth/sdk/go"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
)

func setupTestRouterWithRoles(roles []string) *gin.Engine {
	r := gin.New()
	r.Use(func(c *gin.Context) {
		if roles != nil {
			claims := &peakauth.Claims{
				Username: "user@libreria.com",
				AppID:    "libreria-mariela",
				Roles:    roles,
				RegisteredClaims: jwt.RegisteredClaims{
					Subject: "42",
				},
			}
			c.Set("claims", claims)
		}
		c.Next()
	})
	r.Use(RoleMiddleware())

	r.GET("/api/v1/products", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.POST("/api/v1/products", func(c *gin.Context) { c.Status(http.StatusCreated) })
	r.DELETE("/api/v1/products/:id", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.DELETE("/api/v1/notifications/:id", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.DELETE("/api/v1/budgets/:id", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.GET("/api/v1/settings", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.PUT("/api/v1/settings", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.POST("/api/v1/products/ai-parse", func(c *gin.Context) { c.Status(http.StatusOK) })
	r.POST("/api/v1/products/ai-commit", func(c *gin.Context) { c.Status(http.StatusOK) })

	return r
}

func TestRoleMiddleware_OwnerAccess(t *testing.T) {
	r := setupTestRouterWithRoles([]string{"OWNER"})

	// OWNER can access GET, POST, DELETE
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/products", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for OWNER GET, got %d", w.Code)
	}

	req, _ = http.NewRequest(http.MethodDelete, "/api/v1/products/1", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for OWNER DELETE, got %d", w.Code)
	}
}

func TestRoleMiddleware_AdminAccess(t *testing.T) {
	r := setupTestRouterWithRoles([]string{"ADMIN"})

	// ADMIN can access DELETE
	req, _ := http.NewRequest(http.MethodDelete, "/api/v1/products/1", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for ADMIN DELETE, got %d", w.Code)
	}
}

func TestRoleMiddleware_UserAccess(t *testing.T) {
	r := setupTestRouterWithRoles([]string{"USER"})

	// USER can access GET
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/products", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for USER GET, got %d", w.Code)
	}

	// USER can access POST
	req, _ = http.NewRequest(http.MethodPost, "/api/v1/products", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Errorf("expected 201 for USER POST, got %d", w.Code)
	}

	// USER can delete own notification
	req, _ = http.NewRequest(http.MethodDelete, "/api/v1/notifications/1", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for USER DELETE notification, got %d", w.Code)
	}

	// USER can delete budget
	req, _ = http.NewRequest(http.MethodDelete, "/api/v1/budgets/1", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for USER DELETE budget, got %d", w.Code)
	}

	// USER cannot delete a product (requires ADMIN or OWNER)
	req, _ = http.NewRequest(http.MethodDelete, "/api/v1/products/1", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403 Forbidden for USER DELETE product, got %d", w.Code)
	}
}

func TestRoleMiddleware_UnauthorizedWithoutClaims(t *testing.T) {
	r := setupTestRouterWithRoles(nil)

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/products", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for missing claims, got %d", w.Code)
	}
}

func TestRoleMiddleware_SettingsAccess(t *testing.T) {
	gin.SetMode(gin.TestMode)

	getRouter := setupTestRouterWithRoles([]string{})
	getResponse := httptest.NewRecorder()
	getRouter.ServeHTTP(getResponse, httptest.NewRequest(http.MethodGet, "/api/v1/settings", nil))
	if getResponse.Code != http.StatusOK {
		t.Fatalf("expected authenticated user to read settings, got %d", getResponse.Code)
	}

	userRouter := setupTestRouterWithRoles([]string{"USER"})
	putResponse := httptest.NewRecorder()
	userRouter.ServeHTTP(putResponse, httptest.NewRequest(http.MethodPut, "/api/v1/settings", nil))
	if putResponse.Code != http.StatusForbidden {
		t.Fatalf("expected USER to be forbidden from updating settings, got %d", putResponse.Code)
	}

	for _, role := range []string{"ADMIN", "OWNER"} {
		router := setupTestRouterWithRoles([]string{role})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodPut, "/api/v1/settings", nil))
		if response.Code != http.StatusOK {
			t.Errorf("expected %s to update settings, got %d", role, response.Code)
		}
	}
}

func TestRoleMiddleware_AIProductImportRequiresAdminOrOwner(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, role := range []string{"ADMIN", "OWNER"} {
		router := setupTestRouterWithRoles([]string{role})
		for _, path := range []string{"/api/v1/products/ai-parse", "/api/v1/products/ai-commit"} {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path, nil))
			if response.Code != http.StatusOK {
				t.Errorf("%s should access %s, got %d", role, path, response.Code)
			}
		}
	}
	for _, role := range []string{"USER", "WRITE", "READ"} {
		router := setupTestRouterWithRoles([]string{role})
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/products/ai-parse", nil))
		if response.Code != http.StatusForbidden {
			t.Errorf("%s should not access AI import, got %d", role, response.Code)
		}
	}
}
