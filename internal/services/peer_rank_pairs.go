package services

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

type RankedStudentItem struct {
	StudentID  uint    `json:"student_id"`
	Name       string  `json:"name"`
	RollNumber string  `json:"roll_number"`
	AvgPercent float64 `json:"avg_percent"`
	Rank       int     `json:"rank"`
}

type RankTutorPair struct {
	PairNumber      int     `json:"pair_number"`
	MentorStudentID uint    `json:"mentor_student_id"`
	MentorRank      int     `json:"mentor_rank"`
	MentorName      string  `json:"mentor_name"`
	MentorRoll      string  `json:"mentor_roll"`
	MentorAvg       float64 `json:"mentor_avg"`
	MenteeStudentID uint    `json:"mentee_student_id,omitempty"`
	MenteeRank      int     `json:"mentee_rank,omitempty"`
	MenteeName      string  `json:"mentee_name"`
	MenteeRoll      string  `json:"mentee_roll,omitempty"`
	MenteeAvg       float64 `json:"mentee_avg,omitempty"`
	IsUnpaired      bool    `json:"is_unpaired,omitempty"`
}

type ClassRankPairGroup struct {
	ClassID       uint            `json:"class_id"`
	ClassName     string          `json:"class_name"`
	TotalStudents int             `json:"total_students"`
	Pairs         []RankTutorPair `json:"pairs"`
}

// BuildRankPairs pairs rank #1 with rank #N, rank #2 with rank #(N-1), and so on.
func BuildRankPairs(ranked []RankedStudentItem) []RankTutorPair {
	n := len(ranked)
	if n == 0 {
		return nil
	}
	for i := range ranked {
		ranked[i].Rank = i + 1
	}

	var pairs []RankTutorPair
	left, right := 0, n-1
	pairNo := 1
	for left < right {
		m := ranked[left]
		p := ranked[right]
		pairs = append(pairs, RankTutorPair{
			PairNumber:      pairNo,
			MentorStudentID: m.StudentID,
			MentorRank:      m.Rank,
			MentorName:      m.Name,
			MentorRoll:      m.RollNumber,
			MentorAvg:       math.Round(m.AvgPercent*100) / 100,
			MenteeStudentID: p.StudentID,
			MenteeRank:      p.Rank,
			MenteeName:      p.Name,
			MenteeRoll:      p.RollNumber,
			MenteeAvg:       math.Round(p.AvgPercent*100) / 100,
		})
		left++
		right--
		pairNo++
	}
	if left == right {
		mid := ranked[left]
		pairs = append(pairs, RankTutorPair{
			PairNumber:      pairNo,
			MentorStudentID: mid.StudentID,
			MentorRank:      mid.Rank,
			MentorName:      mid.Name,
			MentorRoll:      mid.RollNumber,
			MentorAvg:       math.Round(mid.AvgPercent*100) / 100,
			MenteeName:      "(Middle / Unpaired — Odd Class Size)",
			IsUnpaired:      true,
		})
	}
	return pairs
}

func sortClassesNaturally(classes []models.Class) {
	parseClassKey := func(name string) (num int, isPlain bool, raw string) {
		trimmed := strings.TrimSpace(name)
		rest := strings.TrimPrefix(trimmed, "Class ")
		if rest != trimmed {
			if n, err := strconv.Atoi(strings.TrimSpace(rest)); err == nil {
				return n, true, trimmed
			}
			fields := strings.Fields(rest)
			if len(fields) > 0 {
				if n, err := strconv.Atoi(fields[0]); err == nil {
					return n, false, trimmed
				}
			}
		}
		return 1_000_000, false, trimmed
	}
	sort.SliceStable(classes, func(i, j int) bool {
		ni, pi, ri := parseClassKey(classes[i].Name)
		nj, pj, rj := parseClassKey(classes[j].Name)
		if ni != nj {
			return ni < nj
		}
		if pi != pj {
			return pi
		}
		return ri < rj
	})
}

// GetAllClassRankPairs computes class-wise topper-to-last peer pairs ordered by exam average percentage.
func GetAllClassRankPairs(db *gorm.DB, classID uint) ([]ClassRankPairGroup, error) {
	var classes []models.Class
	cq := db.Order("name ASC")
	if classID > 0 {
		cq = cq.Where("id = ?", classID)
	}
	if err := cq.Find(&classes).Error; err != nil {
		return nil, err
	}
	sortClassesNaturally(classes)

	var groups []ClassRankPairGroup
	for _, cls := range classes {
		var ranked []RankedStudentItem
		err := db.Table("students s").
			Select(`
				s.id AS student_id,
				u.name AS name,
				s.roll_number AS roll_number,
				COALESCE(AVG(CASE WHEN r.full_marks > 0 AND r.deleted_at IS NULL THEN (r.marks_obtained / r.full_marks) * 100.0 END), 0) AS avg_percent
			`).
			Joins("JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL AND u.is_active = TRUE").
			Joins("LEFT JOIN results r ON r.student_id = s.id AND r.deleted_at IS NULL").
			Where("s.class_id = ? AND s.deleted_at IS NULL", cls.ID).
			Group("s.id, u.name, s.roll_number").
			Order("avg_percent DESC, s.roll_number ASC").
			Scan(&ranked).Error
		if err != nil {
			return nil, err
		}
		if len(ranked) == 0 {
			continue
		}
		groups = append(groups, ClassRankPairGroup{
			ClassID:       cls.ID,
			ClassName:     cls.Name,
			TotalStudents: len(ranked),
			Pairs:         BuildRankPairs(ranked),
		})
	}
	return groups, nil
}

// RenderPeerRankPairsPDF builds a formatted A4 PDF of class-wise topper-to-last peer tutor pairs.
func RenderPeerRankPairsPDF(groups []ClassRankPairGroup) ([]byte, error) {
	tCfg := LoadTranscriptConfig()
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(14, 14, 14)
	pdf.SetAutoPageBreak(true, 18)
	pdf.AliasNbPages("{nb}")
	pdf.SetTitle("Peer Tutor Rank Pairing Report", true)
	pdf.SetAuthor(tCfg.SchoolName, true)
	pdf.SetCreator("Bidya Pathsala", true)

	nowStr := time.Now().Format("02 Jan 2006 15:04")
	pdf.SetFooterFunc(func() {
		pdf.SetY(-14)
		pdf.SetFont("Arial", "", 8)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(90, 5, fmt.Sprintf("Generated: %s", nowStr), "", 0, "L", false, 0, "")
		pdf.CellFormat(92, 5, fmt.Sprintf("Page %d of {nb}", pdf.PageNo()), "", 0, "R", false, 0, "")
	})

	pdf.AddPage()
	drawHeader(pdf, "Peer Tutor Rank-Based Pairing", tCfg)
	pdf.SetFont("Arial", "", 9.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(0, 5, "Topper (#1) Paired with Last-Ranked Student (#N), #2 with #(N-1), and so on per Class", "", 1, "C", false, 0, "")
	pdf.Ln(3)

	if len(groups) == 0 {
		pdf.SetFont("Arial", "I", 10)
		pdf.CellFormat(0, 10, "No classes with enrolled students found.", "", 1, "C", false, 0, "")
	}

	colW := []float64{14, 62, 22, 62, 22} // total 182mm inside 210 - 28 margins

	for idx, g := range groups {
		if idx > 0 && pdf.GetY() > 230 {
			pdf.AddPage()
		}
		pdf.SetFillColor(239, 246, 255)
		pdf.SetTextColor(30, 58, 138)
		pdf.SetFont("Arial", "B", 10.5)
		pdf.CellFormat(182, 8, fmt.Sprintf("  %s  (%d Students | %d Pairs)", g.ClassName, g.TotalStudents, len(g.Pairs)), "1", 1, "L", true, 0, "")

		// Table header
		pdf.SetFillColor(37, 99, 235)
		pdf.SetTextColor(255, 255, 255)
		pdf.SetFont("Arial", "B", 8.5)
		headers := []string{"Pair", "Topper Mentor (Rank / Roll)", "Avg %", "Paired Student (Rank / Roll)", "Avg %"}
		for i, h := range headers {
			align := "L"
			if i == 0 || i == 2 || i == 4 {
				align = "C"
			}
			pdf.CellFormat(colW[i], 7, h, "1", 0, align, true, 0, "")
		}
		pdf.Ln(-1)

		pdf.SetTextColor(15, 23, 42)
		pdf.SetFont("Arial", "", 8.5)
		for rIdx, pr := range g.Pairs {
			if rIdx%2 == 1 {
				pdf.SetFillColor(248, 250, 252)
			} else {
				pdf.SetFillColor(255, 255, 255)
			}
			mentorTxt := truncatePDF(fmt.Sprintf("#%d %s (R:%s)", pr.MentorRank, pr.MentorName, pr.MentorRoll), 34)
			menteeTxt := pr.MenteeName
			menteeAvgStr := "-"
			if !pr.IsUnpaired {
				menteeTxt = truncatePDF(fmt.Sprintf("#%d %s (R:%s)", pr.MenteeRank, pr.MenteeName, pr.MenteeRoll), 34)
				menteeAvgStr = fmt.Sprintf("%.1f%%", pr.MenteeAvg)
			}

			pdf.CellFormat(colW[0], 6.5, fmt.Sprintf("%d", pr.PairNumber), "1", 0, "C", true, 0, "")
			pdf.CellFormat(colW[1], 6.5, mentorTxt, "1", 0, "L", true, 0, "")
			pdf.CellFormat(colW[2], 6.5, fmt.Sprintf("%.1f%%", pr.MentorAvg), "1", 0, "C", true, 0, "")
			pdf.CellFormat(colW[3], 6.5, menteeTxt, "1", 0, "L", true, 0, "")
			pdf.CellFormat(colW[4], 6.5, menteeAvgStr, "1", 0, "C", true, 0, "")
			pdf.Ln(-1)
		}
		pdf.Ln(5)
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func truncatePDF(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max-2] + ".."
}

// StudentRankPairView represents a student's assigned class rank-pair partner.
type StudentRankPairView struct {
	HasPair       bool    `json:"has_pair"`
	ClassID       uint    `json:"class_id"`
	ClassName     string  `json:"class_name"`
	TotalStudents int     `json:"total_students"`
	PairNumber    int     `json:"pair_number"`
	MyRank        int     `json:"my_rank"`
	MyRoll        string  `json:"my_roll"`
	MyAvgPercent  float64 `json:"my_avg_percent"`
	MyRole        string  `json:"my_role"`
	IsUnpaired    bool    `json:"is_unpaired,omitempty"`
	PartnerName   string  `json:"partner_name,omitempty"`
	PartnerRoll   string  `json:"partner_roll,omitempty"`
	PartnerRank   int     `json:"partner_rank,omitempty"`
	PartnerAvg    float64 `json:"partner_avg,omitempty"`
	PartnerRole   string  `json:"partner_role,omitempty"`
}

// GetStudentRankPair looks up the logged-in student's own topper-to-last peer partner in their class.
func GetStudentRankPair(db *gorm.DB, userID uint) (*StudentRankPairView, error) {
	var st models.Student
	if err := db.Preload("Class").Where("user_id = ? AND deleted_at IS NULL", userID).First(&st).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrPeerStudentNotFound
		}
		return nil, err
	}

	className := ""
	if st.Class != nil {
		className = st.Class.Name
	}

	groups, err := GetAllClassRankPairs(db, st.ClassID)
	if err != nil {
		return nil, err
	}
	if len(groups) == 0 {
		return &StudentRankPairView{
			HasPair:   false,
			ClassID:   st.ClassID,
			ClassName: className,
			MyRoll:    st.RollNumber,
		}, nil
	}

	grp := groups[0]
	for _, p := range grp.Pairs {
		if p.MentorStudentID == st.ID {
			view := &StudentRankPairView{
				HasPair:       true,
				ClassID:       grp.ClassID,
				ClassName:     grp.ClassName,
				TotalStudents: grp.TotalStudents,
				PairNumber:    p.PairNumber,
				MyRank:        p.MentorRank,
				MyRoll:        p.MentorRoll,
				MyAvgPercent:  p.MentorAvg,
				IsUnpaired:    p.IsUnpaired,
			}
			if p.IsUnpaired {
				view.MyRole = "Self-Study (Middle Rank)"
			} else {
				view.MyRole = "Topper Mentor"
				view.PartnerRole = "Study Partner (Mentee)"
				view.PartnerName = p.MenteeName
				view.PartnerRoll = p.MenteeRoll
				view.PartnerRank = p.MenteeRank
				view.PartnerAvg = p.MenteeAvg
			}
			return view, nil
		}
		if !p.IsUnpaired && p.MenteeStudentID == st.ID {
			return &StudentRankPairView{
				HasPair:       true,
				ClassID:       grp.ClassID,
				ClassName:     grp.ClassName,
				TotalStudents: grp.TotalStudents,
				PairNumber:    p.PairNumber,
				MyRank:        p.MenteeRank,
				MyRoll:        p.MenteeRoll,
				MyAvgPercent:  p.MenteeAvg,
				MyRole:        "Study Partner (Mentee)",
				PartnerRole:   "Topper Mentor",
				PartnerName:   p.MentorName,
				PartnerRoll:   p.MentorRoll,
				PartnerRank:   p.MentorRank,
				PartnerAvg:    p.MentorAvg,
			}, nil
		}
	}

	return &StudentRankPairView{
		HasPair:   false,
		ClassID:   grp.ClassID,
		ClassName: grp.ClassName,
		MyRoll:    st.RollNumber,
	}, nil
}

// ActivateClassTopperTutors enrolls eligible strong students (>= StrongPercent across >= MinResultsForEligibility)
// in opted-in TutorProfiles without overriding existing explicit tutor profile rows.
func ActivateClassTopperTutors(db *gorm.DB, classID uint, cfg PeerConfig) (int, error) {
	type topperRow struct {
		StudentID uint
		SubjectID uint
	}
	q := db.Table("students s").
		Select("s.id AS student_id, r.subject_id AS subject_id").
		Joins("JOIN users u ON u.id = s.user_id AND u.deleted_at IS NULL AND u.is_active = TRUE").
		Joins("JOIN results r ON r.student_id = s.id AND r.deleted_at IS NULL").
		Joins("JOIN subjects sub ON sub.id = r.subject_id AND sub.deleted_at IS NULL AND sub.class_id = s.class_id").
		Where("s.deleted_at IS NULL").
		Group("s.id, r.subject_id").
		Having("COUNT(r.id) >= ? AND AVG(CASE WHEN r.full_marks > 0 THEN (r.marks_obtained / r.full_marks) * 100.0 ELSE 0 END) >= ?", cfg.MinResultsForEligibility, cfg.StrongPercent)
	if classID > 0 {
		q = q.Where("s.class_id = ?", classID)
	}

	var rows []topperRow
	if err := q.Scan(&rows).Error; err != nil {
		return 0, err
	}
	if len(rows) == 0 {
		return 0, nil
	}

	var existing []models.TutorProfile
	if err := db.Select("student_id, subject_id").Find(&existing).Error; err != nil {
		return 0, err
	}
	exists := make(map[string]struct{}, len(existing))
	for _, ex := range existing {
		exists[fmt.Sprintf("%d:%d", ex.StudentID, ex.SubjectID)] = struct{}{}
	}

	var toInsert []models.TutorProfile
	for _, row := range rows {
		key := fmt.Sprintf("%d:%d", row.StudentID, row.SubjectID)
		if _, ok := exists[key]; ok {
			continue
		}
		exists[key] = struct{}{}
		toInsert = append(toInsert, models.TutorProfile{
			StudentID:     row.StudentID,
			SubjectID:     row.SubjectID,
			OptedIn:       true,
			AvailableDays: "Sun, Tue, Thu",
			Note:          "Subject topper available for peer study support",
		})
	}
	if len(toInsert) == 0 {
		return 0, nil
	}
	if err := db.CreateInBatches(&toInsert, 100).Error; err != nil {
		return 0, err
	}
	return len(toInsert), nil
}
