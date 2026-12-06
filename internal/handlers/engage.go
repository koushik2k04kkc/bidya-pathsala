package handlers

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
)

// EngageHandler serves Study Streaks & Badges HTTP endpoints and the /achievements page.
type EngageHandler struct {
	svc *services.EngageService
}

func NewEngageHandler(svc *services.EngageService) *EngageHandler {
	return &EngageHandler{svc: svc}
}

// GetMe handles GET /api/engage/me (student only).
func (h *EngageHandler) GetMe(c *gin.Context) {
	roleVal, _ := c.Get("role")
	if role, _ := roleVal.(string); role != models.RoleStudent {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: personal streak dashboard is for students only"})
		return
	}
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	res, err := h.svc.GetMyEngagement(userID)
	if err != nil {
		if errors.Is(err, services.ErrStudentNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// GetBadges handles GET /api/engage/badges (student, teacher, admin).
func (h *EngageHandler) GetBadges(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	if role != models.RoleStudent && role != models.RoleTeacher && role != models.RoleAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	items, err := h.svc.GetBadgeCatalogWithStatus(userID, role)
	if err != nil {
		if errors.Is(err, services.ErrStudentNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"badges": items})
}

type boardOptInPayload struct {
	OptedIn bool `json:"opted_in"`
}

// UpdateBoardOptIn handles PUT /api/engage/board-optin (student only).
func (h *EngageHandler) UpdateBoardOptIn(c *gin.Context) {
	roleVal, _ := c.Get("role")
	if role, _ := roleVal.(string); role != models.RoleStudent {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: board opt-in is for students only"})
		return
	}
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	var body boardOptInPayload
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}

	opted, err := h.svc.SetBoardOptIn(userID, body.OptedIn)
	if err != nil {
		if errors.Is(err, services.ErrStudentNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"opted_in": opted})
}

// GetBoard handles GET /api/engage/board (student only; returns opted-in peers in same class).
func (h *EngageHandler) GetBoard(c *gin.Context) {
	roleVal, _ := c.Get("role")
	if role, _ := roleVal.(string); role != models.RoleStudent {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: class streak board is for students only"})
		return
	}
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	res, err := h.svc.GetClassStreakBoard(userID)
	if err != nil {
		if errors.Is(err, services.ErrStudentNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// GetOverview handles GET /api/engage/overview?class_id= (admin or teacher).
func (h *EngageHandler) GetOverview(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	userIDVal, _ := c.Get("user_id")
	userID, _ := userIDVal.(uint)

	var classID uint
	if raw := c.Query("class_id"); raw != "" {
		parsed, err := strconv.ParseUint(raw, 10, 32)
		if err != nil || parsed == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class_id"})
			return
		}
		classID = uint(parsed)
	}

	res, err := h.svc.GetOverview(role, userID, classID)
	if err != nil {
		if errors.Is(err, services.ErrEngageForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

// Recalculate handles POST /api/engage/recalculate (admin only).
func (h *EngageHandler) Recalculate(c *gin.Context) {
	evaluated, awarded, err := h.svc.RecalculateAll()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"students_evaluated": evaluated,
		"badges_awarded":     awarded,
	})
}

// ServeAchievementsPage renders GET /achievements.
func (h *EngageHandler) ServeAchievementsPage(c *gin.Context) {
	c.HTML(http.StatusOK, "achievements.html", gin.H{
		"title": "Study Streaks & Badges - বিদ্যা পাঠশালা",
	})
}
