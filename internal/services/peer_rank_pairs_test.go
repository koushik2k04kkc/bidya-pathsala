package services

import (
	"bytes"
	"testing"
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
	if pairs[0].MentorName != "Topper One" || pairs[0].MenteeName != "Last Four" {
		t.Fatalf("expected #1 paired with #4, got %+v", pairs[0])
	}
	if pairs[1].MentorName != "Second Two" || pairs[1].MenteeName != "Third Three" {
		t.Fatalf("expected #2 paired with #3, got %+v", pairs[1])
	}

	odd := []RankedStudentItem{
		{StudentID: 1, Name: "A", RollNumber: "1", AvgPercent: 90},
		{StudentID: 2, Name: "B", RollNumber: "2", AvgPercent: 70},
		{StudentID: 3, Name: "C", RollNumber: "3", AvgPercent: 40},
	}
	oddPairs := BuildRankPairs(odd)
	if len(oddPairs) != 2 || !oddPairs[1].IsUnpaired || oddPairs[1].MentorName != "B" {
		t.Fatalf("expected unpaired middle student B, got %+v", oddPairs)
	}

	pdfBytes, err := RenderPeerRankPairsPDF([]ClassRankPairGroup{
		{ClassID: 1, ClassName: "Class 8", TotalStudents: 4, Pairs: pairs},
	})
	if err != nil || !bytes.HasPrefix(pdfBytes, []byte("%PDF")) || len(pdfBytes) < 500 {
		t.Fatalf("expected valid PDF, err=%v len=%d", err, len(pdfBytes))
	}
}
