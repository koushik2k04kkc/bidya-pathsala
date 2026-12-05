package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"gorm.io/gorm"
)

// RegisterCanteenRoutes mounts the Smart Cashless Canteen page and API endpoints.
func RegisterCanteenRoutes(r *gin.Engine, api *gin.RouterGroup, db *gorm.DB) {
	h := handlers.NewCanteenHandler(db)

	r.GET("/canteen", h.ServeCanteenPage)

	canteen := api.Group("/canteen")
	{
		canteen.GET("/menu", h.ListMenu)
		canteen.GET("/lookup", h.LookupStudent)
		canteen.GET("/student/:id", h.GetStudentSummary)
		canteen.POST("/checkout", h.Checkout)
		canteen.POST("/pay", h.PayDue)
		canteen.POST("/limit", h.UpdateLimit)
	}
}