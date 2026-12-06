package handlers

import (
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

type DoubtHandler struct {
	db *gorm.DB
}

func NewDoubtHandler(db *gorm.DB) *DoubtHandler {
	_ = services.InitDoubtStorage(db)
	return &DoubtHandler{db: db}
}

func (h *DoubtHandler) renderDoubtBoard(c *gin.Context, templateName string, isTeacher bool) {
	code := c.Query("code")
	subject := c.Query("subject")
	if subject == "" {
		subject = "All"
	}
	statusFilter := c.Query("status")
	if statusFilter == "" {
		statusFilter = "All"
	}
	q := c.Query("q")
	simSubject := c.Query("sim_subject")
	simChapter := c.Query("sim_chapter")
	simKeyword := c.Query("sim_q")

	msg := c.Query("msg")
	errMsg := c.Query("err")

	stats := services.GetDoubtStats(h.db)
	doubts := services.ListDoubts(h.db, subject, statusFilter, q, isTeacher)
	similar := services.FindSimilarDoubts(h.db, simSubject, simChapter, simKeyword)

	subjects := []string{"All", "Mathematics", "Physics", "Chemistry", "Computer Science", "English", "Bangla"}

	c.HTML(http.StatusOK, templateName, gin.H{
		"Title":        "Smart Doubt Board - Bidya Pathsala",
		"IsTeacher":    isTeacher,
		"Stats":        stats,
		"Doubts":       doubts,
		"Similar":      similar,
		"Subjects":     subjects,
		"SelectedSubj": subject,
		"SelectedStat": statusFilter,
		"Query":        q,
		"Code":         code,
		"SimSubject":   simSubject,
		"SimChapter":   simChapter,
		"SimKeyword":   simKeyword,
		"Msg":          msg,
		"Err":          errMsg,
	})
}

// ServeStudentDoubtPage renders GET /doubt/student
func (h *DoubtHandler) ServeStudentDoubtPage(c *gin.Context) {
	h.renderDoubtBoard(c, "doubt_student.html", false)
}

// ServeTeacherDoubtPage renders GET /doubt/teacher and GET /doubt
func (h *DoubtHandler) ServeTeacherDoubtPage(c *gin.Context) {
	h.renderDoubtBoard(c, "doubt_teacher.html", true)
}

// CheckSimilarForm handles GET /doubt/similar
func (h *DoubtHandler) CheckSimilarForm(c *gin.Context) {
	code := c.Query("code")
	subj := c.Query("sim_subject")
	chap := c.Query("sim_chapter")
	kw := c.Query("sim_q")
	retPath := c.Query("return_path")
	if retPath == "" {
		retPath = "/doubt/student"
	}

	vals := url.Values{}
	if code != "" {
		vals.Set("code", code)
	}
	if subj != "" {
		vals.Set("sim_subject", subj)
	}
	if chap != "" {
		vals.Set("sim_chapter", chap)
	}
	if kw != "" {
		vals.Set("sim_q", kw)
	}
	c.Redirect(http.StatusSeeOther, retPath+"?"+vals.Encode())
}

// CreateDoubtForm handles POST /doubt/create
func (h *DoubtHandler) CreateDoubtForm(c *gin.Context) {
	code := c.PostForm("code")
	subject := c.PostForm("subject")
	chapter := c.PostForm("chapter")
	urgency := c.PostForm("urgency")
	title := c.PostForm("title")
	body := c.PostForm("body")
	anonymous := c.PostForm("is_anonymous") == "1"

	if err := services.CreateDoubtPost(h.db, code, subject, chapter, urgency, title, body, anonymous); err != nil {
		redirectDoubt(c, "/doubt/student", code, "", err.Error())
		return
	}
	redirectDoubt(c, "/doubt/student", code, "Your doubt has been posted to the board!", "")
}

// SameDoubtForm handles POST /doubt/same
func (h *DoubtHandler) SameDoubtForm(c *gin.Context) {
	code := c.PostForm("code")
	retPath := c.PostForm("return_path")
	if retPath == "" {
		retPath = "/doubt/student"
	}
	did, _ := strconv.ParseUint(c.PostForm("doubt_id"), 10, 64)
	if err := services.IncrementSameDoubt(h.db, uint(did)); err != nil {
		redirectDoubt(c, retPath, code, "", err.Error())
		return
	}
	redirectDoubt(c, retPath, code, "Marked as 'Same Doubt' — teacher priority updated!", "")
}

// ReplyDoubtForm handles POST /doubt/reply
func (h *DoubtHandler) ReplyDoubtForm(c *gin.Context) {
	code := c.PostForm("code")
	retPath := c.PostForm("return_path")
	if retPath == "" {
		retPath = "/doubt/teacher"
	}
	did, _ := strconv.ParseUint(c.PostForm("doubt_id"), 10, 64)
	role := c.PostForm("author_role")
	author := c.PostForm("author_name")
	body := c.PostForm("body")
	markAccepted := c.PostForm("mark_accepted") == "1"

	if err := services.AddDoubtReply(h.db, uint(did), role, author, body, markAccepted); err != nil {
		redirectDoubt(c, retPath, code, "", err.Error())
		return
	}
	redirectDoubt(c, retPath, code, "Reply posted!", "")
}

// AcceptReplyForm handles POST /doubt/accept-reply
func (h *DoubtHandler) AcceptReplyForm(c *gin.Context) {
	code := c.PostForm("code")
	retPath := c.PostForm("return_path")
	if retPath == "" {
		retPath = "/doubt/teacher"
	}
	did, _ := strconv.ParseUint(c.PostForm("doubt_id"), 10, 64)
	rid, _ := strconv.ParseUint(c.PostForm("reply_id"), 10, 64)

	if err := services.AcceptDoubtReply(h.db, uint(did), uint(rid)); err != nil {
		redirectDoubt(c, retPath, code, "", err.Error())
		return
	}
	redirectDoubt(c, retPath, code, "Marked as Accepted Answer!", "")
}

// UpdateDoubtStatusForm handles POST /doubt/status
func (h *DoubtHandler) UpdateDoubtStatusForm(c *gin.Context) {
	code := c.PostForm("code")
	retPath := c.PostForm("return_path")
	if retPath == "" {
		retPath = "/doubt/teacher"
	}
	did, _ := strconv.ParseUint(c.PostForm("doubt_id"), 10, 64)
	status := c.PostForm("status")

	if err := services.UpdateDoubtStatus(h.db, uint(did), status); err != nil {
		redirectDoubt(c, retPath, code, "", err.Error())
		return
	}
	redirectDoubt(c, retPath, code, "Doubt status updated to "+status+"!", "")
}

func redirectDoubt(c *gin.Context, basePath, code, msg, errMsg string) {
	q := url.Values{}
	if code != "" {
		q.Set("code", code)
	}
	if msg != "" {
		q.Set("msg", msg)
	}
	if errMsg != "" {
		q.Set("err", errMsg)
	}
	c.Redirect(http.StatusSeeOther, basePath+"?"+q.Encode())
}