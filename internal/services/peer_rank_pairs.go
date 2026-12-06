package services

import (
	"bytes"
	"fmt"
	"math"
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
	PairNumber  int     `json:"pair_number"`
	MentorRank  int     `json:"mentor_rank"`
	MentorName  string  `json:"mentor_name"`
	MentorRoll  string  `json:"mentor_roll"`
	MentorAvg   float64 `json:"mentor_avg"`
	MenteeRank  int     `json:"mentee_rank,omitempty"`
	MenteeName  string  `json:"mentee_name"`
	MenteeRoll  string  `json:"mentee_roll,omitempty"`
	MenteeAvg   float64 `json:"mentee_avg,omitempty"`
	IsUnpaired  bool    `json:"is_unpaired,omitempty"`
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
			PairNumber: pairNo,
			MentorRank: m.Rank,
			MentorName: m.Name,
			MentorRoll: m.RollNumber,
			MentorAvg:  math.Round(m.AvgPercent*100) / 100,
			MenteeRank: p.Rank,
			MenteeName: p.Name,
			MenteeRoll: p.RollNumber,
			MenteeAvg:  math.Round(p.AvgPercent*100) / 100,
		})
		left++
		right--
		pairNo++
	}
	if left == right {
		mid := ranked[left]
		pairs = append(pairs, RankTutorPair{
			PairNumber: pairNo,
			MentorRank: mid.Rank,
			MentorName: mid.Name,
			MentorRoll: mid.RollNumber,
			MentorAvg:  math.Round(mid.AvgPercent*100) / 100,
			MenteeName: "(Middle / Unpaired — Odd Class Size)",
			IsUnpaired: true,
		})
	}
	return pairs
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
