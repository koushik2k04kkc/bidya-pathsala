package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterTranscriptRoutes registers Auto Transcript & Certificate Generator endpoints.
func RegisterTranscriptRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	cfg := services.LoadTranscriptConfig()
	repo := services.NewGORMTranscriptRepository(db)
	svc := services.NewTranscriptService(repo, cfg)
	handler := handlers.NewTranscriptHandler(svc)

	// Protected routes under /api (pre-wired with AuthRequired in routes.go)

	// Admin-only student picker and audit logs
	adminOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin))
	adminOnly.GET("/transcripts/students", handler.GetStudentLookup)
	adminOnly.GET("/transcripts/documents", handler.ListDocuments)
	adminOnly.POST("/transcripts/revoke/:id", handler.RevokeDocument)

	// Certificate endpoints (admin only)
	adminOnly.GET("/certificates/testimonial/:student_id", handler.GetTestimonialPDF)
	adminOnly.GET("/certificates/bonafide/:student_id", handler.GetBonafidePDF)
	adminOnly.GET("/certificates/:type/:student_id", handler.GetCertificatePDF)

	// Transcript PDF endpoints (Admin or Student own)
	rg.GET("/transcripts/pdf", handler.GetTranscriptPDF)
	rg.GET("/transcripts/:student_id", handler.GetTranscriptPDF)

	// Public routes & HTML pages mounted on root gin.Engine
	engine := getEngine(rg)
	if engine != nil {
		// Public verification JSON endpoint (no auth required)
		engine.GET("/api/verify/:cert_number", handler.VerifyDocumentJSON)

		// Public verification HTML page (no auth required)
		engine.GET("/verify/:cert_number", handler.ServeVerifyPage)

		// Authenticated web UI page
		engine.GET("/transcripts", handler.ServeTranscriptsPage)
	}
}
