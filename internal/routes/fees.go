package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterFeeRoutes registers authenticated Fee Receipts & Online Payment endpoints.
//
// Planned Endpoints (under /api):
// Student:
// - GET  /api/fees/mine
// - POST /api/payments
// - GET  /api/payments/:ref
// - GET  /api/payments/mine
// - GET  /api/receipts/mine
// - GET  /api/receipts/:number/pdf
// Admin:
// - GET  /api/fee-structures
// - PUT  /api/fee-structures
// - POST /api/fees/generate
// - GET  /api/fees
// - POST /api/payments/cash
// - POST /api/receipts/:number/void
// - GET  /api/fees/summary
// - GET  /api/fees/export.csv
// - GET  /api/payments
func RegisterFeeRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Implemented in Step 1.
}

// RegisterFeePublicRoutes registers public (no-auth) payment simulator, receipt verification,
// and authenticated web UI shell routes mounted on the root gin.Engine.
//
// Planned Endpoints:
// - GET  /fees
// - GET  /verify-receipt/:number
// - GET  /api/receipts/verify/:number
// - GET  /pay/sim/:ref
// - POST /api/pay-sim/:ref/wallet
// - POST /api/pay-sim/:ref/otp
// - POST /api/pay-sim/:ref/cancel
func RegisterFeePublicRoutes(r *gin.Engine, db *gorm.DB) {
	// Implemented in Step 1.
}
