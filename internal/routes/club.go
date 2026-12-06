package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"gorm.io/gorm"
)

func RegisterClubRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	h := handlers.NewClubHandler(db)

	rg.GET("/clubs", h.ClubsPage)
	rg.GET("/clubs/admin", h.ClubsAdminPage)
	rg.POST("/clubs", h.CreateClubForm)
	rg.POST("/clubs/members", h.AddMemberForm)
	rg.POST("/clubs/members/:memberId/remove", h.RemoveMemberForm)
	rg.POST("/clubs/join-requests", h.RequestJoinForm)
	rg.POST("/clubs/join-requests/:reqId/review", h.ReviewJoinRequestForm)
	rg.POST("/clubs/events", h.CreateEventForm)
	rg.POST("/clubs/events/:eventId/status", h.UpdateEventStatusForm)
	rg.POST("/clubs/events/:eventId/rsvp", h.RSVPEventForm)
	rg.POST("/clubs/achievements", h.CreateAchievementForm)
	rg.POST("/clubs/achievements/:achId/delete", h.DeleteAchievementForm)
	rg.POST("/clubs/polls", h.CreatePollForm)
	rg.POST("/clubs/polls/:pollId/vote", h.VotePollForm)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/clubs", h.ClubsPage)
		engine.GET("/clubs/admin", h.ClubsAdminPage)
		engine.POST("/clubs", h.CreateClubForm)
		engine.POST("/clubs/members", h.AddMemberForm)
		engine.POST("/clubs/members/:memberId/remove", h.RemoveMemberForm)
		engine.POST("/clubs/join-requests", h.RequestJoinForm)
		engine.POST("/clubs/join-requests/:reqId/review", h.ReviewJoinRequestForm)
		engine.POST("/clubs/events", h.CreateEventForm)
		engine.POST("/clubs/events/:eventId/status", h.UpdateEventStatusForm)
		engine.POST("/clubs/events/:eventId/rsvp", h.RSVPEventForm)
		engine.POST("/clubs/achievements", h.CreateAchievementForm)
		engine.POST("/clubs/achievements/:achId/delete", h.DeleteAchievementForm)
		engine.POST("/clubs/polls", h.CreatePollForm)
		engine.POST("/clubs/polls/:pollId/vote", h.VotePollForm)
	}
}