package routes

import (
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/config"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// Register registers all static files, HTML templates, public routes, and pre-wires feature route groups.
func Register(r *gin.Engine, db *gorm.DB) {
	cfg, err := config.Load()
	var jwtSecret string
	if err == nil && cfg != nil {
		jwtSecret = cfg.JWTSecret
	} else {
		jwtSecret = os.Getenv("JWT_SECRET")
	}

	// 1. Static files
	staticDirs := []string{"web/static", "../../web/static", "../web/static"}
	for _, dir := range staticDirs {
		if _, err := os.Stat(dir); err == nil {
			r.Static("/static", dir)
			break
		}
	}

	// 2. HTML Templates
	templatePatterns := []string{
		"web/templates/*.html",
		"../../web/templates/*.html",
		"../web/templates/*.html",
	}
	for _, pattern := range templatePatterns {
		if matches, err := filepath.Glob(pattern); err == nil && len(matches) > 0 {
			r.LoadHTMLFiles(matches...)
			break
		}
	}

	// 3. Public Web Pages
	r.GET("/", func(c *gin.Context) {
		c.Redirect(http.StatusFound, "/login")
	})

	r.GET("/login", func(c *gin.Context) {
		c.HTML(http.StatusOK, "login.html", gin.H{
			"title": "Login - Bidya Pathsala",
		})
	})

	r.GET("/dashboard", func(c *gin.Context) {
		c.HTML(http.StatusOK, "dashboard.html", gin.H{
			"title": "Dashboard - Bidya Pathsala",
		})
	})

	// 4. Public API / Health Endpoint
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"app":     "Bidya Pathsala",
			"version": "1.0.0",
		})
	})

	// 5. Public Auth Endpoint
	authService := services.NewAuthService(db, cfg)
	authHandler := handlers.NewAuthHandler(authService)
	r.POST("/api/auth/login", authHandler.Login)

	// 6. Protected Feature API Group (Pre-wired with AuthRequired)
	api := r.Group("/api")
	api.Use(middleware.AuthRequired(jwtSecret))

	// Feature Route Registrations
	RegisterAuthRoutes(api, db)
	RegisterStudentRoutes(api, db)
	RegisterTeacherRoutes(api, db)
	RegisterResultRoutes(api, db)
	RegisterDashboardRoutes(api, db)
	RegisterForecastRoutes(api, db)
	RegisterSeatingRoutes(api, db)
	RegisterTranscriptRoutes(api, db)
	RegisterAlertRoutes(api, db)
	RegisterGateRoutes(api, db)
	RegisterMarginRoutes(api, db)
	RegisterCalendarRoutes(api, db)
	RegisterProxyRoutes(api, db)
	RegisterProxyWebRoutes(r, db)
	RegisterClubRoutes(api, db)
	RegisterQuestionBankRoutes(api, db)
	RegisterQuestionBankWebRoutes(r, db)
	RegisterMeritRoutes(api, db)
	RegisterAnalyticsRoutes(api, db)
	RegisterPeerRoutes(api, db)
	RegisterVisitorRoutes(api, db)
	RegisterBackupRoutes(api, db)
	RegisterYearlyRoutes(api, db)
	RegisterFeeRoutes(api, db)
	RegisterFeePublicRoutes(r, db)
	RegisterEngageRoutes(api, db)
	RegisterFeedbackRoutes(api, db)
	RegisterChatbotRoutes(api, db)
	RegisterLibraryRoutes(r, db)
	RegisterCanteenRoutes(r, db)
	RegisterDoubtRoutes(r, db)
	RegisterStudyTrackerRoutes(r, db)
	RegisterNoticeRoutes(r, db)
	RegisterLostFoundRoutes(r, db)
}