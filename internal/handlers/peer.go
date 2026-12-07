package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

// PeerHandler handles HTTP requests for Peer Tutor Matching.
type PeerHandler struct {
	svc *services.PeerService
	db  *gorm.DB
}

// NewPeerHandler builds a PeerHandler.
func NewPeerHandler(svc *services.PeerService) *PeerHandler {
	return &PeerHandler{svc: svc}
}

// NewPeerHandlerWithDB builds a PeerHandler with DB access for rank-pair reports.
func NewPeerHandlerWithDB(svc *services.PeerService, db *gorm.DB) *PeerHandler {
	return &PeerHandler{svc: svc, db: db}
}

func handlePeerServiceError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, services.ErrPeerStudentNotFound),
		errors.Is(err, services.ErrPeerRequestNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrPeerForbiddenActor):
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrPeerDuplicatePending):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, services.ErrPeerIneligibleTutor),
		errors.Is(err, services.ErrPeerSelfRequest),
		errors.Is(err, services.ErrPeerDifferentClass),
		errors.Is(err, services.ErrPeerTutorUnavailable),
		errors.Is(err, services.ErrPeerPendingLimit),
		errors.Is(err, services.ErrPeerMessageTooLong),
		errors.Is(err, services.ErrPeerInvalidState),
		errors.Is(err, services.ErrPeerSubjectNotFound):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

// GetMe handles GET /api/peer/me (student only).
func (h *PeerHandler) GetMe(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	res, err := h.svc.GetMe(userID)
	if err != nil {
		handlePeerServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// UpdateProfile handles PUT /api/peer/profile (student only).
func (h *PeerHandler) UpdateProfile(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	var input services.UpdateTutorProfileInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}

	prof, err := h.svc.UpdateProfile(userID, input)
	if err != nil {
		handlePeerServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"profile": prof})
}

// GetSuggestions handles GET /api/peer/suggestions?subject_id= (student only).
func (h *PeerHandler) GetSuggestions(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	subID, err := strconv.ParseUint(c.Query("subject_id"), 10, 32)
	if err != nil || subID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "valid subject_id query parameter is required"})
		return
	}

	tutors, err := h.svc.GetSuggestions(userID, uint(subID))
	if err != nil {
		handlePeerServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"tutors": tutors})
}

// CreateRequest handles POST /api/peer/requests (student only).
func (h *PeerHandler) CreateRequest(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	var input services.CreatePeerRequestInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body: " + err.Error()})
		return
	}

	dto, err := h.svc.CreateRequest(userID, input)
	if err != nil {
		handlePeerServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"request": dto})
}

// ListRequests handles GET /api/peer/requests?role=incoming|outgoing (student only).
func (h *PeerHandler) ListRequests(c *gin.Context) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	reqs, err := h.svc.ListRequests(userID, c.Query("role"))
	if err != nil {
		handlePeerServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"requests": reqs})
}

func (h *PeerHandler) handleTransition(c *gin.Context, action string) {
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request id"})
		return
	}

	dto, err := h.svc.TransitionRequest(userID, uint(id), action)
	if err != nil {
		handlePeerServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"request": dto})
}

func (h *PeerHandler) AcceptRequest(c *gin.Context)   { h.handleTransition(c, "accept") }
func (h *PeerHandler) DeclineRequest(c *gin.Context)  { h.handleTransition(c, "decline") }
func (h *PeerHandler) CancelRequest(c *gin.Context)   { h.handleTransition(c, "cancel") }
func (h *PeerHandler) CompleteRequest(c *gin.Context) { h.handleTransition(c, "complete") }

// GetStats handles GET /api/peer/stats (admin/teacher only).
func (h *PeerHandler) GetStats(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	if role != models.RoleAdmin && role != models.RoleTeacher {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: peer tutor stats require admin or teacher role"})
		return
	}

	stats, err := h.svc.GetStats()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

// ServePeerPage renders GET /peer-tutor.
func (h *PeerHandler) ServePeerPage(c *gin.Context) {
	c.HTML(http.StatusOK, "peer.html", gin.H{
		"title": "Peer Tutor Matching - বিদ্যা পাঠশালা",
	})
}

// GetRankPairs handles GET /api/peer/rank-pairs?class_id=<optional>
func (h *PeerHandler) GetRankPairs(c *gin.Context) {
	role := c.GetString("role")
	if role != "admin" && role != "teacher" {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: staff only"})
		return
	}
	if h.db == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database not configured"})
		return
	}

	var classID uint
	if raw := c.Query("class_id"); raw != "" {
		parsed, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class_id"})
			return
		}
		classID = uint(parsed)
	}

	groups, err := services.GetAllClassRankPairs(h.db, classID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"groups": groups})
}

// GetRankPairsPDF handles GET /api/peer/rank-pairs.pdf?class_id=<optional>
func (h *PeerHandler) GetRankPairsPDF(c *gin.Context) {
	role := c.GetString("role")
	if role != "admin" && role != "teacher" {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: staff only"})
		return
	}
	if h.db == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database not configured"})
		return
	}

	var classID uint
	if raw := c.Query("class_id"); raw != "" {
		parsed, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class_id"})
			return
		}
		classID = uint(parsed)
	}

	groups, err := services.GetAllClassRankPairs(h.db, classID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	pdfBytes, err := services.RenderPeerRankPairsPDF(groups)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to generate PDF: " + err.Error()})
		return
	}

	c.Header("Content-Disposition", `attachment; filename="peer-rank-pairs.pdf"`)
	c.Header("Cache-Control", "no-store")
	c.Data(http.StatusOK, "application/pdf", pdfBytes)
}

// GetMyRankPair handles GET /api/peer/my-rank-pair (student only).
func (h *PeerHandler) GetMyRankPair(c *gin.Context) {
	if h.db == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database not configured"})
		return
	}
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	view, err := services.GetStudentRankPair(h.db, userID)
	if err != nil {
		handlePeerServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, view)
}

// ActivateToppers handles POST /api/peer/activate-toppers?class_id=<optional> (admin/teacher only).
func (h *PeerHandler) ActivateToppers(c *gin.Context) {
	role := c.GetString("role")
	if role != "admin" && role != "teacher" {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: staff only"})
		return
	}
	if h.db == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "database not configured"})
		return
	}

	var classID uint
	if raw := c.Query("class_id"); raw != "" {
		parsed, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class_id"})
			return
		}
		classID = uint(parsed)
	}

	activated, err := services.ActivateClassTopperTutors(h.db, classID, services.LoadPeerConfig())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"activated_profiles": activated,
		"class_id":           classID,
	})
}
