package handlers

import (
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

type LostFoundHandler struct {
	DB *gorm.DB
}

func NewLostFoundHandler(db *gorm.DB) *LostFoundHandler {
	_ = db.AutoMigrate(&models.LostFoundItem{}, &models.ItemClaim{})
	return &LostFoundHandler{DB: db}
}

type AutoMatchPair struct {
	LostItem  models.LostFoundItem
	FoundItem models.LostFoundItem
	Score     int
	Reasons   []string
}

var lfStopWords = map[string]bool{
	"the": true, "a": true, "an": true, "in": true, "on": true, "at": true,
	"near": true, "of": true, "my": true, "with": true, "and": true, "or": true,
	"is": true, "was": true, "for": true, "to": true, "from": true, "lost": true, "found": true,
}

func tokenizeLF(text string) map[string]bool {
	tokens := make(map[string]bool)
	cleaned := strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			return unicode.ToLower(r)
		}
		return ' '
	}, text)
	for _, w := range strings.Fields(cleaned) {
		if len(w) >= 2 && !lfStopWords[w] {
			tokens[w] = true
		}
	}
	return tokens
}

func computeMatchScore(lost, found models.LostFoundItem) (int, []string) {
	score := 0
	var reasons []string

	if strings.EqualFold(strings.TrimSpace(lost.Category), strings.TrimSpace(found.Category)) {
		score += 35
		reasons = append(reasons, "Same category ("+lost.Category+")")
	}

	t1 := tokenizeLF(lost.Title + " " + lost.Description)
	t2 := tokenizeLF(found.Title + " " + found.Description)
	overlap := 0
	for k := range t1 {
		if t2[k] {
			overlap++
		}
	}
	minLen := len(t1)
	if len(t2) < minLen {
		minLen = len(t2)
	}
	if minLen > 0 && overlap > 0 {
		kwPts := int(math.Round((float64(overlap) / float64(minLen)) * 40.0))
		if kwPts > 40 {
			kwPts = 40
		}
		score += kwPts
		reasons = append(reasons, strconv.Itoa(overlap)+" matching keyword(s)")
	}

	loc1 := tokenizeLF(lost.Location)
	loc2 := tokenizeLF(found.Location)
	locMatch := false
	for k := range loc1 {
		if loc2[k] {
			locMatch = true
			break
		}
	}
	if locMatch || strings.EqualFold(strings.TrimSpace(lost.Location), strings.TrimSpace(found.Location)) {
		score += 25
		reasons = append(reasons, "Matching location")
	}

	return score, reasons
}

// ServeLostFoundPage renders Student/Staff View with Lost & Found tabs (/lost-found)
func (h *LostFoundHandler) ServeLostFoundPage(c *gin.Context) {
	tab := strings.TrimSpace(c.Query("tab"))
	if tab != "Found" && tab != "Lost" {
		tab = "Lost"
	}
	searchQuery := strings.TrimSpace(c.Query("q"))

	var items []models.LostFoundItem
	q := h.DB.Where("type = ?", tab).Order("reported_at DESC, id DESC")
	if searchQuery != "" {
		like := "%" + strings.ToLower(searchQuery) + "%"
		q = q.Where("LOWER(title) LIKE ? OR LOWER(location) LIKE ? OR LOWER(description) LIKE ?", like, like, like)
	}
	q.Find(&items)

	c.HTML(http.StatusOK, "lost_found.html", gin.H{
		"Title":       "Campus Lost & Found",
		"Items":       items,
		"Tab":         tab,
		"SearchQuery": searchQuery,
		"Success":     c.Query("success"),
		"Error":       c.Query("error"),
	})
}

// ServeLostFoundAdminPage renders Admin Auto-Match & Verification Desk (/lost-found/admin)
func (h *LostFoundHandler) ServeLostFoundAdminPage(c *gin.Context) {
	var allOpen []models.LostFoundItem
	h.DB.Where("status = ?", models.LFStatusOpen).Order("reported_at DESC").Find(&allOpen)

	var openLost, openFound []models.LostFoundItem
	for _, it := range allOpen {
		if it.Type == models.LFTypeLost {
			openLost = append(openLost, it)
		} else {
			openFound = append(openFound, it)
		}
	}

	var matches []AutoMatchPair
	for _, l := range openLost {
		for _, f := range openFound {
			sc, reasons := computeMatchScore(l, f)
			if sc >= 50 {
				matches = append(matches, AutoMatchPair{
					LostItem:  l,
					FoundItem: f,
					Score:     sc,
					Reasons:   reasons,
				})
			}
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		return matches[i].Score > matches[j].Score
	})

	var pendingClaims []models.ItemClaim
	h.DB.Preload("Item").Where("status = ?", models.LFClaimPending).Order("created_at DESC").Find(&pendingClaims)

	var allItems []models.LostFoundItem
	h.DB.Order("reported_at DESC, id DESC").Limit(50).Find(&allItems)

	var returnedCount int64
	h.DB.Model(&models.LostFoundItem{}).Where("status = ?", models.LFStatusReturned).Count(&returnedCount)

	c.HTML(http.StatusOK, "lost_found_admin.html", gin.H{
		"Title":          "Lost & Found Admin Desk",
		"Matches":        matches,
		"PendingClaims":  pendingClaims,
		"AllItems":       allItems,
		"OpenLostCount":  len(openLost),
		"OpenFoundCount": len(openFound),
		"MatchCount":     len(matches),
		"ReturnedCount":  returnedCount,
		"Success":        c.Query("success"),
		"Error":          c.Query("error"),
	})
}

func (h *LostFoundHandler) ReportItemForm(c *gin.Context) {
	itemType := strings.TrimSpace(c.PostForm("type"))
	if itemType != models.LFTypeLost && itemType != models.LFTypeFound {
		itemType = models.LFTypeLost
	}
	title := strings.TrimSpace(c.PostForm("title"))
	category := strings.TrimSpace(c.PostForm("category"))
	location := strings.TrimSpace(c.PostForm("location"))
	description := strings.TrimSpace(c.PostForm("description"))
	reporterName := strings.TrimSpace(c.PostForm("reporter_name"))
	reporterContact := strings.TrimSpace(c.PostForm("reporter_contact"))

	if title == "" || location == "" || reporterName == "" {
		c.Redirect(http.StatusSeeOther, "/lost-found?tab="+itemType+"&error="+url.QueryEscape("Title, location, and name are required"))
		return
	}
	if category == "" {
		category = "Other"
	}

	item := models.LostFoundItem{
		Type:            itemType,
		Title:           title,
		Category:        category,
		Location:        location,
		Description:     description,
		ReporterName:    reporterName,
		ReporterContact: reporterContact,
		Status:          models.LFStatusOpen,
		ReportedAt:      time.Now(),
	}
	h.DB.Create(&item)
	c.Redirect(http.StatusSeeOther, "/lost-found?tab="+itemType+"&success="+url.QueryEscape(itemType+" item reported successfully!"))
}

func (h *LostFoundHandler) SubmitClaimForm(c *gin.Context) {
	itemID64, err := strconv.ParseUint(c.PostForm("item_id"), 10, 64)
	if err != nil || itemID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/lost-found?error="+url.QueryEscape("Invalid item ID"))
		return
	}

	var item models.LostFoundItem
	if err := h.DB.First(&item, uint(itemID64)).Error; err != nil {
		c.Redirect(http.StatusSeeOther, "/lost-found?error="+url.QueryEscape("Item not found"))
		return
	}
	if item.Type != models.LFTypeFound {
		c.Redirect(http.StatusSeeOther, "/lost-found?error="+url.QueryEscape("Only Found items can be claimed"))
		return
	}

	name := strings.TrimSpace(c.PostForm("claimant_name"))
	phone := strings.TrimSpace(c.PostForm("claimant_phone"))
	proof := strings.TrimSpace(c.PostForm("proof_note"))
	if name == "" || proof == "" {
		c.Redirect(http.StatusSeeOther, "/lost-found?tab=Found&error="+url.QueryEscape("Name and ownership proof are required"))
		return
	}

	claim := models.ItemClaim{
		ItemID:        uint(itemID64),
		ClaimantName:  name,
		ClaimantPhone: phone,
		ProofNote:     proof,
		Status:        models.LFClaimPending,
	}
	h.DB.Create(&claim)
	c.Redirect(http.StatusSeeOther, "/lost-found?tab=Found&success="+url.QueryEscape("Claim submitted for admin verification!"))
}

func (h *LostFoundHandler) ReviewClaimForm(c *gin.Context) {
	claimID64, err := strconv.ParseUint(c.Param("claimId"), 10, 64)
	if err != nil || claimID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/lost-found/admin?error="+url.QueryEscape("Invalid claim ID"))
		return
	}
	action := strings.TrimSpace(c.PostForm("action"))

	var claim models.ItemClaim
	if err := h.DB.Preload("Item").First(&claim, uint(claimID64)).Error; err != nil {
		c.Redirect(http.StatusSeeOther, "/lost-found/admin?error="+url.QueryEscape("Claim not found"))
		return
	}
	if action == "approve" {
		claim.Status = models.LFClaimApproved
		h.DB.Save(&claim)

		// Mark the claimed Found item as Returned
		h.DB.Model(&models.LostFoundItem{}).Where("id = ?", claim.ItemID).Update("status", models.LFStatusReturned)

		// Also auto-return the best matching open Lost item (if score >= 50)
		if claim.Item != nil {
			var openLost []models.LostFoundItem
			h.DB.Where("type = ? AND status = ?", models.LFTypeLost, models.LFStatusOpen).Find(&openLost)
			bestID := uint(0)
			bestScore := 49
			for _, l := range openLost {
				sc, _ := computeMatchScore(l, *claim.Item)
				if sc > bestScore {
					bestScore = sc
					bestID = l.ID
				}
			}
			if bestID > 0 {
				h.DB.Model(&models.LostFoundItem{}).Where("id = ?", bestID).Update("status", models.LFStatusReturned)
			}
		}

		c.Redirect(http.StatusSeeOther, "/lost-found/admin?success="+url.QueryEscape("Claim approved & matching Lost/Found items marked as Returned!"))
		return
	}
	claim.Status = models.LFClaimRejected
	h.DB.Save(&claim)
	c.Redirect(http.StatusSeeOther, "/lost-found/admin?success="+url.QueryEscape("Claim rejected"))
}

// ApproveMatchForm marks both matched Lost and Found items as Returned together
func (h *LostFoundHandler) ApproveMatchForm(c *gin.Context) {
	lostID64, err1 := strconv.ParseUint(c.PostForm("lost_id"), 10, 64)
	foundID64, err2 := strconv.ParseUint(c.PostForm("found_id"), 10, 64)
	if err1 != nil || err2 != nil || lostID64 == 0 || foundID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/lost-found/admin?error="+url.QueryEscape("Invalid match pair"))
		return
	}

	h.DB.Model(&models.LostFoundItem{}).
		Where("id IN ?", []uint{uint(lostID64), uint(foundID64)}).
		Update("status", models.LFStatusReturned)

	c.Redirect(http.StatusSeeOther, "/lost-found/admin?success="+url.QueryEscape("Match approved! Both Lost & Found items marked as Returned."))
}

func (h *LostFoundHandler) MarkReturnedForm(c *gin.Context) {
	itemID64, err := strconv.ParseUint(c.Param("itemId"), 10, 64)
	if err != nil || itemID64 == 0 {
		c.Redirect(http.StatusSeeOther, "/lost-found/admin?error="+url.QueryEscape("Invalid item ID"))
		return
	}
	h.DB.Model(&models.LostFoundItem{}).Where("id = ?", uint(itemID64)).Update("status", models.LFStatusReturned)
	c.Redirect(http.StatusSeeOther, "/lost-found/admin?success="+url.QueryEscape("Item marked as Returned!"))
}