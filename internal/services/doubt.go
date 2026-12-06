package services

import (
	"errors"
	"fmt"
	"strings"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

type DoubtStats struct {
	TotalDoubts     int64
	OpenDoubts      int64
	AnsweredDoubts  int64
	ResolvedDoubts  int64
	TotalSameDoubts int64
}

type DoubtCardView struct {
	models.DoubtPost
	DisplayAuthor string
	DisplayMeta   string
	AcceptedReply *models.DoubtReply
	ReplyCount    int
}

// InitDoubtStorage auto-migrates doubt board tables.
func InitDoubtStorage(db *gorm.DB) error {
	return db.AutoMigrate(
		&models.DoubtPost{},
		&models.DoubtReply{},
	)
}

func resolveStudentIdentity(db *gorm.DB, code string) (*models.Student, string, string, string, error) {
	clean := strings.TrimSpace(code)
	if clean == "" {
		return nil, "", "", "", errors.New("enter student roll number or QR code")
	}
	st, err := LookupStudentByQRorRoll(db, clean)
	if err != nil {
		return nil, "", "", "", errors.New("student not found for roll/QR: " + clean)
	}
	name := "Student"
	if st.User != nil && strings.TrimSpace(st.User.Name) != "" {
		name = st.User.Name
	}
	className := getStudentClassName(db, st.ClassID)
	return st, name, st.RollNumber, className, nil
}

// GetDoubtStats computes summary counts across all doubts.
func GetDoubtStats(db *gorm.DB) DoubtStats {
	var stats DoubtStats
	db.Model(&models.DoubtPost{}).Count(&stats.TotalDoubts)
	db.Model(&models.DoubtPost{}).Where("status = ?", models.DoubtStatusOpen).Count(&stats.OpenDoubts)
	db.Model(&models.DoubtPost{}).Where("status = ?", models.DoubtStatusAnswered).Count(&stats.AnsweredDoubts)
	db.Model(&models.DoubtPost{}).Where("status = ?", models.DoubtStatusResolved).Count(&stats.ResolvedDoubts)

	var sumRes struct{ Sum int64 }
	db.Model(&models.DoubtPost{}).Select("COALESCE(SUM(same_doubt_count), 0) as sum").Scan(&sumRes)
	stats.TotalSameDoubts = sumRes.Sum
	return stats
}

// FindSimilarDoubts returns up to 4 existing doubts matching subject, chapter, or keyword to reduce duplicates.
func FindSimilarDoubts(db *gorm.DB, subject, chapter, keyword string) []models.DoubtPost {
	subj := strings.TrimSpace(subject)
	chap := strings.TrimSpace(chapter)
	kw := strings.ToLower(strings.TrimSpace(keyword))

	if subj == "" && chap == "" && kw == "" {
		return nil
	}

	conds := []string{}
	args := []interface{}{}

	if subj != "" {
		conds = append(conds, "LOWER(subject) LIKE ?")
		args = append(args, "%"+strings.ToLower(subj)+"%")
	}
	if chap != "" {
		conds = append(conds, "LOWER(chapter) LIKE ?")
		args = append(args, "%"+strings.ToLower(chap)+"%")
	}
	if kw != "" {
		conds = append(conds, "(LOWER(title) LIKE ? OR LOWER(body) LIKE ?)")
		args = append(args, "%"+kw+"%", "%"+kw+"%")
	}

	tx := db.Model(&models.DoubtPost{})
	if len(conds) > 0 {
		tx = tx.Where("("+strings.Join(conds, " OR ")+")", args...)
	}

	var list []models.DoubtPost
	_ = tx.Order("same_doubt_count DESC, created_at DESC").Limit(4).Find(&list).Error
	return list
}

// ListDoubts returns filtered doubts formatted for either student view or teacher view.
func ListDoubts(db *gorm.DB, subject, statusFilter, query string, isTeacherView bool) []DoubtCardView {
	tx := db.Preload("Replies", func(d *gorm.DB) *gorm.DB {
		return d.Order("is_accepted DESC, created_at ASC")
	}).Model(&models.DoubtPost{})

	if s := strings.TrimSpace(subject); s != "" && s != "All" {
		tx = tx.Where("subject = ?", s)
	}
	if st := strings.TrimSpace(statusFilter); st != "" && st != "All" {
		if st == "unanswered" {
			tx = tx.Where("status = ?", models.DoubtStatusOpen)
		} else {
			tx = tx.Where("status = ?", st)
		}
	}
	if q := strings.ToLower(strings.TrimSpace(query)); q != "" {
		like := "%" + q + "%"
		tx = tx.Where("LOWER(title) LIKE ? OR LOWER(body) LIKE ? OR LOWER(chapter) LIKE ? OR LOWER(subject) LIKE ?", like, like, like, like)
	}

	var posts []models.DoubtPost
	if err := tx.Order("same_doubt_count DESC, created_at DESC").Find(&posts).Error; err != nil {
		return nil
	}

	views := make([]DoubtCardView, 0, len(posts))
	for _, p := range posts {
		v := DoubtCardView{
			DoubtPost:  p,
			ReplyCount: len(p.Replies),
		}

		for i := range p.Replies {
			if p.Replies[i].IsAccepted {
				repCopy := p.Replies[i]
				v.AcceptedReply = &repCopy
				break
			}
		}

		if p.IsAnonymous && !isTeacherView {
			v.DisplayAuthor = "Anonymous Student"
			v.DisplayMeta = p.ClassName
		} else if p.IsAnonymous && isTeacherView {
			v.DisplayAuthor = fmt.Sprintf("%s (Anonymous)", p.StudentName)
			v.DisplayMeta = fmt.Sprintf("%s • Roll %s", p.ClassName, p.RollNumber)
		} else {
			v.DisplayAuthor = p.StudentName
			v.DisplayMeta = fmt.Sprintf("%s • Roll %s", p.ClassName, p.RollNumber)
		}

		views = append(views, v)
	}
	return views
}

// CreateDoubtPost validates and inserts a new student doubt.
func CreateDoubtPost(db *gorm.DB, code, subject, chapter, urgency, title, body string, anonymous bool) error {
	st, name, roll, className, err := resolveStudentIdentity(db, code)
	if err != nil {
		return err
	}
	subject = strings.TrimSpace(subject)
	chapter = strings.TrimSpace(chapter)
	urgency = strings.TrimSpace(urgency)
	title = strings.TrimSpace(title)
	body = strings.TrimSpace(body)

	if subject == "" || chapter == "" || title == "" || body == "" {
		return errors.New("subject, chapter/topic, question title, and details are required")
	}
	if urgency == "" {
		urgency = models.DoubtUrgencyConcept
	}

	post := models.DoubtPost{
		StudentID:      st.ID,
		StudentName:    name,
		RollNumber:     roll,
		ClassName:      className,
		IsAnonymous:    anonymous,
		Subject:        subject,
		Chapter:        chapter,
		Urgency:        urgency,
		Title:          title,
		Body:           body,
		Status:         models.DoubtStatusOpen,
		SameDoubtCount: 1,
	}
	return db.Create(&post).Error
}

// IncrementSameDoubt increases the "Same Doubt" count so teachers see shared class confusion.
func IncrementSameDoubt(db *gorm.DB, doubtID uint) error {
	var post models.DoubtPost
	if err := db.First(&post, doubtID).Error; err != nil {
		return errors.New("doubt not found")
	}
	return db.Model(&post).Update("same_doubt_count", gorm.Expr("same_doubt_count + 1")).Error
}

// AddDoubtReply appends a reply from a teacher or student and updates open -> answered if still open.
func AddDoubtReply(db *gorm.DB, doubtID uint, authorRole, authorName, body string, markAccepted bool) error {
	body = strings.TrimSpace(body)
	if body == "" {
		return errors.New("reply text cannot be empty")
	}
	var post models.DoubtPost
	if err := db.First(&post, doubtID).Error; err != nil {
		return errors.New("doubt not found")
	}

	authorRole = strings.ToLower(strings.TrimSpace(authorRole))
	if authorRole != "teacher" {
		authorRole = "student"
	}
	authorName = strings.TrimSpace(authorName)
	if authorName == "" {
		if authorRole == "teacher" {
			authorName = "Subject Teacher"
		} else {
			authorName = "Classmate"
		}
	}

	if markAccepted {
		_ = db.Model(&models.DoubtReply{}).Where("doubt_id = ?", doubtID).Update("is_accepted", false).Error
	}

	reply := models.DoubtReply{
		DoubtID:    doubtID,
		AuthorRole: authorRole,
		AuthorName: authorName,
		Body:       body,
		IsAccepted: markAccepted,
	}
	if err := db.Create(&reply).Error; err != nil {
		return err
	}

	if post.Status == models.DoubtStatusOpen {
		_ = db.Model(&post).Update("status", models.DoubtStatusAnswered).Error
	}
	return nil
}

// AcceptDoubtReply marks a specific reply as the accepted answer and sets status to answered (if open).
func AcceptDoubtReply(db *gorm.DB, doubtID, replyID uint) error {
	var reply models.DoubtReply
	if err := db.Where("id = ? AND doubt_id = ?", replyID, doubtID).First(&reply).Error; err != nil {
		return errors.New("reply not found")
	}
	_ = db.Model(&models.DoubtReply{}).Where("doubt_id = ?", doubtID).Update("is_accepted", false).Error
	if err := db.Model(&reply).Update("is_accepted", true).Error; err != nil {
		return err
	}

	var post models.DoubtPost
	if err := db.First(&post, doubtID).Error; err == nil && post.Status == models.DoubtStatusOpen {
		_ = db.Model(&post).Update("status", models.DoubtStatusAnswered).Error
	}
	return nil
}

// UpdateDoubtStatus sets status to open, answered, or resolved.
func UpdateDoubtStatus(db *gorm.DB, doubtID uint, newStatus string) error {
	newStatus = strings.ToLower(strings.TrimSpace(newStatus))
	if newStatus != models.DoubtStatusOpen && newStatus != models.DoubtStatusAnswered && newStatus != models.DoubtStatusResolved {
		return errors.New("invalid status")
	}
	var post models.DoubtPost
	if err := db.First(&post, doubtID).Error; err != nil {
		return errors.New("doubt not found")
	}
	return db.Model(&post).Update("status", newStatus).Error
}