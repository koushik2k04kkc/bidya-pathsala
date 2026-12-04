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

	// 5. Seating page
	req, _ = http.NewRequest(http.MethodGet, "/seating", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 from /seating, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Exam Seating Plan Generator") {
		t.Errorf("expected seating page to contain 'Exam Seating Plan Generator'")
	}

	// 6. Seating Halls page
	req, _ = http.NewRequest(http.MethodGet, "/seating/halls", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 from /seating/halls, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Exam Hall Management") {
		t.Errorf("expected seating halls page to contain 'Exam Hall Management'")
	}

	// 7. Alerts page
	req, _ = http.NewRequest(http.MethodGet, "/alerts", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 from /alerts, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Parent Alert Engine") {
		t.Errorf("expected alerts page to contain 'Parent Alert Engine'")
	}

	// 8. Transcripts page
	req, _ = http.NewRequest(http.MethodGet, "/transcripts", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 from /transcripts, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Transcripts") {
		t.Errorf("expected transcripts page to contain 'Transcripts'")
	}

	// 9. Document Verification page
	req, _ = http.NewRequest(http.MethodGet, "/verify/VP-TR-2026-000001", nil)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 from /verify/VP-TR-2026-000001, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Verification") {
		t.Errorf("expected verify page to contain 'Verification'")
	}

	// 10. Students, Teachers, Calendar, Margin, Gate pages and custom SVG logo
	extraPages := []struct {
		path    string
		snippet string
	}{
		{"/students", "Student Directory"},
		{"/teachers", "Teacher Directory"},
		{"/calendar", "Unified Academic Calendar"},
		{"/margin", "Attendance Margin Calculator"},
		{"/gate", "Smart Gate Check-In"},
		{"/gate/cards", "Student ID Cards"},
		{"/static/img/logo.svg", "<svg"},
	}

	for _, ep := range extraPages {
		req, _ = http.NewRequest(http.MethodGet, ep.path, nil)
		w = httptest.NewRecorder()
		r.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Fatalf("expected 200 from %s, got %d", ep.path, w.Code)
		}
		if !strings.Contains(w.Body.String(), ep.snippet) {
			t.Errorf("expected %s to contain %q", ep.path, ep.snippet)
		}
	}
}
