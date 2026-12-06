package handlers

import (
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

type StudyTrackerHandler struct {
	DB *gorm.DB
}

func NewStudyTrackerHandler(db *gorm.DB) *StudyTrackerHandler {
	_ = db.AutoMigrate(
		&models.StudyExamGoal{},
		&models.StudyTopic{},
		&models.StudyLog{},
	)
	return &StudyTrackerHandler{DB: db}
}

type SubjectProgress struct {
	Subject    string
	Total      int
	Completed  int
	Percentage int
}

// resolveUserID extracts logged-in user ID from Gin context
func (h *StudyTrackerHandler) resolveUserID(c *gin.Context) uint {
	if val, exists := c.Get("user_id"); exists {
		switch v := val.(type) {
		case uint:
			return v
		case int:
			return uint(v)
		case float64:
			return uint(v)
		}
	}
	return 1
}

// ServeTrackerPage renders the main Smart Study & Exam Readiness Tracker dashboard
func (h *StudyTrackerHandler) ServeTrackerPage(c *gin.Context) {
	userID := h.resolveUserID(c)
	subjectFilter := strings.TrimSpace(c.Query("subject"))

	// 1. Fetch active exam goal
	var goal models.StudyExamGoal
	hasGoal := h.DB.Where("user_id = ?", userID).Order("exam_date asc").First(&goal).Error == nil

	// 2. Fetch all topics for calculations
	var allTopics []models.StudyTopic
	h.DB.Where("user_id = ?", userID).Order("updated_at desc").Find(&allTopics)

	// Calculate overall readiness & subject-wise breakdown
	totalTopics := len(allTopics)
	completedTopics := 0
	inProgressTopics := 0
	subjectMap := make(map[string]*SubjectProgress)
	var weakTopics []models.StudyTopic

	for _, t := range allTopics {
		if _, ok := subjectMap[t.Subject]; !ok {
			subjectMap[t.Subject] = &SubjectProgress{Subject: t.Subject}
		}
		subjectMap[t.Subject].Total++

		if t.Status == "Revised" {
			completedTopics++
			subjectMap[t.Subject].Completed++
		} else if t.Status == "In Progress" {
			inProgressTopics++
		}

		// Collect Weak / Hard topics that are not yet Revised
		if t.Difficulty == "Weak" && t.Status != "Revised" {
			weakTopics = append(weakTopics, t)
		}
	}

	readinessPct := 0
	if totalTopics > 0 {
		weighted := float64(completedTopics) + (float64(inProgressTopics) * 0.5)
		readinessPct = int(math.Round((weighted / float64(totalTopics)) * 100))
	}

	var subjectBreakdown []SubjectProgress
	for _, sp := range subjectMap {
		if sp.Total > 0 {
			sp.Percentage = int(math.Round((float64(sp.Completed) / float64(sp.Total)) * 100))
		}
		subjectBreakdown = append(subjectBreakdown, *sp)
	}

	// Filter displayed topics if a subject filter is active
	var displayedTopics []models.StudyTopic
	for _, t := range allTopics {
		if subjectFilter == "" || strings.EqualFold(t.Subject, subjectFilter) {
			displayedTopics = append(displayedTopics, t)
		}
	}

	// 3. Countdown & Daily Target calculation
	daysLeft := 0
	dailyTarget := 0.0
	remainingTopics := totalTopics - completedTopics
	if hasGoal {
		hoursDiff := time.Until(goal.ExamDate).Hours()
		if hoursDiff > 0 {
			daysLeft = int(math.Ceil(hoursDiff / 24.0))
			if daysLeft > 0 && remainingTopics > 0 {
				dailyTarget = math.Round((float64(remainingTopics)/float64(daysLeft))*10) / 10
			}
		}
	}

	// 4. Fetch recent study logs & last 7 days total minutes
	var recentLogs []models.StudyLog
	h.DB.Where("user_id = ?", userID).Order("studied_at desc, id desc").Limit(10).Find(&recentLogs)

	sevenDaysAgo := time.Now().AddDate(0, 0, -7)
	var weeklyMins int64
	h.DB.Model(&models.StudyLog{}).
		Where("user_id = ? AND studied_at >= ?", userID, sevenDaysAgo).
		Select("COALESCE(SUM(duration_mins), 0)").
		Scan(&weeklyMins)

	weeklyHours := math.Round((float64(weeklyMins)/60.0)*10) / 10

	c.HTML(http.StatusOK, "study_tracker.html", gin.H{
		"Title":            "Smart Study & Exam Readiness Tracker",
		"HasGoal":          hasGoal,
		"Goal":             goal,
		"DaysLeft":         daysLeft,
		"DailyTarget":      dailyTarget,
		"ReadinessPct":     readinessPct,
		"TotalTopics":      totalTopics,
		"CompletedTopics":  completedTopics,
		"RemainingTopics":  remainingTopics,
		"WeakTopics":       weakTopics,
		"SubjectBreakdown": subjectBreakdown,
		"Topics":           displayedTopics,
		"SubjectFilter":    subjectFilter,
		"RecentLogs":       recentLogs,
		"WeeklyHours":      weeklyHours,
		"Success":          c.Query("success"),
		"Error":            c.Query("error"),
	})
}

// SaveExamGoalForm creates or updates the student's target exam countdown
func (h *StudyTrackerHandler) SaveExamGoalForm(c *gin.Context) {
	userID := h.resolveUserID(c)
	examName := strings.TrimSpace(c.PostForm("exam_name"))
	examDateStr := strings.TrimSpace(c.PostForm("exam_date"))

	if examName == "" || examDateStr == "" {
		c.Redirect(http.StatusSeeOther, "/study-tracker?error="+url.QueryEscape("Exam name and date are required"))
		return
	}

	parsedDate, err := time.Parse("2006-01-02", examDateStr)
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/study-tracker?error="+url.QueryEscape("Invalid exam date format"))
		return
	}

	var goal models.StudyExamGoal
	if err := h.DB.Where("user_id = ?", userID).First(&goal).Error; err == nil {
		goal.ExamName = examName
		goal.ExamDate = parsedDate
		if err := h.DB.Save(&goal).Error; err != nil {
			c.Redirect(http.StatusSeeOther, "/study-tracker?error="+url.QueryEscape("Failed to update exam goal: "+err.Error()))
			return
		}
	} else {
		if err := h.DB.Create(&models.StudyExamGoal{
			UserID:   userID,
			ExamName: examName,
			ExamDate: parsedDate,
		}).Error; err != nil {
			c.Redirect(http.StatusSeeOther, "/study-tracker?error="+url.QueryEscape("Failed to save exam goal: "+err.Error()))
			return
		}
	}

	c.Redirect(http.StatusSeeOther, "/study-tracker?success="+url.QueryEscape("Exam goal updated"))
}

// CreateTopicForm adds a new syllabus chapter/topic
func (h *StudyTrackerHandler) CreateTopicForm(c *gin.Context) {
	userID := h.resolveUserID(c)
	subject := strings.TrimSpace(c.PostForm("subject"))
	chapter := strings.TrimSpace(c.PostForm("chapter_name"))
	difficulty := strings.TrimSpace(c.PostForm("difficulty"))
	notes := strings.TrimSpace(c.PostForm("notes"))

	if subject == "" || chapter == "" {
		c.Redirect(http.StatusSeeOther, "/study-tracker?error="+url.QueryEscape("Subject and chapter name are required"))
		return
	}
	if difficulty == "" {
		difficulty = "Medium"
	}

	topic := models.StudyTopic{
		UserID:      userID,
		Subject:     subject,
		ChapterName: chapter,
		Status:      "Not Started",
		Difficulty:  difficulty,
		Notes:       notes,
	}

	if err := h.DB.Create(&topic).Error; err != nil {
		c.Redirect(http.StatusSeeOther, "/study-tracker?error="+url.QueryEscape("Failed to add topic: "+err.Error()))
		return
	}

	c.Redirect(http.StatusSeeOther, "/study-tracker?success="+url.QueryEscape("Topic added to syllabus"))
}

// UpdateTopicStatusForm updates completion status and difficulty level
func (h *StudyTrackerHandler) UpdateTopicStatusForm(c *gin.Context) {
	userID := h.resolveUserID(c)
	id, err := strconv.Atoi(c.PostForm("topic_id"))
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/study-tracker?error="+url.QueryEscape("Invalid topic ID"))
		return
	}

	var topic models.StudyTopic
	if err := h.DB.Where("id = ? AND user_id = ?", id, userID).First(&topic).Error; err != nil {
		c.Redirect(http.StatusSeeOther, "/study-tracker?error="+url.QueryEscape("Topic not found"))
		return
	}

	if status := strings.TrimSpace(c.PostForm("status")); status != "" {
		topic.Status = status
		if status == "Revised" {
			now := time.Now()
			topic.LastRevised = &now
		}
	}

	if diff := strings.TrimSpace(c.PostForm("difficulty")); diff != "" {
		topic.Difficulty = diff
	}

	if err := h.DB.Save(&topic).Error; err != nil {
		c.Redirect(http.StatusSeeOther, "/study-tracker?error="+url.QueryEscape("Failed to update topic: "+err.Error()))
		return
	}

	c.Redirect(http.StatusSeeOther, "/study-tracker?success="+url.QueryEscape("Progress updated"))
}

// DeleteTopicForm removes a topic from the tracker
func (h *StudyTrackerHandler) DeleteTopicForm(c *gin.Context) {
	userID := h.resolveUserID(c)
	id, err := strconv.Atoi(c.PostForm("topic_id"))
	if err != nil {
		c.Redirect(http.StatusSeeOther, "/study-tracker?error="+url.QueryEscape("Invalid topic ID"))
		return
	}

	h.DB.Where("id = ? AND user_id = ?", id, userID).Delete(&models.StudyTopic{})
	c.Redirect(http.StatusSeeOther, "/study-tracker?success="+url.QueryEscape("Topic removed"))
}

// LogStudySessionForm records a daily study session
func (h *StudyTrackerHandler) LogStudySessionForm(c *gin.Context) {
	userID := h.resolveUserID(c)
	subject := strings.TrimSpace(c.PostForm("subject"))
	mins, err := strconv.Atoi(c.PostForm("duration_mins"))
	note := strings.TrimSpace(c.PostForm("focus_note"))

	if subject == "" || err != nil || mins <= 0 {
		c.Redirect(http.StatusSeeOther, "/study-tracker?error="+url.QueryEscape("Enter valid subject and study minutes"))
		return
	}

	logEntry := models.StudyLog{
		UserID:       userID,
		Subject:      subject,
		DurationMins: mins,
		FocusNote:    note,
		StudiedAt:    time.Now(),
	}

	if err := h.DB.Create(&logEntry).Error; err != nil {
		c.Redirect(http.StatusSeeOther, "/study-tracker?error="+url.QueryEscape("Failed to log session: "+err.Error()))
		return
	}

	c.Redirect(http.StatusSeeOther, "/study-tracker?success="+url.QueryEscape("Study session logged"))
}