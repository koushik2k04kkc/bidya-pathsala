package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

const (
	DefaultCanteenMonthlyLimit = 2000.0
	DefaultCanteenPin          = "1234"
)

type CanteenCartItem struct {
	ItemID   uint `json:"item_id"`
	Quantity int  `json:"quantity"`
}

type StudentCanteenSummary struct {
	StudentID       uint                         `json:"student_id"`
	StudentName     string                       `json:"student_name"`
	RollNumber      string                       `json:"roll_number"`
	MonthlyLimit    float64                      `json:"monthly_limit"`
	UnpaidDue       float64                      `json:"unpaid_due"`
	RemainingCredit float64                      `json:"remaining_credit"`
	Orders          []models.CanteenOrder        `json:"orders"`
	Notifications   []models.CanteenNotification `json:"notifications"`
}

// InitCanteenStorage auto-migrates canteen tables and seeds default menu items if empty.
func InitCanteenStorage(db *gorm.DB) error {
	if err := db.AutoMigrate(
		&models.CanteenItem{},
		&models.CanteenAccount{},
		&models.CanteenOrder{},
		&models.CanteenNotification{},
	); err != nil {
		return err
	}

	var count int64
	db.Model(&models.CanteenItem{}).Count(&count)
	if count == 0 {
		defaults := []models.CanteenItem{
			{Name: "Singara", Category: "Snacks", Price: 15, Available: true},
			{Name: "Samosa", Category: "Snacks", Price: 20, Available: true},
			{Name: "Chicken Roll", Category: "Snacks", Price: 60, Available: true},
			{Name: "Club Sandwich", Category: "Meals", Price: 80, Available: true},
			{Name: "Mango Juice", Category: "Drinks", Price: 35, Available: true},
			{Name: "Mineral Water (500ml)", Category: "Drinks", Price: 20, Available: true},
		}
		_ = db.Create(&defaults).Error
	}
	return nil
}

// LookupStudentByQRorRoll resolves a student from a QR payload (e.g. "VP-1001" or "1001") or roll number.
func LookupStudentByQRorRoll(db *gorm.DB, code string) (*models.Student, error) {
	clean := strings.TrimSpace(code)
	if clean == "" {
		return nil, errors.New("please scan QR code or enter roll number")
	}

	rollCandidate := strings.TrimPrefix(strings.ToUpper(clean), "VP-")

	var student models.Student
	err := db.Preload("User").
		Where("roll_number = ? OR roll_number = ?", clean, rollCandidate).
		First(&student).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("student not found for this ID / QR code")
		}
		return nil, err
	}
	return &student, nil
}

func getOrCreateCanteenAccount(db *gorm.DB, studentID uint) (*models.CanteenAccount, error) {
	var acc models.CanteenAccount
	err := db.Where("student_id = ?", studentID).First(&acc).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		acc = models.CanteenAccount{
			StudentID:    studentID,
			MonthlyLimit: DefaultCanteenMonthlyLimit,
			Pin:          DefaultCanteenPin,
		}
		if createErr := db.Create(&acc).Error; createErr != nil {
			return nil, createErr
		}
		return &acc, nil
	}
	if err == nil && strings.TrimSpace(acc.Pin) == "" {
		acc.Pin = DefaultCanteenPin
		_ = db.Model(&acc).Update("pin", DefaultCanteenPin).Error
	}
	return &acc, err
}

func createParentNotification(db *gorm.DB, studentID uint, notifType, message string) {
	_ = db.Create(&models.CanteenNotification{
		StudentID: studentID,
		Type:      notifType,
		Message:   message,
	}).Error
}

// GetStudentCanteenSummary returns credit limit, unpaid due, remaining credit, order history, and parent notifications.
func GetStudentCanteenSummary(db *gorm.DB, studentID uint) (*StudentCanteenSummary, error) {
	var student models.Student
	if err := db.Preload("User").First(&student, studentID).Error; err != nil {
		return nil, errors.New("student not found")
	}

	acc, err := getOrCreateCanteenAccount(db, studentID)
	if err != nil {
		return nil, err
	}

	var orders []models.CanteenOrder
	if err := db.Where("student_id = ?", studentID).Order("created_at DESC").Find(&orders).Error; err != nil {
		return nil, err
	}

	var notifs []models.CanteenNotification
	_ = db.Where("student_id = ?", studentID).Order("created_at DESC").Limit(10).Find(&notifs).Error

	var unpaidDue float64
	for _, o := range orders {
		if o.Status == models.CanteenOrderUnpaid {
			unpaidDue += o.TotalAmount
		}
	}

	remaining := acc.MonthlyLimit - unpaidDue
	if remaining < 0 {
		remaining = 0
	}

	name := ""
	if student.User != nil {
		name = student.User.Name
	}

	return &StudentCanteenSummary{
		StudentID:       student.ID,
		StudentName:     name,
		RollNumber:      student.RollNumber,
		MonthlyLimit:    acc.MonthlyLimit,
		UnpaidDue:       unpaidDue,
		RemainingCredit: remaining,
		Orders:          orders,
		Notifications:   notifs,
	}, nil
}

// CheckoutCanteenOrder verifies the 4-digit PIN, checks the monthly credit limit, creates the order, and notifies the parent.
func CheckoutCanteenOrder(db *gorm.DB, studentID uint, pin string, cart []CanteenCartItem) (*models.CanteenOrder, error) {
	if len(cart) == 0 {
		return nil, errors.New("cart is empty")
	}

	acc, err := getOrCreateCanteenAccount(db, studentID)
	if err != nil {
		return nil, err
	}

	if strings.TrimSpace(pin) != acc.Pin {
		return nil, errors.New("invalid 4-digit student PIN! Purchase blocked to prevent unauthorized use")
	}

	summary, err := GetStudentCanteenSummary(db, studentID)
	if err != nil {
		return nil, err
	}

	var total float64
	parts := make([]string, 0, len(cart))

	for _, c := range cart {
		if c.Quantity <= 0 {
			continue
		}
		var item models.CanteenItem
		if err := db.First(&item, c.ItemID).Error; err != nil {
			return nil, fmt.Errorf("menu item %d not found", c.ItemID)
		}
		lineTotal := item.Price * float64(c.Quantity)
		total += lineTotal
		parts = append(parts, fmt.Sprintf("%s x%d (%.0f)", item.Name, c.Quantity, lineTotal))
	}

	if total <= 0 {
		return nil, errors.New("invalid order total")
	}

	if summary.UnpaidDue+total > summary.MonthlyLimit {
		createParentNotification(
			db,
			studentID,
			models.CanteenNotifAlert,
			fmt.Sprintf(
				"LIMIT REACHED: %s (Roll %s) tried to spend %.0f BDT, exceeding the %.0f BDT monthly limit (Current Due: %.0f BDT). Please clear due to resume canteen access.",
				summary.StudentName, summary.RollNumber, total, summary.MonthlyLimit, summary.UnpaidDue,
			),
		)
		return nil, fmt.Errorf(
			"monthly credit limit exceeded! Current due: %.0f BDT, Order: %.0f BDT, Limit: %.0f BDT. Parent has been notified",
			summary.UnpaidDue, total, summary.MonthlyLimit,
		)
	}

	itemsSummary := strings.Join(parts, ", ")
	order := &models.CanteenOrder{
		StudentID:    studentID,
		ItemsSummary: itemsSummary,
		TotalAmount:  total,
		Status:       models.CanteenOrderUnpaid,
	}
	if err := db.Create(order).Error; err != nil {
		return nil, err
	}

	newDue := summary.UnpaidDue + total
	createParentNotification(
		db,
		studentID,
		models.CanteenNotifInfo,
		fmt.Sprintf("Purchase Alert: %s bought %s (Total: %.0f BDT). Current Unpaid Due: %.0f / %.0f BDT.",
			summary.StudentName, itemsSummary, total, newDue, summary.MonthlyLimit),
	)

	if newDue >= summary.MonthlyLimit*0.8 {
		createParentNotification(
			db,
			studentID,
			models.CanteenNotifWarning,
			fmt.Sprintf("80%% Limit Warning: %s has used %.0f BDT out of %.0f BDT monthly canteen limit.",
				summary.StudentName, newDue, summary.MonthlyLimit),
		)
	}

	return order, nil
}

// PayStudentCanteenDue marks all unpaid orders as paid with payment method & receipt number, and notifies parent.
func PayStudentCanteenDue(db *gorm.DB, studentID uint, method, receiptNo string) (int64, float64, error) {
	var unpaid []models.CanteenOrder
	if err := db.Where("student_id = ? AND status = ?", studentID, models.CanteenOrderUnpaid).Find(&unpaid).Error; err != nil {
		return 0, 0, err
	}
	if len(unpaid) == 0 {
		return 0, 0, errors.New("no unpaid canteen due found for this student")
	}

	method = strings.TrimSpace(method)
	if method == "" {
		method = "School Counter Cash"
	}
	receiptNo = strings.TrimSpace(receiptNo)
	if receiptNo == "" {
		receiptNo = fmt.Sprintf("RCPT-%d", time.Now().Unix()%1000000)
	}

	var paidAmount float64
	for _, o := range unpaid {
		paidAmount += o.TotalAmount
	}

	now := time.Now()
	res := db.Model(&models.CanteenOrder{}).
		Where("student_id = ? AND status = ?", studentID, models.CanteenOrderUnpaid).
		Updates(map[string]interface{}{
			"status":         models.CanteenOrderPaid,
			"payment_method": method,
			"receipt_no":     receiptNo,
			"paid_at":        &now,
		})

	if res.Error == nil {
		createParentNotification(
			db,
			studentID,
			models.CanteenNotifInfo,
			fmt.Sprintf("Payment Confirmed: %.0f BDT cleared via %s (Receipt: %s). Monthly credit limit restored.",
				paidAmount, method, receiptNo),
		)
	}

	return res.RowsAffected, paidAmount, res.Error
}

// UpdateStudentCanteenLimit updates a student's monthly canteen credit limit.
func UpdateStudentCanteenLimit(db *gorm.DB, studentID uint, newLimit float64) error {
	if newLimit < 1 {
		return errors.New("monthly limit must be at least 1 BDT")
	}
	if _, err := getOrCreateCanteenAccount(db, studentID); err != nil {
		return err
	}
	return db.Model(&models.CanteenAccount{}).
		Where("student_id = ?", studentID).
		Update("monthly_limit", newLimit).Error
}

// UpdateStudentCanteenPin updates a student's 4-digit canteen security PIN.
func UpdateStudentCanteenPin(db *gorm.DB, studentID uint, newPin string) error {
	clean := strings.TrimSpace(newPin)
	if len(clean) != 4 {
		return errors.New("PIN must be exactly 4 digits")
	}
	for _, ch := range clean {
		if ch < '0' || ch > '9' {
			return errors.New("PIN must contain only numbers (0-9)")
		}
	}
	if _, err := getOrCreateCanteenAccount(db, studentID); err != nil {
		return err
	}
	return db.Model(&models.CanteenAccount{}).
		Where("student_id = ?", studentID).
		Update("pin", clean).Error
}