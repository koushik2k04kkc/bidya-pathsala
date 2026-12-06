package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"gorm.io/gorm"
)

func RegisterLostFoundRoutes(r *gin.Engine, db *gorm.DB) {
	h := handlers.NewLostFoundHandler(db)

	group := r.Group("/lost-found")
	{
		group.GET("", h.ServeLostFoundPage)
		group.GET("/admin", h.ServeLostFoundAdminPage)
		group.POST("/report", h.ReportItemForm)
		group.POST("/claim", h.SubmitClaimForm)
		group.POST("/claims/:claimId/review", h.ReviewClaimForm)
		group.POST("/items/:itemId/return", h.MarkReturnedForm)
		group.POST("/matches/approve", h.ApproveMatchForm)
	}
}