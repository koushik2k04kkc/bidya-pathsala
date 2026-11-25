package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterGateRoutes registers Smart Gate Check-In (QR Attendance) endpoints.
//
// API Endpoints:
// POST /api/attendance/scan              - Process student QR check-in (gate_staff, admin)
// GET  /api/gate/today                   - Aggregate metrics and attendee list for today (gate_staff, admin)
// GET  /api/gate/cards                   - Batch ID cards PDF for class (admin only)
// GET  /api/gate/lookups                 - Filter metadata for classes and sections (admin only)
// POST /api/gate/qr/:student_id/regenerate - Invalidate & bump QR card version (admin only)
// GET  /api/gate/qr/:student_id          - Student QR payload or PNG (admin, self)
// GET  /api/gate/card/:student_id        - Single CR80 student ID card PDF (admin, self)
// GET  /api/gate/photo/:student_id       - Student profile photo (gate_staff, admin, self)
//
// Web Pages:
// GET  /gate                             - Gate scanner web UI
// GET  /gate/cards                       - Student ID card management and download UI
func RegisterGateRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	cfg, _ := services.LoadGateConfig()
	repo := services.NewGORMGateRepository(db)
	svc := services.NewGateService(repo, cfg)
	handler := handlers.NewGateHandler(svc)

	// Gate staff & Admin endpoints
	gateAndAdmin := rg.Group("", middleware.RequireRole(models.RoleGateStaff, models.RoleAdmin))
	gateAndAdmin.POST("/attendance/scan", handler.ScanAttendance)
	gateAndAdmin.GET("/gate/today", handler.GetTodaySummary)

	// Admin-only endpoints
	adminOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin))
	// NOTE: Static routes /gate/cards and /gate/lookups are registered before parameterized :student_id
	adminOnly.GET("/gate/cards", handler.GetBatchCardsPDF)
	adminOnly.GET("/gate/lookups", handler.GetLookups)
	adminOnly.POST("/gate/qr/:student_id/regenerate", handler.RegenerateQR)

	// Parameterized routes (internal role & identity enforcement in handler)
	rg.GET("/gate/qr/:student_id", handler.GetStudentQR)
	rg.GET("/gate/card/:student_id", handler.GetSingleCardPDF)
	rg.GET("/gate/photo/:student_id", handler.GetPhoto)

	// Mount web pages on the root gin.Engine
	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/gate", handler.ServeGatePage)
		engine.GET("/gate/cards", handler.ServeGateCardsPage)
	}
}
