package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterStudentRoutes registers student management endpoints.
func RegisterStudentRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	svc := services.NewStudentService(db)
	handler := handlers.NewStudentHandler(svc)

	rg.GET("/students", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher), handler.List)
	rg.GET("/students/lookups", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher), handler.GetLookups)
	rg.GET("/students/:id", handler.GetByID)

	adminOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin))
	adminOnly.POST("/students", handler.Create)
	adminOnly.PUT("/students/:id", handler.Update)
	adminOnly.DELETE("/students/:id", handler.Delete)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/students", handler.ServeStudentsPage)
	}
}