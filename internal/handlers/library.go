package handlers

import (
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

type LibraryHandler struct {
	db *gorm.DB
}

func NewLibraryHandler(db *gorm.DB) *LibraryHandler {
	_ = services.InitLibraryStorage(db)
	return &LibraryHandler{db: db}
}

func (h *LibraryHandler) renderPage(c *gin.Context, templateName, basePath string) {
	code := c.Query("code")
	q := c.Query("q")
	cat := c.Query("cat")
	if cat == "" {
		cat = "All"
	}
	msg := c.Query("msg")
	errMsg := c.Query("err")

	stats := services.GetLibraryStats(h.db)
	books, _ := services.SearchLibraryBooks(h.db, q, cat)
	activeIssued := services.GetAllActiveIssuedBooks(h.db)

	var summary *services.StudentLibrarySummary
	if code != "" {
		student, err := services.LookupStudentByQRorRoll(h.db, code)
		if err != nil {
			if errMsg == "" {
				errMsg = err.Error()
			}
		} else {
			summary, err = services.GetStudentLibrarySummary(h.db, student.ID)
			if err != nil && errMsg == "" {
				errMsg = err.Error()
			}
		}
	}

	categories := []string{"All", "Programming", "Mathematics", "Science", "Literature", "History"}

	c.HTML(http.StatusOK, templateName, gin.H{
		"Title":        "Smart Library - Bidya Pathsala",
		"BasePath":     basePath,
		"Stats":        stats,
		"Books":        books,
		"ActiveIssued": activeIssued,
		"Categories":   categories,
		"SelectedCat":  cat,
		"Query":        q,
		"Code":         code,
		"Student":      summary,
		"Msg":          msg,
		"Err":          errMsg,
	})
}

// ServeLibraryPage renders GET /library (Librarian Counter)
func (h *LibraryHandler) ServeLibraryPage(c *gin.Context) {
	h.renderPage(c, "library.html", "/library")
}

// ServeStudentLibraryPage renders GET /library/student (Dedicated Student Panel)
func (h *LibraryHandler) ServeStudentLibraryPage(c *gin.Context) {
	h.renderPage(c, "library_student.html", "/library/student")
}

// AddBookForm handles POST /library/books
func (h *LibraryHandler) AddBookForm(c *gin.Context) {
	code := c.PostForm("student_code")
	bookCode := c.PostForm("book_code")
	title := c.PostForm("title")
	author := c.PostForm("author")
	category := c.PostForm("category")
	copies, _ := strconv.Atoi(c.PostForm("total_copies"))
	cost, _ := strconv.ParseFloat(c.PostForm("replacement_cost"), 64)

	if err := services.AddLibraryBook(h.db, bookCode, title, author, category, copies, cost); err != nil {
		redirectLibrary(c, "/library", code, "", err.Error())
		return
	}
	redirectLibrary(c, "/library", code, fmt.Sprintf("Book '%s' added to catalog!", title), "")
}

// IssueBookForm handles POST /library/issue
func (h *LibraryHandler) IssueBookForm(c *gin.Context) {
	code := c.PostForm("code")
	pin := c.PostForm("pin")
	sid, _ := strconv.ParseUint(c.PostForm("student_id"), 10, 64)
	bid, _ := strconv.ParseUint(c.PostForm("book_id"), 10, 64)
	days, _ := strconv.Atoi(c.PostForm("loan_days"))

	if sid == 0 || bid == 0 {
		redirectLibrary(c, "/library", code, "", "Load a student and select a book first.")
		return
	}
	if err := services.IssueLibraryBook(h.db, uint(sid), uint(bid), pin, days); err != nil {
		redirectLibrary(c, "/library", code, "", err.Error())
		return
	}
	redirectLibrary(c, "/library", code, "PIN verified & book issued successfully!", "")
}

// RequestReturnForm handles POST /library/request-return (Student side)
func (h *LibraryHandler) RequestReturnForm(c *gin.Context) {
	code := c.PostForm("code")
	retPath := c.PostForm("return_path")
	if retPath == "" {
		retPath = "/library/student"
	}
	lid, _ := strconv.ParseUint(c.PostForm("loan_id"), 10, 64)
	if err := services.RequestLibraryReturn(h.db, uint(lid)); err != nil {
		redirectLibrary(c, retPath, code, "", err.Error())
		return
	}
	redirectLibrary(c, retPath, code, "Return request sent! Waiting for librarian to accept the book.", "")
}

// AcceptReturnForm handles POST /library/return (Librarian side)
func (h *LibraryHandler) AcceptReturnForm(c *gin.Context) {
	code := c.PostForm("code")
	lid, _ := strconv.ParseUint(c.PostForm("loan_id"), 10, 64)
	msg, err := services.AcceptLibraryReturn(h.db, uint(lid))
	if err != nil {
		redirectLibrary(c, "/library", code, "", err.Error())
		return
	}
	redirectLibrary(c, "/library", code, msg, "")
}

// UpdatePinForm handles POST /library/pin
func (h *LibraryHandler) UpdatePinForm(c *gin.Context) {
	code := c.PostForm("code")
	newPin := c.PostForm("new_pin")
	sid, _ := strconv.ParseUint(c.PostForm("student_id"), 10, 64)
	if sid == 0 {
		redirectLibrary(c, "/library", code, "", "Invalid student.")
		return
	}
	if err := services.UpdateStudentLibraryPin(h.db, uint(sid), newPin); err != nil {
		redirectLibrary(c, "/library", code, "", err.Error())
		return
	}
	redirectLibrary(c, "/library", code, "Student 4-digit library PIN updated!", "")
}

// RenewBookForm handles POST /library/renew
func (h *LibraryHandler) RenewBookForm(c *gin.Context) {
	code := c.PostForm("code")
	lid, _ := strconv.ParseUint(c.PostForm("loan_id"), 10, 64)
	if err := services.RenewLibraryBook(h.db, uint(lid)); err != nil {
		redirectLibrary(c, "/library", code, "", err.Error())
		return
	}
	redirectLibrary(c, "/library", code, "Book renewed for +7 days!", "")
}

// LostBookForm handles POST /library/lost
func (h *LibraryHandler) LostBookForm(c *gin.Context) {
	code := c.PostForm("code")
	lid, _ := strconv.ParseUint(c.PostForm("loan_id"), 10, 64)
	cost, err := services.MarkLibraryBookLost(h.db, uint(lid))
	if err != nil {
		redirectLibrary(c, "/library", code, "", err.Error())
		return
	}
	redirectLibrary(c, "/library", code, fmt.Sprintf("Book marked as LOST. Replacement fine (%.0f BDT) added to student account.", cost), "")
}

// ReserveBookForm handles POST /library/reserve
func (h *LibraryHandler) ReserveBookForm(c *gin.Context) {
	code := c.PostForm("code")
	retPath := c.PostForm("return_path")
	if retPath == "" {
		retPath = "/library"
	}
	sid, _ := strconv.ParseUint(c.PostForm("student_id"), 10, 64)
	bid, _ := strconv.ParseUint(c.PostForm("book_id"), 10, 64)
	if err := services.ReserveLibraryBook(h.db, uint(sid), uint(bid)); err != nil {
		redirectLibrary(c, retPath, code, "", err.Error())
		return
	}
	redirectLibrary(c, retPath, code, "Book reserved! Added to waitlist.", "")
}

// PayFineForm handles POST /library/pay-fine
func (h *LibraryHandler) PayFineForm(c *gin.Context) {
	code := c.PostForm("code")
	sid, _ := strconv.ParseUint(c.PostForm("student_id"), 10, 64)
	method := c.PostForm("payment_method")
	receipt := c.PostForm("receipt_no")

	amount, err := services.PayStudentLibraryFines(h.db, uint(sid), method, receipt)
	if err != nil {
		redirectLibrary(c, "/library", code, "", err.Error())
		return
	}
	redirectLibrary(c, "/library", code, fmt.Sprintf("Fine of %.0f BDT cleared via %s!", amount, method), "")
}

func redirectLibrary(c *gin.Context, basePath, code, msg, errMsg string) {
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