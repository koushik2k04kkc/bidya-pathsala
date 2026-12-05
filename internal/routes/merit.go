package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterMeritRoutes registers Merit List & Rank Generator endpoints.
//
// Planned Endpoints:
// GET    /api/merit/lookups        - Classes, sections, sessions, exam types (admin, teacher)
// GET    /api/merit/toppers        - Top rankers summary (admin, teacher)
// GET    /api/merit/subject-highest - Subject-wise highest scorers with ties (admin, teacher)
// GET    /api/merit/mine           - Student's own published rank (student)
// GET    /api/merit/export.csv     - CSV export of merit list (admin, teacher)
// GET    /api/merit/export.pdf     - Official PDF export of merit list (admin, teacher)
// GET    /api/merit                - Full merit list, failed list, incomplete list (admin, teacher)
// POST   /api/merit/publish        - Publish merit list for class/session/exam_type (admin)
// DELETE /api/merit/publish        - Unpublish merit list for class/session/exam_type (admin)
// GET    /merit                    - Merit List web page
func RegisterMeritRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Implemented in Step 1.
}
