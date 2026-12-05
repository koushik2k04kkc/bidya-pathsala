package handlers

import (
	"fmt"
	"net/http"
	"net/url"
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

// ServeCanteenPage renders GET /canteen?code=1001&msg=...&err=...
func (h *CanteenHandler) ServeCanteenPage(c *gin.Context) {
	var items []models.CanteenItem
	_ = h.db.Where("available = ?", true).Order("category ASC, name ASC").Find(&items).Error

	code := c.Query("code")
	msg := c.Query("msg")
	errMsg := c.Query("err")

	var summary *services.StudentCanteenSummary
	if code != "" {
		student, err := services.LookupStudentByQRorRoll(h.db, code)
		if err != nil {
			if errMsg == "" {
				errMsg = err.Error()
			}
		} else {
			summary, err = services.GetStudentCanteenSummary(h.db, student.ID)
			if err != nil && errMsg == "" {
				errMsg = err.Error()
			}
		}
	}

	c.HTML(http.StatusOK, "canteen.html", gin.H{
		"Title":   "Smart Cashless Canteen - Bidya Pathsala",
		"Code":    code,
		"Menu":    items,
		"Student": summary,
		"Msg":     msg,
		"Err":     errMsg,
	})
}

// CheckoutForm handles POST /canteen/checkout
func (h *CanteenHandler) CheckoutForm(c *gin.Context) {
	code := c.PostForm("code")
	sid, err := strconv.ParseUint(c.PostForm("student_id"), 10, 64)
	if err != nil || sid == 0 {
		redirectCanteen(c, code, "", "Please scan or load a student first.")
		return
	}

	var menu []models.CanteenItem
	_ = h.db.Where("available = ?", true).Find(&menu).Error

	var cart []services.CanteenCartItem
	for _, item := range menu {
		qtyStr := c.PostForm(fmt.Sprintf("qty_%d", item.ID))
		qty, convErr := strconv.Atoi(qtyStr)
		if convErr == nil && qty > 0 {
			cart = append(cart, services.CanteenCartItem{
				ItemID:   item.ID,
				Quantity: qty,
			})
		}
	}

	if len(cart) == 0 {
		redirectCanteen(c, code, "", "Select at least 1 item quantity to checkout.")
		return
	}

	if _, err := services.CheckoutCanteenOrder(h.db, uint(sid), cart); err != nil {
		redirectCanteen(c, code, "", err.Error())
		return
	}

	redirectCanteen(c, code, "Order charged to student canteen account!", "")
}

// PayDueForm handles POST /canteen/pay
func (h *CanteenHandler) PayDueForm(c *gin.Context) {
	code := c.PostForm("code")
	sid, err := strconv.ParseUint(c.PostForm("student_id"), 10, 64)
	if err != nil || sid == 0 {
		redirectCanteen(c, code, "", "Invalid student.")
		return
	}

	_, amount, err := services.PayStudentCanteenDue(h.db, uint(sid))
	if err != nil {
		redirectCanteen(c, code, "", err.Error())
		return
	}

	redirectCanteen(c, code, fmt.Sprintf("Paid %.0f BDT! Credit limit restored.", amount), "")
}

// UpdateLimitForm handles POST /canteen/limit
func (h *CanteenHandler) UpdateLimitForm(c *gin.Context) {
	code := c.PostForm("code")
	sid, err := strconv.ParseUint(c.PostForm("student_id"), 10, 64)
	limit, lErr := strconv.ParseFloat(c.PostForm("monthly_limit"), 64)
	if err != nil || sid == 0 || lErr != nil {
		redirectCanteen(c, code, "", "Invalid student or limit value.")
		return
	}

	if err := services.UpdateStudentCanteenLimit(h.db, uint(sid), limit); err != nil {
		redirectCanteen(c, code, "", err.Error())
		return
	}

	redirectCanteen(c, code, "Monthly credit limit updated!", "")
}

func redirectCanteen(c *gin.Context, code, msg, errMsg string) {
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
	c.Redirect(http.StatusSeeOther, "/canteen?"+q.Encode())
}