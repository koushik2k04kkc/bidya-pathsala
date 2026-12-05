package services

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

type QuestionBankService struct {
	db *gorm.DB
}

type CreateQuestionEntryRequest struct {
	EntryType      string
	Subject        string
	Chapter        string
	ExamType       string
	AcademicYear   string
	AppearedYears  string
	Title          string
	Details        string
	ResourceURL    string
	SolutionText   string
	SolutionURL    string
	IsImportant    bool
	UploadedByRole string
}

type SuggestionItem struct {
	Entry   models.QuestionEntry
	Score   int
	Tag     string
	Reasons []string
}

type TopicStat struct {
	Chapter     string
	RepeatCount int
	YearsRange  string
}

type SuggestionReport struct {
	Subject     string
	TargetYear  int
	TopTopics   []TopicStat
	Suggestions []SuggestionItem
}

var yearRegex = regexp.MustCompile(`\b(19|20)\d{2}\b`)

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

	query := s.db.Model(&models.QuestionEntry{}).Where("status = ?", "approved")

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

func (s *QuestionBankService) ListPendingEntries() ([]models.QuestionEntry, error) {
	if err := s.EnsureTable(); err != nil {
		return nil, err
	}

	var entries []models.QuestionEntry
	if err := s.db.Where("status = ?", "pending").Order("id DESC").Find(&entries).Error; err != nil {
		return nil, err
	}
	return entries, nil
}

func (s *QuestionBankService) ApproveEntry(id uint) error {
	if err := s.EnsureTable(); err != nil {
		return err
	}
	return s.db.Model(&models.QuestionEntry{}).Where("id = ?", id).Update("status", "approved").Error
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

	appearedYears := strings.TrimSpace(req.AppearedYears)
	if appearedYears == "" {
		appearedYears = fmt.Sprintf("%s %s", examType, year)
	}

	role := strings.ToLower(strings.TrimSpace(req.UploadedByRole))
	if role != "student" {
		role = "teacher"
	}

	status := "approved"
	if role == "student" {
		status = "pending"
	}

	entry := &models.QuestionEntry{
		EntryType:      entryType,
		Subject:        subject,
		Chapter:        strings.TrimSpace(req.Chapter),
		ExamType:       examType,
		AcademicYear:   year,
		AppearedYears:  appearedYears,
		Title:          title,
		Details:        strings.TrimSpace(req.Details),
		ResourceURL:    strings.TrimSpace(req.ResourceURL),
		SolutionText:   strings.TrimSpace(req.SolutionText),
		SolutionURL:    strings.TrimSpace(req.SolutionURL),
		IsImportant:    req.IsImportant,
		Status:         status,
		UploadedByRole: role,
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

func (s *QuestionBankService) GenerateSuggestions(subject string, targetYear int) (*SuggestionReport, error) {
	if err := s.EnsureTable(); err != nil {
		return nil, err
	}

	cleanSubject := strings.TrimSpace(subject)
	if cleanSubject == "" {
		return nil, errors.New("subject is required for suggestions")
	}
	if targetYear <= 0 {
		targetYear = time.Now().Year()
	}

	var entries []models.QuestionEntry
	err := s.db.Where("status = ? AND LOWER(subject) LIKE ?", "approved", "%"+strings.ToLower(cleanSubject)+"%").
		Find(&entries).Error
	if err != nil {
		return nil, err
	}

	type topicAgg struct {
		count   int
		minYear int
		maxYear int
	}
	topicMap := make(map[string]*topicAgg)
	var items []SuggestionItem

	for _, e := range entries {
		years := extractYears(e.AppearedYears + " " + e.AcademicYear)
		freq := len(years)
		if freq == 0 {
			freq = 1
		}

		score := freq * 20
		var reasons []string
		if freq > 1 {
			reasons = append(reasons, fmt.Sprintf("Repeated %d times", freq))
		}

		// Gap bonus: skipped in targetYear - 1
		prevYear := targetYear - 1
		if !containsInt(years, prevYear) {
			score += 25
			reasons = append(reasons, fmt.Sprintf("Skipped in %d", prevYear))
		}

		// Teacher priority bonus
		if e.IsImportant {
			score += 30
			reasons = append(reasons, "Teacher Pick")
		}

		tag := "Backup"
		if score >= 65 {
			tag = "Hot / Must-Read"
		} else if score >= 40 {
			tag = "High Chance"
		}

		items = append(items, SuggestionItem{
			Entry:   e,
			Score:   score,
			Tag:     tag,
			Reasons: reasons,
		})

		// Topic-level aggregation
		chapter := strings.TrimSpace(e.Chapter)
		if chapter == "" {
			chapter = "General"
		}
		agg, ok := topicMap[chapter]
		if !ok {
			agg = &topicAgg{minYear: 9999, maxYear: 0}
			topicMap[chapter] = agg
		}
		agg.count += freq
		for _, y := range years {
			if y < agg.minYear {
				agg.minYear = y
			}
			if y > agg.maxYear {
				agg.maxYear = y
			}
		}
	}

	sort.Slice(items, func(i, j int) bool {
		return items[i].Score > items[j].Score
	})

	var topTopics []TopicStat
	for ch, agg := range topicMap {
		yrRange := ""
		if agg.minYear <= agg.maxYear {
			if agg.minYear == agg.maxYear {
				yrRange = strconv.Itoa(agg.minYear)
			} else {
				yrRange = fmt.Sprintf("%d–%d", agg.minYear, agg.maxYear)
			}
		}
		topTopics = append(topTopics, TopicStat{
			Chapter:     ch,
			RepeatCount: agg.count,
			YearsRange:  yrRange,
		})
	}
	sort.Slice(topTopics, func(i, j int) bool {
		return topTopics[i].RepeatCount > topTopics[j].RepeatCount
	})
	if len(topTopics) > 5 {
		topTopics = topTopics[:5]
	}

	return &SuggestionReport{
		Subject:     cleanSubject,
		TargetYear:  targetYear,
		TopTopics:   topTopics,
		Suggestions: items,
	}, nil
}

func (s *QuestionBankService) GenerateAIHint(id uint) (string, error) {
	if err := s.EnsureTable(); err != nil {
		return "", err
	}

	var entry models.QuestionEntry
	if err := s.db.First(&entry, id).Error; err != nil {
		return "", errors.New("question not found")
	}

	// Return cached solution/hint if already present
	if strings.TrimSpace(entry.SolutionText) != "" {
		return entry.SolutionText, nil
	}

	apiKey := strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	if apiKey == "" {
		return "", errors.New("GEMINI_API_KEY is not configured in .env")
	}

	prompt := fmt.Sprintf(
		"You are a concise school exam tutor. Give a short 2-3 line solution hint (key formula or core idea only, no long essay) for this question.\n"+
			"IMPORTANT: Return ONLY clean plain text. Do NOT use Markdown (no **, *, or #) and do NOT use LaTeX (no $, \\frac, \\text, or backslashes). Write formulas in simple readable text like 'P(Event) = Favorable / Total' or 'v = u + at'.\n\n"+
			"Subject: %s\nChapter: %s\nQuestion: %s\nDetails: %s",
		entry.Subject, entry.Chapter, entry.Title, entry.Details,
	)

	payload := map[string]interface{}{
		"contents": []map[string]interface{}{
			{
				"parts": []map[string]string{
					{"text": prompt},
				},
			},
		},
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	// Try fast lite model first, fallback to flash-latest with auto-retry on 503/429
	modelsToTry := []string{"gemini-flash-lite-latest", "gemini-flash-latest"}
	client := &http.Client{Timeout: 60 * time.Second}

	var lastErr error
	for _, model := range modelsToTry {
		endpoint := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent?key=%s", model, apiKey)

		for attempt := 1; attempt <= 2; attempt++ {
			resp, err := client.Post(endpoint, "application/json", bytes.NewBuffer(bodyBytes))
			if err != nil {
				lastErr = fmt.Errorf("failed to reach Gemini API: %v", err)
				time.Sleep(2 * time.Second)
				continue
			}

			if resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusTooManyRequests {
				resp.Body.Close()
				lastErr = fmt.Errorf("Gemini API returned status %d", resp.StatusCode)
				time.Sleep(2 * time.Second)
				continue
			}

			if resp.StatusCode != http.StatusOK {
				resp.Body.Close()
				lastErr = fmt.Errorf("Gemini API returned status %d", resp.StatusCode)
				break
			}

			var result struct {
				Candidates []struct {
					Content struct {
						Parts []struct {
							Text string `json:"text"`
						} `json:"parts"`
					} `json:"content"`
				} `json:"candidates"`
			}

			decodeErr := json.NewDecoder(resp.Body).Decode(&result)
			resp.Body.Close()
			if decodeErr != nil {
				return "", decodeErr
			}

			if len(result.Candidates) == 0 || len(result.Candidates[0].Content.Parts) == 0 {
				return "", errors.New("no hint generated by AI")
			}

			hint := strings.TrimSpace(result.Candidates[0].Content.Parts[0].Text)
			hint = strings.ReplaceAll(hint, "**", "")
			hint = strings.ReplaceAll(hint, "$", "")
			if hint == "" {
				return "", errors.New("empty hint returned by AI")
			}

			// Cache in database
			s.db.Model(&entry).Update("solution_text", hint)
			return hint, nil
		}
	}

	if lastErr != nil {
		return "", lastErr
	}
	return "", errors.New("failed to generate AI hint")
}

func extractYears(text string) []int {
	matches := yearRegex.FindAllString(text, -1)
	seen := make(map[int]bool)
	var years []int
	for _, m := range matches {
		y, err := strconv.Atoi(m)
		if err == nil && !seen[y] {
			seen[y] = true
			years = append(years, y)
		}
	}
	return years
}

func containsInt(slice []int, val int) bool {
	for _, v := range slice {
		if v == val {
			return true
		}
	}
	return false
}