package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"gorm.io/gorm"
)

func RegisterNoticeRoutes(r *gin.Engine, db *gorm.DB) {
	h := handlers.NewNoticeHandler(db)

	group := r.Group("/notices")
	{
		group.GET("", h.ServeNoticesPage)
		group.GET("/admin", h.ServeNoticesAdminPage)
		group.POST("", h.CreateNoticeForm)
		group.POST("/:id/pin", h.TogglePinForm)
		group.POST("/:id/delete", h.DeleteNoticeForm)
		group.POST("/:id/read", h.MarkReadForm)
	}
}