package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/utils"
)

func setupTestRouter(secret string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	auth := r.Group("/protected")
	auth.Use(AuthRequired(secret))
	{
		auth.GET("/user-only", func(c *gin.Context) {
			userID, _ := c.Get("user_id")
			c.JSON(http.StatusOK, gin.H{"user_id": userID})
		})

		auth.GET("/admin-only", RequireRole(models.RoleAdmin), func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"status": "admin access granted"})
		})
	}

	return r
}

func TestAuthRequiredMiddleware(t *testing.T) {
	secret := "secret-test-key-for-middleware"
	r := setupTestRouter(secret)

	// 1. Missing header
	req, _ := http.NewRequest(http.MethodGet, "/protected/user-only", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for missing auth header, got %d", w.Code)
	}

	// 2. Malformed header
	req, _ = http.NewRequest(http.MethodGet, "/protected/user-only", nil)
	req.Header.Set("Authorization", "InvalidFormat123")
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("expected 401 for malformed header, got %d", w.Code)
	}

	// 3. Valid token
	token, _ := utils.GenerateToken(10, models.RoleStudent, secret, 1)
	req, _ = http.NewRequest(http.MethodGet, "/protected/user-only", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for valid token, got %d", w.Code)
	}
}

func TestRequireRoleMiddleware(t *testing.T) {
	secret := "secret-test-key-for-middleware"
	r := setupTestRouter(secret)

	// Student tries to access admin-only
	studentToken, _ := utils.GenerateToken(20, models.RoleStudent, secret, 1)
	req, _ := http.NewRequest(http.MethodGet, "/protected/admin-only", nil)
	req.Header.Set("Authorization", "Bearer "+studentToken)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Errorf("expected 403 for student accessing admin route, got %d", w.Code)
	}

	// Admin accesses admin-only
	adminToken, _ := utils.GenerateToken(1, models.RoleAdmin, secret, 1)
	req, _ = http.NewRequest(http.MethodGet, "/protected/admin-only", nil)
	req.Header.Set("Authorization", "Bearer "+adminToken)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Errorf("expected 200 for admin accessing admin route, got %d", w.Code)
	}
}
