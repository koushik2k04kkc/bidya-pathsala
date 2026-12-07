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
// Endpoints:
// GET/POST   /api/exam-halls              - Hall management (admin only)
// PUT/DELETE /api/exam-halls/:id          - Hall update/delete (admin only)
// GET        /api/seating-plan/lookups    - Exams and classes lookups (admin only)
// GET        /api/seating-plan/mine       - Student sees their own assigned seat
// GET        /api/seating-plan?exam_id=   - Find seating plan by exam (admin only)
// POST       /api/seating-plan            - Generate seating plan (admin only)
// GET        /api/seating-plan/:id/export.csv - Export CSV of plan (admin only)
// POST       /api/seating-plan/:id/publish - Publish plan to students (admin only)
// GET        /api/seating-plan/:id        - Full plan with seat grids (admin & teacher)
// DELETE     /api/seating-plan/:id        - Delete seating plan (admin only)
// GET        /seating                     - Web page: Seating plan generator & viewer
// GET        /seating/halls               - Web page: Exam hall management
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

	// Static seating-plan routes (MUST be registered before :id)
	rg.GET("/seating-plan/lookups", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher, models.RoleStudent), handler.GetLookups)
	rg.GET("/seating-plan/mine", handler.GetMySeat)
	rg.GET("/seating-plan", middleware.RequireRole(models.RoleAdmin), handler.GetPlanByExam)
	rg.POST("/seating-plan", middleware.RequireRole(models.RoleAdmin), handler.GeneratePlan)

	// Parameterized routes on plan :id
	rg.GET("/seating-plan/:id/export.csv", middleware.RequireRole(models.RoleAdmin), handler.ExportCSV)
	rg.POST("/seating-plan/:id/publish", middleware.RequireRole(models.RoleAdmin), handler.PublishPlan)
	rg.GET("/seating-plan/:id", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher), handler.GetPlan)
	rg.DELETE("/seating-plan/:id", middleware.RequireRole(models.RoleAdmin), handler.DeletePlan)

	// Web page routes
	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/seating", handler.ServeSeatingPage)
		engine.GET("/seating/halls", handler.ServeHallsPage)
	}
}
