package routes

import (
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// RegisterPeerRoutes registers Peer Tutor Matching endpoints.
//
// Planned Endpoints:
// GET  /api/peer/me                    - Current student profile, weak subjects & eligibility
// PUT  /api/peer/profile               - Opt-in/out & availability update per subject
// GET  /api/peer/suggestions           - Suggested eligible same-class tutors for subject_id
// GET  /api/peer/requests              - Incoming or outgoing tutoring requests
// POST /api/peer/requests              - Create peer tutor request
// POST /api/peer/requests/:id/accept   - Accept incoming request (tutor)
// POST /api/peer/requests/:id/decline  - Decline incoming request (tutor)
// POST /api/peer/requests/:id/cancel   - Cancel outgoing request (requester)
// POST /api/peer/requests/:id/complete - Mark accepted session completed
// GET  /api/peer/stats                 - Aggregate peer tutoring statistics (admin, teacher)
// GET  /peer-tutor                     - Peer Tutor Matching web page
func RegisterPeerRoutes(rg *gin.RouterGroup, db *gorm.DB) {
	// Implemented in Step 3.
}
