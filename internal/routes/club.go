package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"gorm.io/gorm"
)

func RegisterClubRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	h := handlers.NewClubHandler(db)

	rg.GET("/clubs", h.ClubsPage)
	rg.POST("/clubs", h.CreateClubForm)
	rg.POST("/clubs/members", h.AddMemberForm)
	rg.POST("/clubs/members/:memberId/remove", h.RemoveMemberForm)
	rg.POST("/clubs/events", h.CreateEventForm)
	rg.POST("/clubs/events/:eventId/status", h.UpdateEventStatusForm)
}