package routes_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/routes"
)

func TestRoutesRegistration(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()

	os.Setenv("JWT_SECRET", "test-secret-routes")
	defer os.Unsetenv("JWT_SECRET")

	routes.Register(r, nil)

	// 1. Health endpoint
	req, _ := http.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 from /health, got %d", w.Code)
	}

	// 2. Login page
	req, _ = http.NewRequest(http.MethodGet, "/login", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 from /login, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Bidya Pathsala") {
		t.Errorf("expected login page to contain 'Bidya Pathsala'")
	}

	// 3. Dashboard page
	req, _ = http.NewRequest(http.MethodGet, "/dashboard", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 from /dashboard, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Dashboard") {
		t.Errorf("expected dashboard page to contain 'Dashboard'")
	}

	// 4. Forecast page
	req, _ = http.NewRequest(http.MethodGet, "/forecast", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 from /forecast, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Grade Forecaster") {
		t.Errorf("expected forecast page to contain 'Grade Forecaster'")
	}
}
