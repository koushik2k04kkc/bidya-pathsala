package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"gorm.io/gorm"
)

// RegisterDoubtRoutes mounts separate Student View (/doubt/student) and Teacher View (/doubt/teacher, /doubt).
func RegisterDoubtRoutes(r *gin.Engine, db *gorm.DB) {
	h := handlers.NewDoubtHandler(db)

	r.GET("/doubt", h.ServeTeacherDoubtPage)
	r.GET("/doubt/teacher", h.ServeTeacherDoubtPage)
	r.GET("/doubt/student", h.ServeStudentDoubtPage)
	r.GET("/doubt/similar", h.CheckSimilarForm)

	r.POST("/doubt/create", h.CreateDoubtForm)
	r.POST("/doubt/same", h.SameDoubtForm)
	r.POST("/doubt/reply", h.ReplyDoubtForm)
	r.POST("/doubt/accept-reply", h.AcceptReplyForm)
	r.POST("/doubt/status", h.UpdateDoubtStatusForm)
}