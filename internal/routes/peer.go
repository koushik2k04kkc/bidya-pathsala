package routes

import (
	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/handlers"
	"github.com/user/vidya-pathsala/internal/middleware"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// RegisterPeerRoutes registers Peer Tutor Matching endpoints.
//
// Endpoints:
// GET  /api/peer/me                    - Current student profile, weak subjects & eligibility (student)
// PUT  /api/peer/profile               - Opt-in/out & availability update per subject (student)
// GET  /api/peer/suggestions           - Suggested eligible same-class tutors (student)
// GET  /api/peer/requests              - Incoming or outgoing tutoring requests (student)
// POST /api/peer/requests              - Create peer tutor request (student)
// POST /api/peer/requests/:id/accept   - Accept incoming request (tutor student)
// POST /api/peer/requests/:id/decline  - Decline incoming request (tutor student)
// POST /api/peer/requests/:id/cancel   - Cancel outgoing request (requester student)
// POST /api/peer/requests/:id/complete - Mark accepted session completed (student)
// GET  /api/peer/my-rank-pair          - Assigned class rank-pair partner for student (student)
// GET  /api/peer/stats                 - Aggregate peer tutoring statistics (admin, teacher)
// GET  /api/peer/rank-pairs            - Class-wise topper-to-last rank pairs (admin, teacher)
// GET  /api/peer/rank-pairs.pdf        - Printable PDF report of class rank pairs (admin, teacher)
// POST /api/peer/activate-toppers      - Auto-enroll eligible >=80% toppers as opted-in tutors (admin, teacher)
// GET  /peer-tutor                     - Peer Tutor Matching web page
func RegisterPeerRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	cfg := services.LoadPeerConfig()
	repo := services.NewGORMPeerRepository(db)
	svc := services.NewPeerService(repo, cfg)
	handler := handlers.NewPeerHandlerWithDB(svc, db)

	studentOnly := rg.Group("", middleware.RequireRole(models.RoleStudent))
	studentOnly.GET("/peer/me", handler.GetMe)
	studentOnly.PUT("/peer/profile", handler.UpdateProfile)
	studentOnly.GET("/peer/suggestions", handler.GetSuggestions)
	studentOnly.GET("/peer/requests", handler.ListRequests)
	studentOnly.POST("/peer/requests", handler.CreateRequest)
	studentOnly.POST("/peer/requests/:id/accept", handler.AcceptRequest)
	studentOnly.POST("/peer/requests/:id/decline", handler.DeclineRequest)
	studentOnly.POST("/peer/requests/:id/cancel", handler.CancelRequest)
	studentOnly.POST("/peer/requests/:id/complete", handler.CompleteRequest)
	studentOnly.GET("/peer/my-rank-pair", handler.GetMyRankPair)

	staffOnly := rg.Group("", middleware.RequireRole(models.RoleAdmin, models.RoleTeacher))
	staffOnly.GET("/peer/stats", handler.GetStats)
	staffOnly.GET("/peer/rank-pairs", handler.GetRankPairs)
	staffOnly.GET("/peer/rank-pairs.pdf", handler.GetRankPairsPDF)
	staffOnly.POST("/peer/activate-toppers", handler.ActivateToppers)

	engine := getEngine(rg)
	if engine != nil {
		engine.GET("/peer-tutor", handler.ServePeerPage)
	}
}
