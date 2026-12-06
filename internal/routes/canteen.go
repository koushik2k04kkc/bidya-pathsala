package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"gorm.io/gorm"
)

// RegisterCanteenRoutes mounts the JS-free Smart Cashless Canteen routes.
func RegisterCanteenRoutes(r *gin.Engine, db *gorm.DB) {
	h := handlers.NewCanteenHandler(db)

	r.GET("/canteen", h.ServeCanteenPage)
	r.POST("/canteen/checkout", h.CheckoutForm)
	r.POST("/canteen/pay", h.PayDueForm)
	r.POST("/canteen/limit", h.UpdateLimitForm)
	r.POST("/canteen/pin", h.UpdatePinForm)
}