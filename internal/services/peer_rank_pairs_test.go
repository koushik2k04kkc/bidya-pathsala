package services

import (
	"bytes"
	"testing"

	"github.com/user/vidya-pathsala/internal/models"
)

func TestBuildRankPairs_EvenAndOddAndPDF(t *testing.T) {
	even := []RankedStudentItem{
		{StudentID: 1, Name: "Topper One", RollNumber: "101", AvgPercent: 95},
		{StudentID: 2, Name: "Second Two", RollNumber: "102", AvgPercent: 85},
		{StudentID: 3, Name: "Third Three", RollNumber: "103", AvgPercent: 60},
		{StudentID: 4, Name: "Last Four", RollNumber: "104", AvgPercent: 35},
	}
	pairs := BuildRankPairs(even)
	if len(pairs) != 2 {
		t.Fatalf("expected 2 pairs for 4 students, got %d", len(pairs))
	}
	if pairs[0].MentorName != "Topper One" || pairs[0].MenteeName != "Last Four" ||
		pairs[0].MentorStudentID != 1 || pairs[0].MenteeStudentID != 4 {
		t.Fatalf("expected #1 paired with #4, got %+v", pairs[0])
	}
	if pairs[1].MentorName != "Second Two" || pairs[1].MenteeName != "Third Three" ||
		pairs[1].MentorStudentID != 2 || pairs[1].MenteeStudentID != 3 {
		t.Fatalf("expected #2 paired with #3, got %+v", pairs[1])
	}

	odd := []RankedStudentItem{
		{StudentID: 1, Name: "A", RollNumber: "1", AvgPercent: 90},
		{StudentID: 2, Name: "B", RollNumber: "2", AvgPercent: 70},
		{StudentID: 3, Name: "C", RollNumber: "3", AvgPercent: 40},
	}
	oddPairs := BuildRankPairs(odd)
	if len(oddPairs) != 2 || !oddPairs[1].IsUnpaired || oddPairs[1].MentorName != "B" || oddPairs[1].MentorStudentID != 2 {
		t.Fatalf("expected unpaired middle student B, got %+v", oddPairs)
	}

	pdfBytes, err := RenderPeerRankPairsPDF([]ClassRankPairGroup{
		{ClassID: 1, ClassName: "Class 8", TotalStudents: 4, Pairs: pairs},
	})
	if err != nil || !bytes.HasPrefix(pdfBytes, []byte("%PDF")) || len(pdfBytes) < 500 {
		t.Fatalf("expected valid PDF, err=%v len=%d", err, len(pdfBytes))
	}
}

func TestSortClassesNaturally(t *testing.T) {
	classes := []models.Class{
		{ID: 10, Name: "Class 10"},
		{ID: 2, Name: "Class 2"},
		{ID: 14, Name: "Class 7 Peer"},
		{ID: 1, Name: "Class 1"},
		{ID: 9, Name: "Class 9"},
		{ID: 7, Name: "Class 7"},
	}
	sortClassesNaturally(classes)
	want := []string{"Class 1", "Class 2", "Class 7", "Class 7 Peer", "Class 9", "Class 10"}
	for i, w := range want {
		if classes[i].Name != w {
			t.Fatalf("at index %d want %q, got %q (full=%v)", i, w, classes[i].Name, classes)
		}
	}
}
