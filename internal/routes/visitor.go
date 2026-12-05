package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterVisitorRoutes registers Visitor Gate Pass endpoints.
//
// Endpoints:
// POST /api/visitors/passes                - Issue a new visitor gate pass (admin, gate_staff)
// GET  /api/visitors/passes                - List passes with filters (admin, gate_staff)
// GET  /api/visitors/passes/:id            - Pass details & logs (admin, gate_staff)
// POST /api/visitors/passes/:id/cancel     - Cancel pass (admin, gate_staff)
// POST /api/visitors/passes/:id/regenerate - Bump version & invalidate old QR (admin, gate_staff)
// GET  /api/visitors/passes/:id/qr         - Pass QR token or PNG (?format=png) (admin, gate_staff)
// GET  /api/visitors/passes/:id/pdf        - A6 printable pass PDF (admin, gate_staff)
// POST /api/visitors/scan                  - Scan visitor QR for check-in/out (admin, gate_staff)
// GET  /api/visitors/today                 - Today's summary & logs (admin, gate_staff)
// GET  /api/visitors/inside                - Currently checked-in visitors (admin, gate_staff)
// GET  /api/visitors/lookups               - Hosts & config lookups (admin, gate_staff)
// GET  /api/visitors/export.csv            - CSV export of passes (admin only)
// GET  /visitors                            - Visitor Gate Pass web UI
func RegisterVisitorRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	cfg := services.LoadVisitorConfig()
	repo := services.NewGORMVisitorRepository(db)
	svc := services.NewVisitorService(repo, cfg)
	handler := handlers.NewVisitorHandler(svc)

	gateOrAdmin := rg.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleGateStaff))
	gateOrAdmin.POST("/visitors/passes", handler.IssuePass)
	gateOrAdmin.GET("/visitors/passes", handler.ListPasses)
	gateOrAdmin.GET("/visitors/passes/:id", handler.GetPass)
	gateOrAdmin.POST("/visitors/passes/:id/cancel", handler.CancelPass)
	gateOrAdmin.POST("/visitors/passes/:id/regenerate", handler.RegeneratePass)
	gateOrAdmin.GET("/visitors/passes/:id/qr", handler.GetPassQR)
	gateOrAdmin.GET("/visitors/passes/:id/pdf", handler.GetPassPDF)
	gateOrAdmin.POST("/visitors/scan", handler.Scan)
	gateOrAdmin.GET("/visitors/today", handler.GetToday)
	gateOrAdmin.GET("/visitors/inside", handler.GetInside)
	gateOrAdmin.GET("/visitors/lookups", handler.GetLookups)

	adminOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin))
	adminOnly.GET("/visitors/export.csv", handler.ExportCSV)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/visitors", handler.ServeVisitorsPage)
	}
}
