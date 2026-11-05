package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterClubRoutes registers Clubs & Extracurricular Events Hub endpoints.
//
// Planned endpoints:
// GET  /api/events            - Club & extracurricular event feed sorted by date
// GET  /api/clubs             - List all extracurricular clubs
// POST /api/clubs             - Create a new school club
// POST /api/clubs/register    - Student enrollment/registration in a club
// GET  /api/clubs/:id/members - List members of a specific club
func RegisterClubRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Feature routes will be implemented by the feature owner.
}
