package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"gorm.io/gorm"
)

func RegisterStudyTrackerRoutes(r *gin.Engine, db *gorm.DB) {
	h := handlers.NewStudyTrackerHandler(db)

	group := r.Group("/study-tracker")
	{
		group.GET("", h.ServeTrackerPage)
		group.POST("/goal", h.SaveExamGoalForm)
		group.POST("/topics", h.CreateTopicForm)
		group.POST("/topics/update", h.UpdateTopicStatusForm)
		group.POST("/topics/delete", h.DeleteTopicForm)
		group.POST("/logs", h.LogStudySessionForm)
	}
}