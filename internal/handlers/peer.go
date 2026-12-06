package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
)

// PeerHandler handles HTTP requests for Peer Tutor Matching.
type PeerHandler struct {
	svc *services.PeerService
}

// NewPeerHandler builds a PeerHandler.
func NewPeerHandler(svc *services.PeerService) *PeerHandler {
	return &PeerHandler{svc: svc}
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
