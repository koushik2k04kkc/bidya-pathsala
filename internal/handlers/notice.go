package handlers

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

type NoticeHandler struct {
	DB *gorm.DB
}

func NewNoticeHandler(db *gorm.DB) *NoticeHandler {
	_ = db.AutoMigrate(&models.Notice{}, &models.NoticeRead{})
	return &NoticeHandler{DB: db}
}

type NoticeView struct {
	Notice    models.Notice
	ReadCount int
	HasRead   bool
	IsExpired bool
}

func noticeCurrentUserID(c *gin.Context) uint {
	if raw := c.PostForm("user_id"); raw != "" {
		if parsed, err := strconv.ParseUint(raw, 10, 64); err == nil && parsed > 0 {
			return uint(parsed)
		}
	}
	if raw := c.Query("user_id"); raw != "" {
		if parsed, err := strconv.ParseUint(raw, 10, 64); err == nil && parsed > 0 {
			return uint(parsed)
		}
	}
	if val, exists := c.Get("user_id"); exists {
		if v, ok := val.(uint); ok && v > 0 {
			return v
		}
		if v, ok := val.(int); ok && v > 0 {
			return uint(v)
		}
		if v, ok := val.(float64); ok && v > 0 {
			return uint(v)
		}
	}
	return 1
}

func (h *NoticeHandler) fetchNoticeViews(category, audience, search, tab string, currentUID uint) []NoticeView {
	var notices []models.Notice
	q := h.DB.Preload("Reads").
		Order("is_pinned DESC, CASE priority WHEN 'Urgent' THEN 1 WHEN 'High' THEN 2 ELSE 3 END ASC, created_at DESC")

	if category != "" {
		q = q.Where("category = ?", category)
	}
	if audience != "" && audience != "All" {
		q = q.Where("target_audience = ? OR target_audience = 'All'", audience)
	}
	if search != "" {
		like := "%" + strings.ToLower(search) + "%"
		q = q.Where("LOWER(title) LIKE ? OR LOWER(content) LIKE ?", like, like)
	}
	q.Find(&notices)

	now := time.Now()
	var views []NoticeView
	for _, n := range notices {
		isExpired := n.ExpiresAt != nil && n.ExpiresAt.Before(now)
		if tab == "archived" && !isExpired {
			continue
		}
		if tab == "active" && isExpired {
			continue
		}
		hasRead := false
		for _, r := range n.Reads {
			if r.UserID == currentUID {
				hasRead = true
				break
			}
		}
		views = append(views, NoticeView{
			Notice:    n,
			ReadCount: len(n.Reads),
			HasRead:   hasRead,
			IsExpired: isExpired,
		})
	}
	return views
}

// ServeNoticesPage renders the Student & Staff View (/notices)
func (h *NoticeHandler) ServeNoticesPage(c *gin.Context) {
	category := strings.TrimSpace(c.Query("category"))
	audience := strings.TrimSpace(c.Query("audience"))
	search := strings.TrimSpace(c.Query("q"))
	tab := strings.TrimSpace(c.Query("tab"))
	if tab != "archived" {
		tab = "active"
	}

	views := h.fetchNoticeViews(category, audience, search, tab, noticeCurrentUserID(c))

	c.HTML(http.StatusOK, "notice.html", gin.H{
		"Title":          "Campus Notice Board",
		"Notices":        views,
		"CategoryFilter": category,
		"AudienceFilter": audience,
		"SearchQuery":    search,
		"Tab":            tab,
		"Success":        c.Query("success"),
		"Error":          c.Query("error"),
	})
}

// ServeNoticesAdminPage renders the Admin View (/notices/admin)
func (h *NoticeHandler) ServeNoticesAdminPage(c *gin.Context) {
	views := h.fetchNoticeViews("", "", "", "all", noticeCurrentUserID(c))

	c.HTML(http.StatusOK, "notice_admin.html", gin.H{
		"Title":   "Notice Board Admin Desk",
		"Notices": views,
		"Success": c.Query("success"),
		"Error":   c.Query("error"),
	})
}

// CreateNoticeForm publishes a new notice (Admin)
func (h *NoticeHandler) CreateNoticeForm(c *gin.Context) {
	title := strings.TrimSpace(c.PostForm("title"))
	content := strings.TrimSpace(c.PostForm("content"))
	category := strings.TrimSpace(c.PostForm("category"))
	priority := strings.TrimSpace(c.PostForm("priority"))
	audience := strings.TrimSpace(c.PostForm("target_audience"))
	postedBy := strings.TrimSpace(c.PostForm("posted_by"))
	isPinned := c.PostForm("is_pinned") == "on"

	if title == "" || content == "" {
		c.Redirect(http.StatusSeeOther, "/notices/admin?error="+url.QueryEscape("Title and content are required"))
		return
	}
	if category == "" {
		category = "Academic"
	}
	if priority == "" {
		priority = models.NoticePriorityNormal
	}
	if audience == "" {
		audience = models.NoticeAudienceAll
	}
	if postedBy == "" {
		postedBy = "Administration"
	}

	var expiresAt *time.Time
	if rawExp := strings.TrimSpace(c.PostForm("expires_at")); rawExp != "" {
		if parsed, err := time.Parse("2006-01-02", rawExp); err == nil {
			endOfDay := parsed.Add(23*time.Hour + 59*time.Minute)
			expiresAt = &endOfDay
		}
	}

	notice := models.Notice{
		Title:          title,
		Content:        content,
		Category:       category,
		Priority:       priority,
		TargetAudience: audience,
		IsPinned:       isPinned,
		ExpiresAt:      expiresAt,
		PostedBy:       postedBy,
	}

	if err := h.DB.Create(&notice).Error; err != nil {
		c.Redirect(http.StatusSeeOther, "/notices/admin?error="+url.QueryEscape("Failed to publish notice"))
		return
	}
	c.Redirect(http.StatusSeeOther, "/notices/admin?success="+url.QueryEscape("Notice published successfully!"))
}

// TogglePinForm pins or unpins a notice (Admin)
func (h *NoticeHandler) TogglePinForm(c *gin.Context) {
	id64, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id64 == 0 {
		c.Redirect(http.StatusSeeOther, "/notices/admin?error="+url.QueryEscape("Invalid notice ID"))
		return
	}
	var n models.Notice
	if err := h.DB.First(&n, uint(id64)).Error; err != nil {
		c.Redirect(http.StatusSeeOther, "/notices/admin?error="+url.QueryEscape("Notice not found"))
		return
	}
	n.IsPinned = !n.IsPinned
	h.DB.Save(&n)
	c.Redirect(http.StatusSeeOther, "/notices/admin?success="+url.QueryEscape("Notice pin status updated"))
}

// DeleteNoticeForm deletes a notice (Admin)
func (h *NoticeHandler) DeleteNoticeForm(c *gin.Context) {
	id64, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id64 == 0 {
		c.Redirect(http.StatusSeeOther, "/notices/admin?error="+url.QueryEscape("Invalid notice ID"))
		return
	}
	h.DB.Delete(&models.Notice{}, uint(id64))
	c.Redirect(http.StatusSeeOther, "/notices/admin?success="+url.QueryEscape("Notice removed"))
}

// MarkReadForm records a read receipt for the current user (Student/Staff)
func (h *NoticeHandler) MarkReadForm(c *gin.Context) {
	id64, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id64 == 0 {
		c.Redirect(http.StatusSeeOther, "/notices?error="+url.QueryEscape("Invalid notice ID"))
		return
	}
	uid := noticeCurrentUserID(c)
	var existing models.NoticeRead
	if err := h.DB.Where("notice_id = ? AND user_id = ?", uint(id64), uid).First(&existing).Error; err != nil {
		read := models.NoticeRead{
			NoticeID: uint(id64),
			UserID:   uid,
			ReadAt:   time.Now(),
		}
		h.DB.Create(&read)
	}
	c.Redirect(http.StatusSeeOther, "/notices?success="+url.QueryEscape("Marked as read!"))
}