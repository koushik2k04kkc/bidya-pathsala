package handlers

import (
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/services"
)

type ProxyHandler struct {
	service *services.ProxyService
}

func NewProxyHandler(service *services.ProxyService) *ProxyHandler {
	return &ProxyHandler{service: service}
}

func (h *ProxyHandler) RenderPage(c *gin.Context) {
	dateFilter := c.Query("date")
	overview, err := h.service.GetOverview(dateFilter)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "proxy.html", gin.H{
			"Error": "Failed to load proxy dashboard: " + err.Error(),
		})
		return
	}

	c.HTML(http.StatusOK, "proxy.html", gin.H{
		"Title":      "Smart Proxy Engine",
		"Overview":   overview,
		"DateFilter": dateFilter,
		"Success":    c.Query("success"),
		"Error":      c.Query("error"),
	})
}

func (h *ProxyHandler) AutoAssign(c *gin.Context) {
	absentID, err := strconv.ParseUint(c.PostForm("absent_teacher_id"), 10, 64)
	if err != nil || absentID == 0 {
		c.Redirect(http.StatusSeeOther, "/proxy?error="+url.QueryEscape("Please select an absent teacher"))
		return
	}

	period, err := strconv.Atoi(c.PostForm("period_number"))
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/proxy?error="+url.QueryEscape("Invalid period number"))
		return
	}

	proxyDate := time.Now()
	if dateStr := c.PostForm("proxy_date"); dateStr != "" {
		if parsed, err := time.Parse("2006-01-02", dateStr); err == nil {
			proxyDate = parsed
		}
	}

	var classIDPtr *uint
	if cid, err := strconv.ParseUint(c.PostForm("class_id"), 10, 64); err == nil && cid > 0 {
		u := uint(cid)
		classIDPtr = &u
	}

	var subjectIDPtr *uint
	if sid, err := strconv.ParseUint(c.PostForm("subject_id"), 10, 64); err == nil && sid > 0 {
		u := uint(sid)
		subjectIDPtr = &u
	}

	req := services.AutoAssignRequest{
		AbsentTeacherID: uint(absentID),
		ClassID:         classIDPtr,
		SubjectID:       subjectIDPtr,
		ProxyDate:       proxyDate,
		PeriodNumber:    period,
		Reason:          c.PostForm("reason"),
		CreatedBy:       1,
	}

	result, err := h.service.AutoAssignProxy(req)
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/proxy?error="+url.QueryEscape(err.Error()))
		return
	}

	overview, _ := h.service.GetOverview("")
	c.HTML(http.StatusOK, "proxy.html", gin.H{
		"Title":         "Smart Proxy Engine",
		"Overview":      overview,
		"TopCandidates": result.TopCandidates,
		"Success":       "Smart match complete! #1 teacher assigned as Pending.",
	})
}

func (h *ProxyHandler) RespondAssignment(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/proxy?error="+url.QueryEscape("Invalid assignment ID"))
		return
	}

	action := c.PostForm("action")
	updated, err := h.service.RespondToProxy(uint(id), action)
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/proxy?error="+url.QueryEscape(err.Error()))
		return
	}

	msg := "Proxy response recorded."
	switch updated.Status {
	case "accepted":
		msg = "Proxy accepted and confirmed!"
	case "pending":
		msg = "Teacher declined. Auto-fallback assigned the next best teacher!"
	case "merged":
		msg = "All teachers declined. Auto Section Merge triggered!"
	case "escalated":
		msg = "All teachers declined & no section available. Escalated to Admin!"
	}

	c.Redirect(http.StatusSeeOther, "/proxy?success="+url.QueryEscape(msg))
}

func (h *ProxyHandler) CancelAssignment(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err == nil {
		_ = h.service.CancelAssignment(uint(id))
	}
	c.Redirect(http.StatusSeeOther, "/proxy?success="+url.QueryEscape("Assignment cancelled"))
}

func (h *ProxyHandler) MarkNotificationRead(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err == nil {
		_ = h.service.MarkNotificationRead(uint(id))
	}
	c.Redirect(http.StatusSeeOther, "/proxy")
}