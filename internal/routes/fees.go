package routes

import (
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

type feeHandlerBundle struct {
	feeHandler *handlers.FeeHandler
	payHandler *handlers.PaymentHandler
}

var (
	feeBundleMu sync.Mutex
	feeBundles  = make(map[*gorm.DB]*feeHandlerBundle)
)

func getOrBuildFeeBundle(db *gorm.DB) *feeHandlerBundle {
	feeBundleMu.Lock()
	defer feeBundleMu.Unlock()
	if b, ok := feeBundles[db]; ok {
		return b
	}

	cfg := services.LoadFeeConfig()
	repo := services.NewGORMFeePaymentRepository(db)
	feeSvc := services.NewFeeService(repo, cfg)
	sim := services.NewSimulatedGateway(cfg, repo)
	paySvc := services.NewPaymentService(repo, sim, cfg)
	sim.AttachPaymentService(paySvc)

	b := &feeHandlerBundle{
		feeHandler: handlers.NewFeeHandler(feeSvc, cfg),
		payHandler: handlers.NewPaymentHandler(paySvc, sim, cfg),
	}
	feeBundles[db] = b
	return b
}

// RegisterFeeRoutes registers authenticated Fee Receipts & Online Payment endpoints under /api.
//
// Endpoints:
// Student:
// - GET  /api/fees/mine
// - POST /api/payments
// - GET  /api/payments/mine
// - GET  /api/receipts/mine
// Student (owner) or Admin:
// - GET  /api/payments/:ref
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
	services.StartFeeCleanupScheduler(db)
	bundle := getOrBuildFeeBundle(db)
	fh := bundle.feeHandler
	ph := bundle.payHandler

	// Static routes MUST be registered before :ref / :number wildcard routes.
	studentOnly := rg.Group("", middleware.RequireRole(models.RoleStudent))
	studentOnly.GET("/fees/mine", fh.GetMine)
	studentOnly.POST("/payments", ph.Initiate)
	studentOnly.GET("/payments/mine", ph.ListMine)
	studentOnly.GET("/receipts/mine", ph.ListMyReceipts)

	adminOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin))
	adminOnly.GET("/fee-structures", fh.ListStructures)
	adminOnly.PUT("/fee-structures", fh.UpsertStructure)
	adminOnly.POST("/fees/generate", fh.GenerateFees)
	adminOnly.GET("/fees/summary", fh.GetSummary)
	adminOnly.GET("/fees/export.csv", fh.ExportCSV)
	adminOnly.GET("/fees", fh.ListFees)
	adminOnly.POST("/payments/cash", ph.RecordCash)
	adminOnly.GET("/payments", ph.ListAdmin)

	studentOrAdmin := rg.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleStudent))
	studentOrAdmin.GET("/payments/:ref", ph.GetByRef)
	studentOrAdmin.GET("/receipts/:number/pdf", ph.GetReceiptPDF)

	// Register receipt void under adminOnly after static /receipts/mine
	adminOnly.POST("/receipts/:number/void", ph.VoidReceipt)
}

// RegisterFeePublicRoutes registers public (no-auth) receipt verification, demo checkout simulator,
// and fee portal shell page routes directly on root gin.Engine.
//
// Endpoints:
// - GET  /fees
// - GET  /verify-receipt/:number
// - GET  /api/receipts/verify/:number
// - GET  /pay/sim/:ref
// - POST /api/pay-sim/:ref/wallet
// - POST /api/pay-sim/:ref/otp
// - POST /api/pay-sim/:ref/cancel
func RegisterFeePublicRoutes(r *gin.Engine, db *gorm.DB) {
	if r == nil {
		return
	}
	bundle := getOrBuildFeeBundle(db)
	fh := bundle.feeHandler
	ph := bundle.payHandler

	r.GET("/fees", fh.ServeFeesPage)
	r.GET("/verify-receipt/:number", ph.ServeVerifyReceiptPage)
	r.GET("/api/receipts/verify/:number", ph.VerifyReceiptJSON)

	r.GET("/pay/sim/:ref", ph.ServeSimPage)
	r.POST("/api/pay-sim/:ref/wallet", ph.SimSubmitWallet)
	r.POST("/api/pay-sim/:ref/otp", ph.SimSubmitOTP)
	r.POST("/api/pay-sim/:ref/cancel", ph.SimCancel)
}
