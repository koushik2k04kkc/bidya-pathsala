package services

import (
	"errors"
	"strings"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

type QuestionBankService struct {
	db *gorm.DB
}

type CreateQuestionEntryRequest struct {
	EntryType    string
	Subject      string
	ExamType     string
	AcademicYear string
	Title        string
	Details      string
	ResourceURL  string
}

func NewQuestionBankService(db *gorm.DB) *QuestionBankService {
	return &QuestionBankService{db: db}
}

func (s *QuestionBankService) EnsureTable() error {
	return s.db.AutoMigrate(&models.QuestionEntry{})
}

func (s *QuestionBankService) ListEntries(entryType, subject string) ([]models.QuestionEntry, error) {
	if err := s.EnsureTable(); err != nil {
		return nil, err
	}

	query := s.db.Model(&models.QuestionEntry{})

	cleanType := strings.ToLower(strings.TrimSpace(entryType))
	if cleanType != "" && cleanType != "all" {
		query = query.Where("entry_type = ?", cleanType)
	}

	cleanSubject := strings.TrimSpace(subject)
	if cleanSubject != "" {
		query = query.Where("LOWER(subject) LIKE ?", "%"+strings.ToLower(cleanSubject)+"%")
	}

	var entries []models.QuestionEntry
	if err := query.Order("id DESC").Find(&entries).Error; err != nil {
		return nil, err
	}

	return entries, nil
}

func (s *QuestionBankService) CreateEntry(req CreateQuestionEntryRequest) (*models.QuestionEntry, error) {
	if err := s.EnsureTable(); err != nil {
		return nil, err
	}

	entryType := strings.ToLower(strings.TrimSpace(req.EntryType))
	if entryType == "" {
		entryType = "question"
	}
	if entryType != "question" && entryType != "suggestion" {
		return nil, errors.New("entry type must be question or suggestion")
	}

	subject := strings.TrimSpace(req.Subject)
	if subject == "" {
		return nil, errors.New("subject is required")
	}

	examType := strings.TrimSpace(req.ExamType)
	if examType == "" {
		examType = "Final Exam"
	}

	year := strings.TrimSpace(req.AcademicYear)
	if year == "" {
		return nil, errors.New("academic year is required")
	}

	title := strings.TrimSpace(req.Title)
	if title == "" {
		return nil, errors.New("title is required")
	}

	entry := &models.QuestionEntry{
		EntryType:    entryType,
		Subject:      subject,
		ExamType:     examType,
		AcademicYear: year,
		Title:        title,
		Details:      strings.TrimSpace(req.Details),
		ResourceURL:  strings.TrimSpace(req.ResourceURL),
	}

	if err := s.db.Create(entry).Error; err != nil {
		return nil, err
	}

	return entry, nil
}

func (s *QuestionBankService) DeleteEntry(id uint) error {
	if err := s.EnsureTable(); err != nil {
		return err
	}

	return s.db.Delete(&models.QuestionEntry{}, id).Error
}