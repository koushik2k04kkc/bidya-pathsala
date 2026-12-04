package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterTeacherRoutes registers teacher and subject assignment endpoints.
func RegisterTeacherRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	svc := services.NewTeacherService(db)
	handler := handlers.NewTeacherHandler(svc)

	rg.GET("/teachers", handler.List)
	rg.GET("/teachers/lookups", handler.GetLookups)

	adminOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin))
	adminOnly.POST("/teachers", handler.Create)
	adminOnly.POST("/teachers/assign-subject", handler.AssignSubject)
	adminOnly.PUT("/teachers/:id", handler.Update)
	adminOnly.DELETE("/teachers/:id", handler.Delete)

	rg.GET("/teachers/:id", handler.GetByID)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/teachers", handler.ServeTeachersPage)
	}
}