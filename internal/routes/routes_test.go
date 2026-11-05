package routes_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/routes"
)

func TestRoutesRegistration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	os.Setenv("JWT_SECRET", "test-secret-routes")
	defer os.Unsetenv("JWT_SECRET")

	// Call Register without nil panic (db is nil in route skeleton test)
	routes.Register(r, nil)

	// Verify /health endpoint responds 200
	req, _ := http.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 from /health, got %d", w.Code)
	}
}
