package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterHomeworkRoutes registers Homework & Assignment Tracker endpoints and /homework web UI.
func RegisterHomeworkRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	repo := services.NewGORMHomeworkRepository(db)
	svc := services.NewHomeworkService(repo)
	h := handlers.NewHomeworkHandler(svc)

	nonGate := rg.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher, models.RoleStudent))
	nonGate.GET("/homework/lookups", h.GetLookups)
	nonGate.GET("/homework", h.ListAssignments)
	nonGate.POST("/homework/upload", h.UploadImage)
	nonGate.POST("/homework/:id/submit", h.SubmitHomework)

	staffOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher))
	staffOnly.POST("/homework", h.CreateAssignment)
	staffOnly.DELETE("/homework/:id", h.DeleteAssignment)
	staffOnly.GET("/homework/:id/submissions", h.ListSubmissions)
	staffOnly.POST("/homework/submissions/:sub_id/grade", h.GradeSubmission)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/homework", h.ServeHomeworkPage)
	}
}
