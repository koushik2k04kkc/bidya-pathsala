package services

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

const (
	MaxActiveBooksPerStudent = 3
	DailyLateFineBDT         = 5.0
	DefaultLibraryPin        = "1234"
)

type LibraryStats struct {
	TotalBooks         int64
	TotalCopies        int64
	CurrentlyIssued    int64
	PendingReturns     int64
	OverdueCount       int64
	TotalFineCollected float64
}

type LoanView struct {
	models.LibraryLoan
	DaysOverdue int
	LiveFine    float64
}

type StudentLibrarySummary struct {
	StudentID    uint
	StudentName  string
	RollNumber   string
	ClassName    string
	ActiveCount  int
	UnpaidFine   float64
	Loans        []LoanView
	Reservations []models.LibraryReservation
}

// ActiveIssuedRow represents one row in the Librarian's master register of active/pending books.
type ActiveIssuedRow struct {
	LoanID      uint
	StudentName string
	RollNumber  string
	ClassName   string
	BookTitle   string
	BookCode    string
	Category    string
	Status      string
	IssuedAt    time.Time
	DueDate     time.Time
	DaysOverdue int
	LiveFine    float64
}

// InitLibraryStorage auto-migrates library tables and seeds 25 books across 5 categories (5 each).
func InitLibraryStorage(db *gorm.DB) error {
	if err := db.AutoMigrate(
		&models.LibraryAccount{},
		&models.LibraryBook{},
		&models.LibraryLoan{},
		&models.LibraryReservation{},
	); err != nil {
		return err
	}

	var count int64
	db.Model(&models.LibraryBook{}).Count(&count)
	if count == 0 {
		defaults := []models.LibraryBook{
			// 1. Programming (5)
			{BookCode: "PRG-101", Title: "The Go Programming Language", Author: "Alan Donovan & Brian Kernighan", Category: "Programming", TotalCopies: 4, AvailableCopies: 4, ReplacementCost: 550},
			{BookCode: "PRG-102", Title: "C++ Primer (5th Edition)", Author: "Stanley B. Lippman", Category: "Programming", TotalCopies: 3, AvailableCopies: 3, ReplacementCost: 600},
			{BookCode: "PRG-103", Title: "Clean Code", Author: "Robert C. Martin", Category: "Programming", TotalCopies: 3, AvailableCopies: 3, ReplacementCost: 500},
			{BookCode: "PRG-104", Title: "Introduction to Algorithms (CLRS)", Author: "Thomas H. Cormen", Category: "Programming", TotalCopies: 2, AvailableCopies: 2, ReplacementCost: 750},
			{BookCode: "PRG-105", Title: "Head First Java", Author: "Kathy Sierra & Bert Bates", Category: "Programming", TotalCopies: 4, AvailableCopies: 4, ReplacementCost: 480},

			// 2. Mathematics (5)
			{BookCode: "MTH-201", Title: "Calculus: Early Transcendentals", Author: "James Stewart", Category: "Mathematics", TotalCopies: 5, AvailableCopies: 5, ReplacementCost: 620},
			{BookCode: "MTH-202", Title: "Discrete Mathematics and Its Applications", Author: "Kenneth H. Rosen", Category: "Mathematics", TotalCopies: 4, AvailableCopies: 4, ReplacementCost: 580},
			{BookCode: "MTH-203", Title: "Linear Algebra Done Right", Author: "Sheldon Axler", Category: "Mathematics", TotalCopies: 3, AvailableCopies: 3, ReplacementCost: 450},
			{BookCode: "MTH-204", Title: "Numerical Analysis", Author: "Richard L. Burden", Category: "Mathematics", TotalCopies: 3, AvailableCopies: 3, ReplacementCost: 500},
			{BookCode: "MTH-205", Title: "Introduction to Probability", Author: "Joseph K. Blitzstein", Category: "Mathematics", TotalCopies: 3, AvailableCopies: 3, ReplacementCost: 420},

			// 3. Science (5)
			{BookCode: "SCI-301", Title: "Fundamentals of Physics", Author: "Halliday, Resnick & Walker", Category: "Science", TotalCopies: 5, AvailableCopies: 5, ReplacementCost: 650},
			{BookCode: "SCI-302", Title: "Digital Logic and Computer Design", Author: "M. Morris Mano", Category: "Science", TotalCopies: 4, AvailableCopies: 4, ReplacementCost: 520},
			{BookCode: "SCI-303", Title: "Organic Chemistry", Author: "Paula Yurkanis Bruice", Category: "Science", TotalCopies: 3, AvailableCopies: 3, ReplacementCost: 580},
			{BookCode: "SCI-304", Title: "A Brief History of Time", Author: "Stephen Hawking", Category: "Science", TotalCopies: 4, AvailableCopies: 4, ReplacementCost: 350},
			{BookCode: "SCI-305", Title: "Campbell Biology", Author: "Lisa A. Urry", Category: "Science", TotalCopies: 2, AvailableCopies: 2, ReplacementCost: 700},

			// 4. Literature (5)
			{BookCode: "LIT-401", Title: "Pather Panchali", Author: "Bibhutibhushan Bandyopadhyay", Category: "Literature", TotalCopies: 5, AvailableCopies: 5, ReplacementCost: 280},
			{BookCode: "LIT-402", Title: "Gitanjali", Author: "Rabindranath Tagore", Category: "Literature", TotalCopies: 4, AvailableCopies: 4, ReplacementCost: 250},
			{BookCode: "LIT-403", Title: "To Kill a Mockingbird", Author: "Harper Lee", Category: "Literature", TotalCopies: 3, AvailableCopies: 3, ReplacementCost: 320},
			{BookCode: "LIT-404", Title: "1984", Author: "George Orwell", Category: "Literature", TotalCopies: 4, AvailableCopies: 4, ReplacementCost: 300},
			{BookCode: "LIT-405", Title: "The Alchemist", Author: "Paulo Coelho", Category: "Literature", TotalCopies: 5, AvailableCopies: 5, ReplacementCost: 290},

			// 5. History (5)
			{BookCode: "HIS-501", Title: "Sapiens: A Brief History of Humankind", Author: "Yuval Noah Harari", Category: "History", TotalCopies: 4, AvailableCopies: 4, ReplacementCost: 480},
			{BookCode: "HIS-502", Title: "Bangladesh: A Legacy of Blood", Author: "Anthony Mascarenhas", Category: "History", TotalCopies: 4, AvailableCopies: 4, ReplacementCost: 350},
			{BookCode: "HIS-503", Title: "Guns, Germs, and Steel", Author: "Jared Diamond", Category: "History", TotalCopies: 3, AvailableCopies: 3, ReplacementCost: 460},
			{BookCode: "HIS-504", Title: "The Discovery of India", Author: "Jawaharlal Nehru", Category: "History", TotalCopies: 3, AvailableCopies: 3, ReplacementCost: 420},
			{BookCode: "HIS-505", Title: "A Short History of the World", Author: "H. G. Wells", Category: "History", TotalCopies: 3, AvailableCopies: 3, ReplacementCost: 340},
		}
		_ = db.Create(&defaults).Error
	}
	return nil
}

func getOrCreateLibraryAccount(db *gorm.DB, studentID uint) (*models.LibraryAccount, error) {
	var acc models.LibraryAccount
	err := db.Where("student_id = ?", studentID).First(&acc).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		acc = models.LibraryAccount{
			StudentID: studentID,
			Pin:       DefaultLibraryPin,
		}
		if createErr := db.Create(&acc).Error; createErr != nil {
			return nil, createErr
		}
		return &acc, nil
	}
	if err == nil && strings.TrimSpace(acc.Pin) == "" {
		acc.Pin = DefaultLibraryPin
		_ = db.Model(&acc).Update("pin", DefaultLibraryPin).Error
	}
	return &acc, err
}

func getStudentClassName(db *gorm.DB, classID uint) string {
	if classID == 0 {
		return "Unassigned"
	}
	var name string
	_ = db.Table("classes").Select("name").Where("id = ?", classID).Scan(&name).Error
	if strings.TrimSpace(name) == "" {
		return fmt.Sprintf("Class #%d", classID)
	}
	return name
}

// GetLibraryStats computes live top-level dashboard metrics.
func GetLibraryStats(db *gorm.DB) LibraryStats {
	var stats LibraryStats
	db.Model(&models.LibraryBook{}).Count(&stats.TotalBooks)

	var totalCopies struct{ Sum int64 }
	db.Model(&models.LibraryBook{}).Select("COALESCE(SUM(total_copies), 0) as sum").Scan(&totalCopies)
	stats.TotalCopies = totalCopies.Sum

	db.Model(&models.LibraryLoan{}).Where("status IN ?", []string{models.LoanStatusIssued, models.LoanStatusReturnPending}).Count(&stats.CurrentlyIssued)
	db.Model(&models.LibraryLoan{}).Where("status = ?", models.LoanStatusReturnPending).Count(&stats.PendingReturns)
	db.Model(&models.LibraryLoan{}).Where("status IN ? AND due_date < ?", []string{models.LoanStatusIssued, models.LoanStatusReturnPending}, time.Now()).Count(&stats.OverdueCount)

	var fineSum struct{ Sum float64 }
	db.Model(&models.LibraryLoan{}).Where("fine_status = ?", models.FineStatusPaid).Select("COALESCE(SUM(fine_amount), 0) as sum").Scan(&fineSum)
	stats.TotalFineCollected = fineSum.Sum

	return stats
}

// GetAllActiveIssuedBooks returns all active or return_pending loans with student class, roll, and name.
func GetAllActiveIssuedBooks(db *gorm.DB) []ActiveIssuedRow {
	var loans []models.LibraryLoan
	if err := db.Preload("Book").
		Where("status IN ?", []string{models.LoanStatusIssued, models.LoanStatusReturnPending}).
		Order("due_date ASC").
		Find(&loans).Error; err != nil {
		return nil
	}

	now := time.Now()
	rows := make([]ActiveIssuedRow, 0, len(loans))
	for _, l := range loans {
		var st models.Student
		_ = db.Preload("User").First(&st, l.StudentID).Error

		stName := "Unknown Student"
		if st.User != nil && st.User.Name != "" {
			stName = st.User.Name
		}
		className := getStudentClassName(db, st.ClassID)
		days, fine := calculateOverdue(l.DueDate, now)

		rows = append(rows, ActiveIssuedRow{
			LoanID:      l.ID,
			StudentName: stName,
			RollNumber:  st.RollNumber,
			ClassName:   className,
			BookTitle:   l.Book.Title,
			BookCode:    l.Book.BookCode,
			Category:    l.Book.Category,
			Status:      l.Status,
			IssuedAt:    l.IssuedAt,
			DueDate:     l.DueDate,
			DaysOverdue: days,
			LiveFine:    fine,
		})
	}
	return rows
}

// SearchLibraryBooks filters books by query (title/author/code) and category.
func SearchLibraryBooks(db *gorm.DB, query, category string) ([]models.LibraryBook, error) {
	tx := db.Model(&models.LibraryBook{})
	if cat := strings.TrimSpace(category); cat != "" && cat != "All" {
		tx = tx.Where("category = ?", cat)
	}
	if q := strings.TrimSpace(query); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		tx = tx.Where("LOWER(title) LIKE ? OR LOWER(author) LIKE ? OR LOWER(book_code) LIKE ?", like, like, like)
	}
	var books []models.LibraryBook
	err := tx.Order("category ASC, title ASC").Find(&books).Error
	return books, err
}

// AddLibraryBook inserts a new book into the catalog.
func AddLibraryBook(db *gorm.DB, code, title, author, category string, copies int, cost float64) error {
	code = strings.TrimSpace(strings.ToUpper(code))
	title = strings.TrimSpace(title)
	author = strings.TrimSpace(author)
	category = strings.TrimSpace(category)
	if code == "" || title == "" || author == "" || category == "" {
		return errors.New("book code, title, author, and category are required")
	}
	if copies < 1 {
		copies = 1
	}
	if cost < 50 {
		cost = 350
	}
	book := models.LibraryBook{
		BookCode:        code,
		Title:           title,
		Author:          author,
		Category:        category,
		TotalCopies:     copies,
		AvailableCopies: copies,
		ReplacementCost: cost,
	}
	return db.Create(&book).Error
}

func calculateOverdue(due time.Time, now time.Time) (int, float64) {
	if !now.After(due) {
		return 0, 0
	}
	days := int(math.Ceil(now.Sub(due).Hours() / 24.0))
	if days < 1 {
		days = 1
	}
	return days, float64(days) * DailyLateFineBDT
}

// GetStudentLibrarySummary returns student class, active loans, live overdue fines, unpaid fines, and reservations.
func GetStudentLibrarySummary(db *gorm.DB, studentID uint) (*StudentLibrarySummary, error) {
	var student models.Student
	if err := db.Preload("User").First(&student, studentID).Error; err != nil {
		return nil, errors.New("student not found")
	}

	_, _ = getOrCreateLibraryAccount(db, studentID)

	var loans []models.LibraryLoan
	if err := db.Preload("Book").Where("student_id = ?", studentID).Order("created_at DESC").Find(&loans).Error; err != nil {
		return nil, err
	}

	var reservations []models.LibraryReservation
	_ = db.Preload("Book").Where("student_id = ? AND status = ?", studentID, models.ReservationWaiting).Order("created_at DESC").Find(&reservations).Error

	now := time.Now()
	views := make([]LoanView, 0, len(loans))
	activeCount := 0
	unpaidFine := 0.0

	for _, l := range loans {
		v := LoanView{LibraryLoan: l}
		if l.Status == models.LoanStatusIssued || l.Status == models.LoanStatusReturnPending {
			activeCount++
			days, fine := calculateOverdue(l.DueDate, now)
			v.DaysOverdue = days
			v.LiveFine = fine
			unpaidFine += fine
		} else if l.FineStatus == models.FineStatusUnpaid {
			v.LiveFine = l.FineAmount
			unpaidFine += l.FineAmount
		}
		views = append(views, v)
	}

	name := ""
	if student.User != nil {
		name = student.User.Name
	}

	return &StudentLibrarySummary{
		StudentID:    student.ID,
		StudentName:  name,
		RollNumber:   student.RollNumber,
		ClassName:    getStudentClassName(db, student.ClassID),
		ActiveCount:  activeCount,
		UnpaidFine:   unpaidFine,
		Loans:        views,
		Reservations: reservations,
	}, nil
}

// IssueLibraryBook verifies 4-digit PIN, limits, duplicates, unpaid fines, and stock before issuing.
func IssueLibraryBook(db *gorm.DB, studentID, bookID uint, pin string, loanDays int) error {
	acc, err := getOrCreateLibraryAccount(db, studentID)
	if err != nil {
		return err
	}
	if strings.TrimSpace(pin) != acc.Pin {
		return errors.New("invalid 4-digit student PIN! Book issue blocked to prevent unauthorized borrowing")
	}

	summary, err := GetStudentLibrarySummary(db, studentID)
	if err != nil {
		return err
	}
	if summary.UnpaidFine > 0 {
		return fmt.Errorf("cannot issue book: student has %.0f BDT unpaid fine. Clear fine first", summary.UnpaidFine)
	}
	if summary.ActiveCount >= MaxActiveBooksPerStudent {
		return fmt.Errorf("max limit reached: student already has %d active books", MaxActiveBooksPerStudent)
	}

	var dupCount int64
	db.Model(&models.LibraryLoan{}).
		Where("student_id = ? AND book_id = ? AND status IN ?", studentID, bookID, []string{models.LoanStatusIssued, models.LoanStatusReturnPending}).
		Count(&dupCount)
	if dupCount > 0 {
		return errors.New("student already has a copy of this book")
	}

	var book models.LibraryBook
	if err := db.First(&book, bookID).Error; err != nil {
		return errors.New("book not found")
	}
	if book.AvailableCopies <= 0 {
		return errors.New("book is out of stock! Use the Reserve button to join the waitlist")
	}

	if loanDays == 0 {
		loanDays = 7
	}
	now := time.Now()
	loan := models.LibraryLoan{
		StudentID: studentID,
		BookID:    bookID,
		IssuedAt:  now,
		DueDate:   now.AddDate(0, 0, loanDays),
		Status:    models.LoanStatusIssued,
	}

	if err := db.Create(&loan).Error; err != nil {
		return err
	}
	if err := db.Model(&book).Update("available_copies", book.AvailableCopies-1).Error; err != nil {
		return err
	}

	_ = db.Model(&models.LibraryReservation{}).
		Where("student_id = ? AND book_id = ? AND status = ?", studentID, bookID, models.ReservationWaiting).
		Update("status", models.ReservationFulfilled).Error

	return nil
}

// RequestLibraryReturn lets a student request book return (waits for librarian to receive book and accept).
func RequestLibraryReturn(db *gorm.DB, loanID uint) error {
	var loan models.LibraryLoan
	if err := db.First(&loan, loanID).Error; err != nil {
		return errors.New("loan record not found")
	}
	if loan.Status != models.LoanStatusIssued {
		return errors.New("return can only be requested for currently issued books")
	}
	return db.Model(&loan).Update("status", models.LoanStatusReturnPending).Error
}

// AcceptLibraryReturn marks a book as returned after the librarian physically receives it.
func AcceptLibraryReturn(db *gorm.DB, loanID uint) (string, error) {
	var loan models.LibraryLoan
	if err := db.Preload("Book").First(&loan, loanID).Error; err != nil {
		return "", errors.New("loan record not found")
	}
	if loan.Status != models.LoanStatusIssued && loan.Status != models.LoanStatusReturnPending {
		return "", errors.New("this book is already returned or marked lost")
	}

	now := time.Now()
	days, fine := calculateOverdue(loan.DueDate, now)
	fineStatus := models.FineStatusNone
	if fine > 0 {
		fineStatus = models.FineStatusUnpaid
	}

	if err := db.Model(&loan).Updates(map[string]interface{}{
		"status":      models.LoanStatusReturned,
		"returned_at": &now,
		"fine_amount": fine,
		"fine_status": fineStatus,
	}).Error; err != nil {
		return "", err
	}

	_ = db.Model(&models.LibraryBook{}).Where("id = ?", loan.BookID).
		Update("available_copies", gorm.Expr("available_copies + 1")).Error

	msg := fmt.Sprintf("Librarian accepted return for '%s'!", loan.Book.Title)
	if fine > 0 {
		msg += fmt.Sprintf(" Overdue by %d day(s) — Fine: %.0f BDT added.", days, fine)
	}

	var nextRes models.LibraryReservation
	if err := db.Where("book_id = ? AND status = ?", loan.BookID, models.ReservationWaiting).Order("created_at ASC").First(&nextRes).Error; err == nil {
		var st models.Student
		if db.First(&st, nextRes.StudentID).Error == nil {
			msg += fmt.Sprintf(" 📌 Waitlist Alert: Reserved for Roll %s!", st.RollNumber)
		}
	}

	return msg, nil
}

// UpdateStudentLibraryPin updates a student's 4-digit library PIN.
func UpdateStudentLibraryPin(db *gorm.DB, studentID uint, newPin string) error {
	clean := strings.TrimSpace(newPin)
	if len(clean) != 4 {
		return errors.New("PIN must be exactly 4 digits")
	}
	for _, ch := range clean {
		if ch < '0' || ch > '9' {
			return errors.New("PIN must contain only numbers (0-9)")
		}
	}
	if _, err := getOrCreateLibraryAccount(db, studentID); err != nil {
		return err
	}
	return db.Model(&models.LibraryAccount{}).
		Where("student_id = ?", studentID).
		Update("pin", clean).Error
}

// RenewLibraryBook extends due date by 7 days if not overdue.
func RenewLibraryBook(db *gorm.DB, loanID uint) error {
	var loan models.LibraryLoan
	if err := db.First(&loan, loanID).Error; err != nil {
		return errors.New("loan record not found")
	}
	if loan.Status != models.LoanStatusIssued {
		return errors.New("only active issued books can be renewed")
	}
	if time.Now().After(loan.DueDate) {
		return errors.New("overdue books cannot be renewed; please return and pay fine")
	}
	return db.Model(&loan).Update("due_date", loan.DueDate.AddDate(0, 0, 7)).Error
}

// MarkLibraryBookLost marks a book lost, reduces total copies, and charges replacement cost as unpaid fine.
func MarkLibraryBookLost(db *gorm.DB, loanID uint) (float64, error) {
	var loan models.LibraryLoan
	if err := db.Preload("Book").First(&loan, loanID).Error; err != nil {
		return 0, errors.New("loan record not found")
	}
	if loan.Status != models.LoanStatusIssued && loan.Status != models.LoanStatusReturnPending {
		return 0, errors.New("only active loans can be marked lost")
	}

	cost := loan.Book.ReplacementCost
	if cost <= 0 {
		cost = 350
	}
	now := time.Now()
	if err := db.Model(&loan).Updates(map[string]interface{}{
		"status":      models.LoanStatusLost,
		"returned_at": &now,
		"fine_amount": cost,
		"fine_status": models.FineStatusUnpaid,
	}).Error; err != nil {
		return 0, err
	}

	if loan.Book.TotalCopies > 0 {
		_ = db.Model(&models.LibraryBook{}).Where("id = ?", loan.BookID).
			Update("total_copies", loan.Book.TotalCopies-1).Error
	}
	return cost, nil
}

// ReserveLibraryBook adds a student to the waitlist for an out-of-stock book.
func ReserveLibraryBook(db *gorm.DB, studentID, bookID uint) error {
	var book models.LibraryBook
	if err := db.First(&book, bookID).Error; err != nil {
		return errors.New("book not found")
	}
	if book.AvailableCopies > 0 {
		return errors.New("book is currently available — you can issue it directly")
	}

	var exists int64
	db.Model(&models.LibraryReservation{}).
		Where("student_id = ? AND book_id = ? AND status = ?", studentID, bookID, models.ReservationWaiting).
		Count(&exists)
	if exists > 0 {
		return errors.New("student already reserved this book")
	}

	return db.Create(&models.LibraryReservation{
		StudentID: studentID,
		BookID:    bookID,
		Status:    models.ReservationWaiting,
	}).Error
}

// PayStudentLibraryFines clears all unpaid library fines for a student with payment method & receipt.
func PayStudentLibraryFines(db *gorm.DB, studentID uint, method, receiptNo string) (float64, error) {
	var unpaid []models.LibraryLoan
	if err := db.Where("student_id = ? AND fine_status = ?", studentID, models.FineStatusUnpaid).Find(&unpaid).Error; err != nil {
		return 0, err
	}
	if len(unpaid) == 0 {
		return 0, errors.New("no finalized unpaid fines found (librarian must accept overdue return first)")
	}

	method = strings.TrimSpace(method)
	if method == "" {
		method = "Library Counter Cash"
	}
	receiptNo = strings.TrimSpace(receiptNo)
	if receiptNo == "" {
		receiptNo = fmt.Sprintf("LIB-%d", time.Now().Unix()%1000000)
	}

	total := 0.0
	for _, l := range unpaid {
		total += l.FineAmount
	}

	err := db.Model(&models.LibraryLoan{}).
		Where("student_id = ? AND fine_status = ?", studentID, models.FineStatusUnpaid).
		Updates(map[string]interface{}{
			"fine_status":    models.FineStatusPaid,
			"payment_method": method,
			"receipt_no":     receiptNo,
		}).Error

	return total, err
}