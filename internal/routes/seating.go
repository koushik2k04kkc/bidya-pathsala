package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterSeatingRoutes registers Exam Seating Plan Generator endpoints.
//
// Planned endpoints:
// GET/POST   /api/exam-halls      - Hall management (admin only)
// PUT/DELETE /api/exam-halls/:id  - Hall update/delete (admin only)
func RegisterSeatingRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	repo := services.NewGORMSeatingRepository(db)
	svc := services.NewSeatingService(repo)
	handler := handlers.NewSeatingHandler(svc)

	// Hall management routes (Admin only)
	adminOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin))
	adminOnly.GET("/exam-halls", handler.GetHalls)
	adminOnly.POST("/exam-halls", handler.CreateHall)
	adminOnly.PUT("/exam-halls/:id", handler.UpdateHall)
	adminOnly.DELETE("/exam-halls/:id", handler.DeleteHall)
}
