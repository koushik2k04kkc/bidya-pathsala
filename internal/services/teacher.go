package services

import (
	"errors"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type CreateTeacherInput struct {
	Name          string     `json:"name" binding:"required"`
	Email         string     `json:"email" binding:"required,email"`
	Password      string     `json:"password" binding:"required,min=6"`
	Phone         string     `json:"phone"`
	Qualification string     `json:"qualification"`
	JoinDate      *time.Time `json:"join_date"`
}

type UpdateTeacherInput struct {
	Name          *string    `json:"name"`
	Phone         *string    `json:"phone"`
	Qualification *string    `json:"qualification"`
	JoinDate      *time.Time `json:"join_date"`
	IsActive      *bool      `json:"is_active"`
}

type AssignSubjectInput struct {
	TeacherID uint `json:"teacher_id" binding:"required"`
	SubjectID uint `json:"subject_id" binding:"required"`
	ClassID   uint `json:"class_id" binding:"required"`
}

type TeacherService struct {
	db *gorm.DB
}

func NewTeacherService(db *gorm.DB) *TeacherService {
	return &TeacherService{db: db}
}

func (s *TeacherService) ListTeachers(search string) ([]models.Teacher, error) {
	var teachers []models.Teacher
	query := s.db.Preload("User").
		Preload("TeacherSubjects.Subject").
		Preload("TeacherSubjects.Class")

	if strings.TrimSpace(search) != "" {
		like := "%" + strings.TrimSpace(search) + "%"
		query = query.Joins("JOIN users ON users.id = teachers.user_id").
			Where("users.name ILIKE ? OR users.email ILIKE ? OR teachers.qualification ILIKE ?", like, like, like)
	}

	err := query.Order("teachers.id DESC").Find(&teachers).Error
	return teachers, err
}

func (s *TeacherService) GetTeacherByID(id uint) (*models.Teacher, error) {
	var teacher models.Teacher
	err := s.db.Preload("User").
		Preload("TeacherSubjects.Subject").
		Preload("TeacherSubjects.Class").
		First(&teacher, id).Error
	if err != nil {
		return nil, err
	}
	return &teacher, nil
}

func (s *TeacherService) CreateTeacher(input CreateTeacherInput) (*models.Teacher, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	joinDate := input.JoinDate
	if joinDate == nil {
		now := time.Now()
		joinDate = &now
	}

	var created models.Teacher
	err = s.db.Transaction(func(tx *gorm.DB) error {
		user := models.User{
			Name:         strings.TrimSpace(input.Name),
			Email:        strings.ToLower(strings.TrimSpace(input.Email)),
			PasswordHash: string(hashed),
			Role:         models.RoleTeacher,
			IsActive:     true,
		}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}

		created = models.Teacher{
			UserID:        user.ID,
			Phone:         strings.TrimSpace(input.Phone),
			Qualification: strings.TrimSpace(input.Qualification),
			JoinDate:      joinDate,
		}
		return tx.Create(&created).Error
	})
	if err != nil {
		return nil, err
	}

	return s.GetTeacherByID(created.ID)
}

func (s *TeacherService) UpdateTeacher(id uint, input UpdateTeacherInput) (*models.Teacher, error) {
	var teacher models.Teacher
	if err := s.db.Preload("User").First(&teacher, id).Error; err != nil {
		return nil, err
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		if input.Phone != nil {
			teacher.Phone = strings.TrimSpace(*input.Phone)
		}
		if input.Qualification != nil {
			teacher.Qualification = strings.TrimSpace(*input.Qualification)
		}
		if input.JoinDate != nil {
			teacher.JoinDate = input.JoinDate
		}
		if err := tx.Save(&teacher).Error; err != nil {
			return err
		}

		if teacher.User != nil {
			updates := map[string]interface{}{}
			if input.Name != nil {
				updates["name"] = strings.TrimSpace(*input.Name)
			}
			if input.IsActive != nil {
				updates["is_active"] = *input.IsActive
			}
			if len(updates) > 0 {
				return tx.Model(&models.User{}).Where("id = ?", teacher.UserID).Updates(updates).Error
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return s.GetTeacherByID(id)
}

func (s *TeacherService) DeleteTeacher(id uint) error {
	var teacher models.Teacher
	if err := s.db.First(&teacher, id).Error; err != nil {
		return err
	}
	if teacher.ID == 0 {
		return errors.New("teacher not found")
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.User{}).Where("id = ?", teacher.UserID).Update("is_active", false).Error; err != nil {
			return err
		}
		return tx.Delete(&teacher).Error
	})
}

func (s *TeacherService) AssignSubject(input AssignSubjectInput) (*models.TeacherSubject, error) {
	var existing models.TeacherSubject
	err := s.db.Where("teacher_id = ? AND subject_id = ? AND class_id = ?",
		input.TeacherID, input.SubjectID, input.ClassID).First(&existing).Error
	if err == nil {
		return &existing, errors.New("subject already assigned to this teacher for this class")
	}

	assignment := models.TeacherSubject{
		TeacherID: input.TeacherID,
		SubjectID: input.SubjectID,
		ClassID:   input.ClassID,
	}
	if err := s.db.Create(&assignment).Error; err != nil {
		return nil, err
	}
	s.db.Preload("Teacher.User").Preload("Subject").Preload("Class").First(&assignment, assignment.ID)
	return &assignment, nil
}

func (s *TeacherService) GetLookups() ([]models.Class, []models.Subject, error) {
	if s.db == nil {
		return []models.Class{}, []models.Subject{}, nil
	}
	var classes []models.Class
	if err := s.db.Order("name ASC").Find(&classes).Error; err != nil {
		return nil, nil, err
	}
	var subjects []models.Subject
	if err := s.db.Preload("Class").Order("name ASC").Find(&subjects).Error; err != nil {
		return nil, nil, err
	}
	return classes, subjects, nil
}