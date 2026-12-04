package handlers

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/services"
)

type QuestionBankHandler struct {
	service *services.QuestionBankService
}

func NewQuestionBankHandler(service *services.QuestionBankService) *QuestionBankHandler {
	return &QuestionBankHandler{service: service}
}

func (h *QuestionBankHandler) RenderPage(c *gin.Context) {
	filterType := strings.TrimSpace(c.DefaultQuery("type", "all"))
	filterSubject := strings.TrimSpace(c.Query("subject"))
	successMsg := strings.TrimSpace(c.Query("success"))
	errorMsg := strings.TrimSpace(c.Query("error"))

	entries, err := h.service.ListEntries(filterType, filterSubject)
	if err != nil {
		errorMsg = err.Error()
	}

	c.HTML(http.StatusOK, "question_bank.html", gin.H{
		"Title":         "Question Bank & Suggestion Vault",
		"Entries":       entries,
		"FilterType":    filterType,
		"FilterSubject": filterSubject,
		"Success":       successMsg,
		"Error":         errorMsg,
	})
}

func (h *QuestionBankHandler) CreateEntry(c *gin.Context) {
	req := services.CreateQuestionEntryRequest{
		EntryType:    c.PostForm("entry_type"),
		Subject:      c.PostForm("subject"),
		ExamType:     c.PostForm("exam_type"),
		AcademicYear: c.PostForm("academic_year"),
		Title:        c.PostForm("title"),
		Details:      c.PostForm("details"),
		ResourceURL:  c.PostForm("resource_url"),
	}

	if _, err := h.service.CreateEntry(req); err != nil {
		c.Redirect(http.StatusSeeOther, "/question-bank?error="+url.QueryEscape(err.Error()))
		return
	}

	c.Redirect(http.StatusSeeOther, "/question-bank?success="+url.QueryEscape("Entry added successfully"))
}

func (h *QuestionBankHandler) DeleteEntry(c *gin.Context) {
	idParam := c.Param("id")
	id, err := strconv.ParseUint(idParam, 10, 64)
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/question-bank?error="+url.QueryEscape("Invalid entry ID"))
		return
	}

	if err := h.service.DeleteEntry(uint(id)); err != nil {
		c.Redirect(http.StatusSeeOther, "/question-bank?error="+url.QueryEscape(err.Error()))
		return
	}

	c.Redirect(http.StatusSeeOther, "/question-bank?success="+url.QueryEscape("Entry deleted"))
}