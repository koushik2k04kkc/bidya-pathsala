package services

import (
	"fmt"
	"strings"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

// StudentSearchResult represents lightweight student info for pickers and search.
type StudentSearchResult struct {
	ID         uint   `json:"id"`
	Name       string `json:"name"`
	RollNumber string `json:"roll_number"`
	ClassName  string `json:"class_name"`
}

// ForecastRepository provides data access methods needed for grade forecasting.
type ForecastRepository interface {
	GetStudent(studentID uint) (*models.Student, error)
	GetStudentByUserID(userID uint) (*models.Student, error)
	GetStudentResults(studentID uint, session string) ([]models.Result, error)
	GetClassSubjects(classID uint) ([]models.Subject, error)
	SearchStudents(search string, limit int) ([]StudentSearchResult, error)
}

// GORMForecastRepository implements ForecastRepository using GORM.
type GORMForecastRepository struct {
	db *gorm.DB
}

// NewGORMForecastRepository creates a new GORM-backed forecast repository.
func NewGORMForecastRepository(db *gorm.DB) *GORMForecastRepository {
	return &GORMForecastRepository{db: db}
}

// GetStudent fetches a student by ID preloading User and Class.
func (r *GORMForecastRepository) GetStudent(studentID uint) (*models.Student, error) {
	var student models.Student
	if err := r.db.Preload("User").Preload("Class").Where("id = ?", studentID).First(&student).Error; err != nil {
		return nil, err
	}
	return &student, nil
}

// GetStudentByUserID fetches a student by the associated UserID.
func (r *GORMForecastRepository) GetStudentByUserID(userID uint) (*models.Student, error) {
	var student models.Student
	if err := r.db.Preload("User").Preload("Class").Where("user_id = ?", userID).First(&student).Error; err != nil {
		return nil, err
	}
	return &student, nil
}

// GetStudentResults retrieves all results for a student within a specific academic session.
func (r *GORMForecastRepository) GetStudentResults(studentID uint, session string) ([]models.Result, error) {
	var results []models.Result
	query := r.db.Joins("JOIN exams ON exams.id = results.exam_id").
		Where("results.student_id = ?", studentID).
		Preload("Exam").
		Preload("Subject")

	if session != "" {
		query = query.Where("exams.session = ?", session)
	}

	if err := query.Find(&results).Error; err != nil {
		return nil, err
	}
	return results, nil
}

// GetClassSubjects retrieves all subjects registered for a class.
func (r *GORMForecastRepository) GetClassSubjects(classID uint) ([]models.Subject, error) {
	var subjects []models.Subject
	if err := r.db.Where("class_id = ?", classID).Find(&subjects).Error; err != nil {
		return nil, err
	}
	return subjects, nil
}

// SearchStudents searches for students by user name or roll number up to a limit.
func (r *GORMForecastRepository) SearchStudents(search string, limit int) ([]StudentSearchResult, error) {
	if limit <= 0 {
		limit = 20
	}

	var results []StudentSearchResult
	trimmed := strings.TrimSpace(search)

	query := r.db.Table("students").
		Select("students.id, users.name, students.roll_number, classes.name as class_name").
		Joins("JOIN users ON users.id = students.user_id").
		Joins("LEFT JOIN classes ON classes.id = students.class_id").
		Where("users.deleted_at IS NULL AND students.deleted_at IS NULL")

	if trimmed != "" {
		pattern := "%" + strings.ToLower(trimmed) + "%"
		query = query.Where("LOWER(users.name) LIKE ? OR LOWER(students.roll_number) LIKE ?", pattern, pattern)
	}

	if err := query.Limit(limit).Scan(&results).Error; err != nil {
		return nil, fmt.Errorf("failed to search students: %w", err)
	}
	return results, nil
}
