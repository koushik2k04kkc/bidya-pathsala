package services

import (
	"errors"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type StudentFilter struct {
	ClassID   uint
	SectionID uint
	Search    string
}

type CreateStudentInput struct {
	Name          string     `json:"name" binding:"required"`
	Email         string     `json:"email" binding:"required,email"`
	Password      string     `json:"password" binding:"required,min=6"`
	RollNumber    string     `json:"roll_number" binding:"required"`
	ClassID       uint       `json:"class_id" binding:"required"`
	SectionID     uint       `json:"section_id" binding:"required"`
	DOB           *time.Time `json:"dob"`
	Gender        string     `json:"gender"`
	Address       string     `json:"address"`
	GuardianName  string     `json:"guardian_name"`
	GuardianPhone string     `json:"guardian_phone"`
	GuardianEmail string     `json:"guardian_email"`
}

type UpdateStudentInput struct {
	Name          *string    `json:"name"`
	RollNumber    *string    `json:"roll_number"`
	ClassID       *uint      `json:"class_id"`
	SectionID     *uint      `json:"section_id"`
	DOB           *time.Time `json:"dob"`
	Gender        *string    `json:"gender"`
	Address       *string    `json:"address"`
	GuardianName  *string    `json:"guardian_name"`
	GuardianPhone *string    `json:"guardian_phone"`
	GuardianEmail *string    `json:"guardian_email"`
	IsActive      *bool      `json:"is_active"`
}

type StudentService struct {
	db *gorm.DB
}

func NewStudentService(db *gorm.DB) *StudentService {
	return &StudentService{db: db}
}

func (s *StudentService) ListStudents(filter StudentFilter) ([]models.Student, error) {
	var students []models.Student
	query := s.db.Preload("User").Preload("Class").Preload("Section")

	if filter.ClassID > 0 {
		query = query.Where("students.class_id = ?", filter.ClassID)
	}
	if filter.SectionID > 0 {
		query = query.Where("students.section_id = ?", filter.SectionID)
	}
	if strings.TrimSpace(filter.Search) != "" {
		like := "%" + strings.TrimSpace(filter.Search) + "%"
		query = query.Joins("JOIN users ON users.id = students.user_id").
			Where("users.name ILIKE ? OR students.roll_number ILIKE ? OR users.email ILIKE ?", like, like, like)
	}

	err := query.Order("students.id DESC").Find(&students).Error
	return students, err
}

func (s *StudentService) GetStudentByID(id uint) (*models.Student, error) {
	var student models.Student
	err := s.db.Preload("User").Preload("Class").Preload("Section").First(&student, id).Error
	if err != nil {
		return nil, err
	}
	return &student, nil
}

func (s *StudentService) CreateStudent(input CreateStudentInput) (*models.Student, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	var created models.Student

	err = s.db.Transaction(func(tx *gorm.DB) error {
		user := models.User{
			Name:         strings.TrimSpace(input.Name),
			Email:        strings.ToLower(strings.TrimSpace(input.Email)),
			PasswordHash: string(hashed),
			Role:         models.RoleStudent,
			IsActive:     true,
		}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}

		created = models.Student{
			UserID:        user.ID,
			RollNumber:    strings.TrimSpace(input.RollNumber),
			ClassID:       input.ClassID,
			SectionID:     input.SectionID,
			DOB:           input.DOB,
			Gender:        input.Gender,
			Address:       input.Address,
			GuardianName:  input.GuardianName,
			GuardianPhone: input.GuardianPhone,
			GuardianEmail: input.GuardianEmail,
			AdmissionDate: &now,
		}
		if err := tx.Create(&created).Error; err != nil {
			return err
		}
		if err := tx.Create(&models.StudentQR{
			StudentID: created.ID,
			Version:   1,
		}).Error; err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return s.GetStudentByID(created.ID)
}

func (s *StudentService) UpdateStudent(id uint, input UpdateStudentInput) (*models.Student, error) {
	var student models.Student
	if err := s.db.Preload("User").First(&student, id).Error; err != nil {
		return nil, err
	}

	err := s.db.Transaction(func(tx *gorm.DB) error {
		if input.RollNumber != nil {
			student.RollNumber = strings.TrimSpace(*input.RollNumber)
		}
		if input.ClassID != nil {
			student.ClassID = *input.ClassID
		}
		if input.SectionID != nil {
			student.SectionID = *input.SectionID
		}
		if input.DOB != nil {
			student.DOB = input.DOB
		}
		if input.Gender != nil {
			student.Gender = *input.Gender
		}
		if input.Address != nil {
			student.Address = *input.Address
		}
		if input.GuardianName != nil {
			student.GuardianName = *input.GuardianName
		}
		if input.GuardianPhone != nil {
			student.GuardianPhone = *input.GuardianPhone
		}
		if input.GuardianEmail != nil {
			student.GuardianEmail = *input.GuardianEmail
		}

		if err := tx.Save(&student).Error; err != nil {
			return err
		}

		if student.User != nil {
			userUpdates := map[string]interface{}{}
			if input.Name != nil {
				userUpdates["name"] = strings.TrimSpace(*input.Name)
			}
			if input.IsActive != nil {
				userUpdates["is_active"] = *input.IsActive
			}
			if len(userUpdates) > 0 {
				if err := tx.Model(&models.User{}).Where("id = ?", student.UserID).Updates(userUpdates).Error; err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return s.GetStudentByID(id)
}

func (s *StudentService) DeleteStudent(id uint) error {
	var student models.Student
	if err := s.db.First(&student, id).Error; err != nil {
		return err
	}
	if student.ID == 0 {
		return errors.New("student not found")
	}

	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&models.User{}).Where("id = ?", student.UserID).Update("is_active", false).Error; err != nil {
			return err
		}
		return tx.Delete(&student).Error
	})
}

func (s *StudentService) GetLookups() ([]models.Class, error) {
	if s.db == nil {
		return []models.Class{}, nil
	}
	var classes []models.Class
	err := s.db.Preload("Sections").Order("name ASC").Find(&classes).Error
	return classes, err
}