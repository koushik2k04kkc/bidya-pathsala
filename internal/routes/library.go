package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"gorm.io/gorm"
)

// RegisterLibraryRoutes mounts Librarian Counter (/library) and Student Panel (/library/student) routes.
func RegisterLibraryRoutes(r *gin.Engine, db *gorm.DB) {
	h := handlers.NewLibraryHandler(db)

	r.GET("/library", h.ServeLibraryPage)
	r.GET("/library/student", h.ServeStudentLibraryPage)
	r.POST("/library/books", h.AddBookForm)
	r.POST("/library/issue", h.IssueBookForm)
	r.POST("/library/request-return", h.RequestReturnForm)
	r.POST("/library/return", h.AcceptReturnForm)
	r.POST("/library/pin", h.UpdatePinForm)
	r.POST("/library/renew", h.RenewBookForm)
	r.POST("/library/lost", h.LostBookForm)
	r.POST("/library/reserve", h.ReserveBookForm)
	r.POST("/library/pay-fine", h.PayFineForm)
}