package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterVisitorRoutes registers Visitor Gate Pass endpoints.
//
// Planned Endpoints:
// POST /api/visitors/passes                - Issue a new visitor gate pass (admin, gate_staff)
// GET  /api/visitors/passes                - List passes with filters (admin, gate_staff)
// GET  /api/visitors/passes/:id            - Pass details & scan logs (admin, gate_staff)
// POST /api/visitors/passes/:id/cancel     - Cancel pass (admin, gate_staff)
// POST /api/visitors/passes/:id/regenerate - Bump pass version & cancel old QR (admin, gate_staff)
// GET  /api/visitors/passes/:id/qr         - Pass QR token or PNG (?format=png) (admin, gate_staff)
// GET  /api/visitors/passes/:id/pdf        - A6 printable visitor gate pass PDF (admin, gate_staff)
// POST /api/visitors/scan                  - Scan visitor QR pass for check-in/out (admin, gate_staff)
// GET  /api/visitors/today                 - Today's visitor metrics & logs (admin, gate_staff)
// GET  /api/visitors/inside                - Currently checked-in visitors (admin, gate_staff)
// GET  /api/visitors/lookups               - Hosts & config lookups (admin, gate_staff)
// GET  /api/visitors/export.csv            - CSV export of visitor passes (admin only)
// GET  /visitors                            - Visitor Gate Pass web page
func RegisterVisitorRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Implemented in Step 4.
}
