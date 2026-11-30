package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

type ProxyHandler struct {
	service *services.ProxyService
}

func NewProxyHandler(db *gorm.DB) *ProxyHandler {
	return &ProxyHandler{
		service: services.NewProxyService(db),
	}
}

func currentUserID(c *gin.Context) uint {
	val, exists := c.Get("user_id")
	if !exists {
		return 0
	}
	switch v := val.(type) {
	case uint:
		return v
	case int:
		if v > 0 {
			return uint(v)
		}
	case float64:
		if v > 0 {
			return uint(v)
		}
	}
	return 0
}

func parseOptionalUintForm(c *gin.Context, field string) *uint {
	raw := c.PostForm(field)
	if raw == "" {
		return nil
	}
	parsed, err := strconv.ParseUint(raw, 10, 64)
	if err != nil || parsed == 0 {
		return nil
	}
	val := uint(parsed)
	return &val
}

func (h *ProxyHandler) ProxyPage(c *gin.Context) {
	dateFilter := c.Query("date")
	flashMsg := c.Query("msg")
	flashErr := c.Query("err")

	overview, err := h.service.GetOverview(dateFilter)
	if err != nil {
		c.HTML(http.StatusInternalServerError, "proxy.html", gin.H{
			"Title":      "Smart Proxy Engine",
			"DateFilter": dateFilter,
			"Error":      err.Error(),
		})
		return
	}

	c.HTML(http.StatusOK, "proxy.html", gin.H{
		"Title":            "Smart Proxy Engine",
		"DateFilter":       dateFilter,
		"Assignments":      overview.Assignments,
		"Notifications":    overview.Notifications,
		"Teachers":         overview.Teachers,
		"Classes":          overview.Classes,
		"Subjects":         overview.Subjects,
		"TeacherWorkloads": overview.TeacherWorkloads,
		"Message":          flashMsg,
		"Error":            flashErr,
	})
}

func (h *ProxyHandler) AutoAssignForm(c *gin.Context) {
	absentRaw := c.PostForm("absent_teacher_id")
	periodRaw := c.PostForm("period_number")
	dateRaw := c.PostForm("proxy_date")
	reason := c.PostForm("reason")

	absentID64, err := strconv.ParseUint(absentRaw, 10, 64)
	if err != nil || absentID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/proxy?err=Invalid+absent+teacher")
		return
	}

	periodNum, err := strconv.Atoi(periodRaw)
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/proxy?err=Invalid+period+number")
		return
	}

	proxyDate := time.Now()
	if dateRaw != "" {
		parsedDate, parseErr := time.Parse("2006-01-02", dateRaw)
		if parseErr != nil {
			c.Redirect(http.StatusSeeOther, "/proxy?err=Invalid+date+format")
			return
		}
		proxyDate = parsedDate
	}

	assignment, err := h.service.AutoAssignProxy(services.AutoAssignRequest{
		AbsentTeacherID: uint(absentID64),
		ClassID:         parseOptionalUintForm(c, "class_id"),
		SubjectID:       parseOptionalUintForm(c, "subject_id"),
		ProxyDate:       proxyDate,
		PeriodNumber:    periodNum,
		Reason:          reason,
		CreatedBy:       currentUserID(c),
	})
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/proxy?err="+err.Error())
		return
	}

	c.Redirect(http.StatusSeeOther, "/proxy?msg=Proxy+assigned+(ID+"+strconv.FormatUint(uint64(assignment.ID), 10)+")")
}

func (h *ProxyHandler) CancelAssignmentForm(c *gin.Context) {
	id64, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id64 == 0 {
		c.Redirect(http.StatusSeeOther, "/proxy?err=Invalid+assignment+ID")
		return
	}

	if err := h.service.CancelAssignment(uint(id64)); err != nil {
		c.Redirect(http.StatusSeeOther, "/proxy?err="+err.Error())
		return
	}

	c.Redirect(http.StatusSeeOther, "/proxy?msg=Proxy+assignment+cancelled")
}

func (h *ProxyHandler) MarkNotificationReadForm(c *gin.Context) {
	id64, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id64 == 0 {
		c.Redirect(http.StatusSeeOther, "/proxy?err=Invalid+notification+ID")
		return
	}

	_ = h.service.MarkNotificationRead(uint(id64))
	c.Redirect(http.StatusSeeOther, "/proxy?msg=Notification+marked+as+read")
}