package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/config"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterAuthRoutes registers protected authentication endpoints.
//
// Planned endpoints:
// GET  /api/auth/me      - Current authenticated user profile
// POST /api/auth/logout  - Invalidate session / client logout
// POST /api/auth/refresh - Refresh JWT token
func RegisterAuthRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	cfg, _ := config.Load()
	authService := services.NewAuthService(db, cfg)
	authHandler := handlers.NewAuthHandler(authService)

	rg.GET("/auth/me", authHandler.Me)
}
