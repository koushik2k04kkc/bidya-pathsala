package handlers

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"github.com/user/vidya-pathsala/internal/services"
	"gorm.io/gorm"
)

type CanteenHandler struct {
	db *gorm.DB
}

func NewCanteenHandler(db *gorm.DB) *CanteenHandler {
	_ = services.InitCanteenStorage(db)
	return &CanteenHandler{db: db}
}

// ServeCanteenPage renders GET /canteen
func (h *CanteenHandler) ServeCanteenPage(c *gin.Context) {
	c.HTML(http.StatusOK, "canteen.html", gin.H{
		"Title": "Smart Cashless Canteen - Bidya Pathsala",
	})
}

// ListMenu handles GET /api/canteen/menu
func (h *CanteenHandler) ListMenu(c *gin.Context) {
	var items []models.CanteenItem
	if err := h.db.Where("available = ?", true).Order("category ASC, name ASC").Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load canteen menu"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// LookupStudent handles GET /api/canteen/lookup?code=1001
func (h *CanteenHandler) LookupStudent(c *gin.Context) {
	code := c.Query("code")
	student, err := services.LookupStudentByQRorRoll(h.db, code)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	summary, err := services.GetStudentCanteenSummary(h.db, student.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, summary)
}

// GetStudentSummary handles GET /api/canteen/student/:id
func (h *CanteenHandler) GetStudentSummary(c *gin.Context) {
	sid, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || sid == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
		return
	}
	summary, err := services.GetStudentCanteenSummary(h.db, uint(sid))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, summary)
}

type canteenCheckoutRequest struct {
	StudentID uint                       `json:"student_id" binding:"required"`
	Items     []services.CanteenCartItem `json:"items" binding:"required"`
}

// Checkout handles POST /api/canteen/checkout
func (h *CanteenHandler) Checkout(c *gin.Context) {
	var req canteenCheckoutRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student_id and items are required"})
		return
	}
	order, err := services.CheckoutCanteenOrder(h.db, req.StudentID, req.Items)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"message": "order charged to student canteen account",
		"order":   order,
	})
}

type payDueRequest struct {
	StudentID uint `json:"student_id" binding:"required"`
}

// PayDue handles POST /api/canteen/pay
func (h *CanteenHandler) PayDue(c *gin.Context) {
	var req payDueRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student_id is required"})
		return
	}
	count, amount, err := services.PayStudentCanteenDue(h.db, req.StudentID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"message":     "canteen due cleared and credit limit restored",
		"orders_paid": count,
		"amount_paid": amount,
	})
}

type updateLimitRequest struct {
	StudentID    uint    `json:"student_id" binding:"required"`
	MonthlyLimit float64 `json:"monthly_limit" binding:"required"`
}

// UpdateLimit handles POST /api/canteen/limit
func (h *CanteenHandler) UpdateLimit(c *gin.Context) {
	var req updateLimitRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "student_id and monthly_limit are required"})
		return
	}
	if err := services.UpdateStudentCanteenLimit(h.db, req.StudentID, req.MonthlyLimit); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "monthly credit limit updated"})
}