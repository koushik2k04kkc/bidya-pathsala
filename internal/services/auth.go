package services

import (
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/user/vidya-pathsala/internal/config"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/utils"
	"gorm.io/gorm"
)

type AuthService struct {
	db  *gorm.DB
	cfg *config.Config
}

func NewAuthService(db *gorm.DB, cfg *config.Config) *AuthService {
	return &AuthService{
		db:  db,
		cfg: cfg,
	}
}

// Login verifies credentials and returns a JWT token along with the user details.
func (s *AuthService) Login(email, password string) (string, *models.User, error) {
	trimmedEmail := strings.TrimSpace(strings.ToLower(email))

	var user models.User
	if err := s.db.Where("LOWER(email) = ? AND is_active = ?", trimmedEmail, true).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return "", nil, errors.New("invalid email or password")
		}
		return "", nil, fmt.Errorf("failed to find user: %w", err)
	}

	if err := utils.CheckPassword(user.PasswordHash, password); err != nil {
		return "", nil, errors.New("invalid email or password")
	}

	token, err := utils.GenerateToken(user.ID, user.Role, s.cfg.JWTSecret, s.cfg.JWTExpiryHours)
	if err != nil {
		return "", nil, fmt.Errorf("failed to generate token: %w", err)
	}

	return token, &user, nil
}

// Register creates a new user (used by admin or internal workflows).
func (s *AuthService) Register(name, email, password, role string) (*models.User, error) {
	trimmedEmail := strings.TrimSpace(strings.ToLower(email))

	var count int64
	s.db.Model(&models.User{}).Where("LOWER(email) = ?", trimmedEmail).Count(&count)
	if count > 0 {
		return nil, errors.New("a user with this email already exists")
	}

	hash, err := utils.HashPassword(password)
	if err != nil {
		return nil, fmt.Errorf("failed to hash password: %w", err)
	}

	user := models.User{
		Name:         strings.TrimSpace(name),
		Email:        trimmedEmail,
		PasswordHash: hash,
		Role:         role,
		IsActive:     true,
	}

	if err := s.db.Create(&user).Error; err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}

	return &user, nil
}

// GetUserByID retrieves an active user by their primary key.
func (s *AuthService) GetUserByID(userID uint) (*models.User, error) {
	var user models.User
	if err := s.db.Where("id = ? AND is_active = ?", userID, true).First(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

// SeedAdmin creates a default admin user if no admin currently exists.
func (s *AuthService) SeedAdmin(adminEmail, adminPassword string) error {
	var count int64
	if err := s.db.Model(&models.User{}).Where("role = ?", models.RoleAdmin).Count(&count).Error; err != nil {
		return fmt.Errorf("failed to check existing admin: %w", err)
	}

	if count > 0 {
		log.Println("Admin account already exists, skipping seed.")
		return nil
	}

	log.Printf("No admin account found. Creating default admin with email: %s\n", adminEmail)
	_, err := s.Register("System Administrator", adminEmail, adminPassword, models.RoleAdmin)
	if err != nil {
		return fmt.Errorf("failed to seed admin user: %w", err)
	}

	log.Println("Default admin user created successfully.")
	return nil
}
