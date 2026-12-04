package handlers

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/go-pdf/fpdf"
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
	suggestSubject := strings.TrimSpace(c.Query("suggest_subject"))
	targetYearStr := strings.TrimSpace(c.Query("target_year"))
	successMsg := strings.TrimSpace(c.Query("success"))
	errorMsg := strings.TrimSpace(c.Query("error"))

	targetYear := time.Now().Year()
	if y, err := strconv.Atoi(targetYearStr); err == nil && y > 2000 {
		targetYear = y
	}

	entries, err := h.service.ListEntries(filterType, filterSubject)
	if err != nil {
		errorMsg = err.Error()
	}

	pendingEntries, err := h.service.ListPendingEntries()
	if err != nil && errorMsg == "" {
		errorMsg = err.Error()
	}

	var suggestionReport *services.SuggestionReport
	if suggestSubject != "" {
		report, err := h.service.GenerateSuggestions(suggestSubject, targetYear)
		if err != nil {
			errorMsg = err.Error()
		} else {
			suggestionReport = report
		}
	}

	c.HTML(http.StatusOK, "question_bank.html", gin.H{
		"Title":            "Question Bank & Suggestion Vault",
		"Entries":          entries,
		"PendingEntries":   pendingEntries,
		"SuggestionReport": suggestionReport,
		"FilterType":       filterType,
		"FilterSubject":    filterSubject,
		"SuggestSubject":   suggestSubject,
		"TargetYear":       targetYear,
		"Success":          successMsg,
		"Error":            errorMsg,
	})
}

func (h *QuestionBankHandler) CreateEntry(c *gin.Context) {
	resourceURL := strings.TrimSpace(c.PostForm("resource_url"))
	if uploadedPath, err := saveUploadedFiles(c, "question_file"); err != nil {
		c.Redirect(http.StatusSeeOther, "/question-bank?error="+url.QueryEscape(err.Error()))
		return
	} else if uploadedPath != "" {
		resourceURL = uploadedPath
	}

	solutionURL := strings.TrimSpace(c.PostForm("solution_url"))
	if uploadedSolPath, err := saveUploadedFiles(c, "solution_file"); err != nil {
		c.Redirect(http.StatusSeeOther, "/question-bank?error="+url.QueryEscape(err.Error()))
		return
	} else if uploadedSolPath != "" {
		solutionURL = uploadedSolPath
	}

	isImportant := c.PostForm("is_important") == "on" || c.PostForm("is_important") == "true"

	req := services.CreateQuestionEntryRequest{
		EntryType:      c.PostForm("entry_type"),
		Subject:        c.PostForm("subject"),
		Chapter:        c.PostForm("chapter"),
		ExamType:       c.PostForm("exam_type"),
		AcademicYear:   c.PostForm("academic_year"),
		AppearedYears:  c.PostForm("appeared_years"),
		Title:          c.PostForm("title"),
		Details:        c.PostForm("details"),
		ResourceURL:    resourceURL,
		SolutionText:   c.PostForm("solution_text"),
		SolutionURL:    solutionURL,
		IsImportant:    isImportant,
		UploadedByRole: c.PostForm("uploaded_by_role"),
	}

	entry, err := h.service.CreateEntry(req)
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/question-bank?error="+url.QueryEscape(err.Error()))
		return
	}

	msg := "Entry added successfully"
	if entry.Status == "pending" {
		msg = "Submitted! Waiting for teacher approval."
	}
	c.Redirect(http.StatusSeeOther, "/question-bank?success="+url.QueryEscape(msg))
}

func (h *QuestionBankHandler) ApproveEntry(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/question-bank?error="+url.QueryEscape("Invalid entry ID"))
		return
	}

	if err := h.service.ApproveEntry(uint(id)); err != nil {
		c.Redirect(http.StatusSeeOther, "/question-bank?error="+url.QueryEscape(err.Error()))
		return
	}

	c.Redirect(http.StatusSeeOther, "/question-bank?success="+url.QueryEscape("Question approved and published to vault"))
}

func (h *QuestionBankHandler) GenerateAIHint(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/question-bank?error="+url.QueryEscape("Invalid entry ID"))
		return
	}

	if _, err := h.service.GenerateAIHint(uint(id)); err != nil {
		c.Redirect(http.StatusSeeOther, "/question-bank?error="+url.QueryEscape("AI Hint failed: "+err.Error()))
		return
	}

	c.Redirect(http.StatusSeeOther, "/question-bank?success="+url.QueryEscape("AI solution hint generated and saved"))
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

// saveUploadedFiles saves a PDF directly or merges one/multiple uploaded images into a single A4 PDF.
func saveUploadedFiles(c *gin.Context, fieldName string) (string, error) {
	form, err := c.MultipartForm()
	if err != nil || form == nil {
		return "", nil
	}

	files := form.File[fieldName]
	if len(files) == 0 {
		return "", nil
	}

	uploadDir := filepath.Join("web", "static", "uploads", "questions")
	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create upload directory")
	}

	timestamp := time.Now().UnixNano()

	// If a single PDF is uploaded, save it directly
	if len(files) == 1 && strings.ToLower(filepath.Ext(files[0].Filename)) == ".pdf" {
		cleanName := fmt.Sprintf("%d_%s", timestamp, filepath.Base(files[0].Filename))
		savePath := filepath.Join(uploadDir, cleanName)
		if err := c.SaveUploadedFile(files[0], savePath); err != nil {
			return "", fmt.Errorf("failed to save PDF file")
		}
		return "/static/uploads/questions/" + cleanName, nil
	}

	// Otherwise, convert uploaded image(s) into a single PDF
	pdf := fpdf.New("P", "mm", "A4", "")
	addedPages := 0

	for i, fh := range files {
		ext := strings.ToLower(filepath.Ext(fh.Filename))
		var imgType string
		switch ext {
		case ".jpg", ".jpeg":
			imgType = "JPG"
		case ".png":
			imgType = "PNG"
		default:
			return "", fmt.Errorf("unsupported file type %s (use PDF, JPG, or PNG)", ext)
		}

		src, err := fh.Open()
		if err != nil {
			return "", fmt.Errorf("failed to read uploaded image")
		}

		opt := fpdf.ImageOptions{ImageType: imgType, ReadDpi: true}
		imgKey := fmt.Sprintf("img_%d_%d", timestamp, i)
		pdf.RegisterImageOptionsReader(imgKey, opt, src)
		src.Close()

		pdf.AddPage()
		pdf.ImageOptions(imgKey, 10, 10, 190, 0, false, opt, 0, "")
		addedPages++
	}

	if addedPages == 0 {
		return "", nil
	}

	pdfName := fmt.Sprintf("%d_converted.pdf", timestamp)
	outPath := filepath.Join(uploadDir, pdfName)
	if err := pdf.OutputFileAndClose(outPath); err != nil {
		return "", fmt.Errorf("failed to generate PDF from images")
	}

	return "/static/uploads/questions/" + pdfName, nil
}