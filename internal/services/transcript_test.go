package services

import (
	"sync"
	"testing"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

type mockTranscriptRepo struct {
	sync.Mutex
	nextID    uint
	students  map[uint]*models.Student
	results   map[uint][]models.Result
	documents map[string]*models.IssuedDocument
}

func newMockRepo() *mockTranscriptRepo {
	return &mockTranscriptRepo{
		students:  make(map[uint]*models.Student),
		results:   make(map[uint][]models.Result),
		documents: make(map[string]*models.IssuedDocument),
	}
}

func (m *mockTranscriptRepo) GetStudentFull(studentID uint) (*models.Student, error) {
	m.Lock()
	defer m.Unlock()
	s, ok := m.students[studentID]
	if !ok {
		return nil, ErrStudentNotFound
	}
	return s, nil
}

func (m *mockTranscriptRepo) GetStudentByUserID(userID uint) (*models.Student, error) {
	m.Lock()
	defer m.Unlock()
	for _, s := range m.students {
		if s.UserID == userID {
			return s, nil
		}
	}
	return nil, ErrStudentNotFound
}

func (m *mockTranscriptRepo) GetStudentResultsBySession(studentID uint, session string) ([]models.Result, error) {
	m.Lock()
	defer m.Unlock()
	resList, ok := m.results[studentID]
	if !ok {
		return []models.Result{}, nil
	}
	if session == "" {
		return resList, nil
	}
	var filtered []models.Result
	for _, r := range resList {
		if r.Exam != nil && r.Exam.Session == session {
			filtered = append(filtered, r)
		}
	}
	return filtered, nil
}

func (m *mockTranscriptRepo) CreateIssuedDocument(doc *models.IssuedDocument) error {
	m.Lock()
	defer m.Unlock()
	m.nextID++
	doc.ID = m.nextID
	if doc.CertNumber == "" {
		year := doc.IssuedAt.Year()
		if year == 0 {
			year = time.Now().Year()
		}
		doc.CertNumber = models.FormatCertNumber(doc.Type, year, doc.ID)
	}
	m.documents[doc.CertNumber] = doc
	return nil
}

func (m *mockTranscriptRepo) FindLatestDocument(studentID uint, docType string) (*models.IssuedDocument, error) {
	m.Lock()
	defer m.Unlock()
	var latest *models.IssuedDocument
	for _, doc := range m.documents {
		if doc.StudentID == studentID && doc.Type == docType {
			if latest == nil || doc.ID > latest.ID {
				latest = doc
			}
		}
	}
	return latest, nil
}

func (m *mockTranscriptRepo) FindValidDocumentByHash(studentID uint, docType, dataHash string) (*models.IssuedDocument, error) {
	m.Lock()
	defer m.Unlock()
	for _, doc := range m.documents {
		if doc.StudentID == studentID && doc.Type == docType && doc.DataHash == dataHash && doc.Status == models.DocStatusValid {
			return doc, nil
		}
	}
	return nil, nil
}

func (m *mockTranscriptRepo) GetDocumentByCert(certNumber string) (*models.IssuedDocument, error) {
	m.Lock()
	defer m.Unlock()
	doc, ok := m.documents[certNumber]
	if !ok {
		return nil, ErrDocumentNotFound
	}
	return doc, nil
}

func (m *mockTranscriptRepo) GetDocumentByID(id uint) (*models.IssuedDocument, error) {
	m.Lock()
	defer m.Unlock()
	for _, doc := range m.documents {
		if doc.ID == id {
			return doc, nil
		}
	}
	return nil, ErrDocumentNotFound
}

func (m *mockTranscriptRepo) ListDocuments(filter DocumentFilter) ([]models.IssuedDocument, int64, error) {
	m.Lock()
	defer m.Unlock()
	var list []models.IssuedDocument
	for _, doc := range m.documents {
		if filter.StudentID > 0 && doc.StudentID != filter.StudentID {
			continue
		}
		if filter.Type != "" && doc.Type != filter.Type {
			continue
		}
		if filter.Status != "" && doc.Status != filter.Status {
			continue
		}
		list = append(list, *doc)
	}
	return list, int64(len(list)), nil
}

func (m *mockTranscriptRepo) RevokeDocument(id uint, reason string) error {
	m.Lock()
	defer m.Unlock()
	for _, doc := range m.documents {
		if doc.ID == id {
			if doc.Status == models.DocStatusRevoked {
				return ErrDocumentAlreadyRevoked
			}
			doc.Status = models.DocStatusRevoked
			doc.RevokeReason = reason
			now := time.Now()
			doc.RevokedAt = &now
			return nil
		}
	}
	return ErrDocumentNotFound
}

func (m *mockTranscriptRepo) SearchStudents(query string, limit int) ([]StudentLookupItem, error) {
	m.Lock()
	defer m.Unlock()
	var items []StudentLookupItem
	for _, s := range m.students {
		name := ""
		if s.User != nil {
			name = s.User.Name
		}
		items = append(items, StudentLookupItem{
			ID:         s.ID,
			UserID:     s.UserID,
			Name:       name,
			RollNumber: s.RollNumber,
		})
	}
	return items, nil
}

func TestBuildTranscript(t *testing.T) {
	dob := time.Date(2008, 5, 14, 0, 0, 0, 0, time.UTC)
	admission := time.Date(2022, 1, 10, 0, 0, 0, 0, time.UTC)

	standardStudent := &models.Student{
		ID:            1,
		UserID:        10,
		RollNumber:    "ROLL-101",
		ClassID:       1,
		SectionID:     1,
		DOB:           &dob,
		Gender:        "male",
		Address:       "Dhaka, Bangladesh",
		GuardianName:  "Rahim Uddin",
		GuardianPhone: "01711111111",
		AdmissionDate: &admission,
		User: &models.User{
			ID:    10,
			Name:  "Ashikur Rahman",
			Email: "ashik@example.com",
		},
		Class: &models.Class{
			ID:   1,
			Name: "Class 10",
		},
		Section: &models.Section{
			ID:   1,
			Name: "Section A",
		},
	}

	examTerm1 := &models.Exam{
		ID:      1,
		Name:    "Mid Term Exam 2026",
		Type:    models.ExamTypeTerm,
		Session: "2026",
	}

	examFinal := &models.Exam{
		ID:      2,
		Name:    "Annual Final Exam 2026",
		Type:    models.ExamTypeFinal,
		Session: "2026",
	}

	subBangla := &models.Subject{ID: 1, Name: "Bangla", Code: "BAN101"}
	subEnglish := &models.Subject{ID: 2, Name: "English", Code: "ENG101"}
	subMath := &models.Subject{ID: 3, Name: "Mathematics", Code: "MAT101"}

	tests := []struct {
		name              string
		studentID         uint
		session           string
		cfg               TranscriptConfig
		setupRepo         func(repo *mockTranscriptRepo)
		wantErr           bool
		wantHasRecords    bool
		wantPassed        bool
		wantOverallGPA    float64
		wantFailedSubsLen int
	}{
		{
			name:      "Student not found returns ErrStudentNotFound",
			studentID: 999,
			setupRepo: func(repo *mockTranscriptRepo) {},
			wantErr:   true,
		},
		{
			name:      "Student with no results produces clean empty message without panic",
			studentID: 1,
			cfg:       TranscriptConfig{FailMakesGPAZero: true},
			setupRepo: func(repo *mockTranscriptRepo) {
				repo.students[1] = standardStudent
			},
			wantErr:        false,
			wantHasRecords: false,
			wantPassed:     false,
			wantOverallGPA: 0.0,
		},
		{
			name:      "1 Exam all passed subjects",
			studentID: 1,
			session:   "2026",
			cfg:       TranscriptConfig{FailMakesGPAZero: true},
			setupRepo: func(repo *mockTranscriptRepo) {
				repo.students[1] = standardStudent
				repo.results[1] = []models.Result{
					{ExamID: 1, Exam: examTerm1, SubjectID: 1, Subject: subBangla, MarksObtained: 85, FullMarks: 100},  // A+ (5.0)
					{ExamID: 1, Exam: examTerm1, SubjectID: 2, Subject: subEnglish, MarksObtained: 75, FullMarks: 100}, // A (4.0)
					{ExamID: 1, Exam: examTerm1, SubjectID: 3, Subject: subMath, MarksObtained: 65, FullMarks: 100},    // A- (3.5)
				}
			},
			wantErr:        false,
			wantHasRecords: true,
			wantPassed:     true,
			// (5.0 + 4.0 + 3.5) / 3 = 12.5 / 3 = 4.1666... -> 4.17
			wantOverallGPA:    4.17,
			wantFailedSubsLen: 0,
		},
		{
			name:      "1 Exam with 1 F subject and FailMakesGPAZero=true sets GPA to 0.00 and Passed=false",
			studentID: 1,
			session:   "2026",
			cfg:       TranscriptConfig{FailMakesGPAZero: true},
			setupRepo: func(repo *mockTranscriptRepo) {
				repo.students[1] = standardStudent
				repo.results[1] = []models.Result{
					{ExamID: 1, Exam: examTerm1, SubjectID: 1, Subject: subBangla, MarksObtained: 90, FullMarks: 100},  // A+ (5.0)
					{ExamID: 1, Exam: examTerm1, SubjectID: 2, Subject: subEnglish, MarksObtained: 20, FullMarks: 100}, // F (0.0)
				}
			},
			wantErr:           false,
			wantHasRecords:    true,
			wantPassed:        false,
			wantOverallGPA:    0.00,
			wantFailedSubsLen: 1,
		},
		{
			name:      "1 Exam with 1 F subject and FailMakesGPAZero=false calculates partial GPA",
			studentID: 1,
			session:   "2026",
			cfg:       TranscriptConfig{FailMakesGPAZero: false},
			setupRepo: func(repo *mockTranscriptRepo) {
				repo.students[1] = standardStudent
				repo.results[1] = []models.Result{
					{ExamID: 1, Exam: examTerm1, SubjectID: 1, Subject: subBangla, MarksObtained: 90, FullMarks: 100},  // A+ (5.0)
					{ExamID: 1, Exam: examTerm1, SubjectID: 2, Subject: subEnglish, MarksObtained: 20, FullMarks: 100}, // F (0.0)
				}
			},
			wantErr:           false,
			wantHasRecords:    true,
			wantPassed:        false, // English still failed
			wantOverallGPA:    2.50,  // (5.0 + 0) / 2 = 2.50
			wantFailedSubsLen: 1,
		},
		{
			name:      "All subjects F",
			studentID: 1,
			session:   "2026",
			cfg:       TranscriptConfig{FailMakesGPAZero: true},
			setupRepo: func(repo *mockTranscriptRepo) {
				repo.students[1] = standardStudent
				repo.results[1] = []models.Result{
					{ExamID: 1, Exam: examTerm1, SubjectID: 1, Subject: subBangla, MarksObtained: 15, FullMarks: 100},
					{ExamID: 1, Exam: examTerm1, SubjectID: 2, Subject: subEnglish, MarksObtained: 25, FullMarks: 100},
				}
			},
			wantErr:           false,
			wantHasRecords:    true,
			wantPassed:        false,
			wantOverallGPA:    0.00,
			wantFailedSubsLen: 2,
		},
		{
			name:      "Full marks in all subjects yields 5.00 GPA and 100 percentage",
			studentID: 1,
			session:   "2026",
			cfg:       TranscriptConfig{FailMakesGPAZero: true},
			setupRepo: func(repo *mockTranscriptRepo) {
				repo.students[1] = standardStudent
				repo.results[1] = []models.Result{
					{ExamID: 1, Exam: examTerm1, SubjectID: 1, Subject: subBangla, MarksObtained: 100, FullMarks: 100},
					{ExamID: 1, Exam: examTerm1, SubjectID: 2, Subject: subEnglish, MarksObtained: 100, FullMarks: 100},
				}
			},
			wantErr:           false,
			wantHasRecords:    true,
			wantPassed:        true,
			wantOverallGPA:    5.00,
			wantFailedSubsLen: 0,
		},
		{
			name:      "Multiple exams in session: Term 1 and Final Exam",
			studentID: 1,
			session:   "2026",
			cfg:       TranscriptConfig{FailMakesGPAZero: true},
			setupRepo: func(repo *mockTranscriptRepo) {
				repo.students[1] = standardStudent
				repo.results[1] = []models.Result{
					// Term 1: 80 (5.0), 80 (5.0) -> GPA 5.00
					{ExamID: 1, Exam: examTerm1, SubjectID: 1, Subject: subBangla, MarksObtained: 80, FullMarks: 100},
					{ExamID: 1, Exam: examTerm1, SubjectID: 2, Subject: subEnglish, MarksObtained: 80, FullMarks: 100},
					// Final: 70 (4.0), 70 (4.0) -> GPA 4.00
					{ExamID: 2, Exam: examFinal, SubjectID: 1, Subject: subBangla, MarksObtained: 70, FullMarks: 100},
					{ExamID: 2, Exam: examFinal, SubjectID: 2, Subject: subEnglish, MarksObtained: 70, FullMarks: 100},
				}
			},
			wantErr:           false,
			wantHasRecords:    true,
			wantPassed:        true,
			wantOverallGPA:    4.50, // (5.00 + 4.00) / 2 = 4.50
			wantFailedSubsLen: 0,
		},
		{
			name:      "Missing optional fields (nil DOB, nil AdmissionDate, nil User) does not panic",
			studentID: 2,
			session:   "2026",
			cfg:       TranscriptConfig{FailMakesGPAZero: true},
			setupRepo: func(repo *mockTranscriptRepo) {
				repo.students[2] = &models.Student{
					ID:         2,
					UserID:     20,
					RollNumber: "ROLL-999",
				}
				repo.results[2] = []models.Result{
					{ExamID: 1, Exam: examTerm1, SubjectID: 1, Subject: subBangla, MarksObtained: 80, FullMarks: 100},
				}
			},
			wantErr:           false,
			wantHasRecords:    true,
			wantPassed:        true,
			wantOverallGPA:    5.00,
			wantFailedSubsLen: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newMockRepo()
			tt.setupRepo(repo)
			svc := NewTranscriptService(repo, tt.cfg)

			data, err := svc.BuildTranscript(tt.studentID, tt.session)
			if (err != nil) != tt.wantErr {
				t.Fatalf("BuildTranscript() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}

			if data.HasRecords != tt.wantHasRecords {
				t.Errorf("BuildTranscript() HasRecords = %v, want %v", data.HasRecords, tt.wantHasRecords)
			}
			if data.Passed != tt.wantPassed {
				t.Errorf("BuildTranscript() Passed = %v, want %v", data.Passed, tt.wantPassed)
			}
			if data.OverallGPA != tt.wantOverallGPA {
				t.Errorf("BuildTranscript() OverallGPA = %v, want %v", data.OverallGPA, tt.wantOverallGPA)
			}
			if len(data.FailedSubjects) != tt.wantFailedSubsLen {
				t.Errorf("BuildTranscript() FailedSubjects count = %v, want %v", len(data.FailedSubjects), tt.wantFailedSubsLen)
			}
		})
	}
}

func TestBuildCertificates(t *testing.T) {
	repo := newMockRepo()
	adm := time.Date(2021, 1, 1, 0, 0, 0, 0, time.UTC)
	student := &models.Student{
		ID:            10,
		UserID:        100,
		RollNumber:    "ROLL-555",
		AdmissionDate: &adm,
		User:          &models.User{ID: 100, Name: "Farhana Akter"},
		Class:         &models.Class{ID: 2, Name: "Class 8"},
	}
	repo.students[10] = student

	examFinal := &models.Exam{
		ID:      5,
		Name:    "Final Examination 2025",
		Type:    models.ExamTypeFinal,
		Session: "2025",
	}
	repo.results[10] = []models.Result{
		{ExamID: 5, Exam: examFinal, SubjectID: 1, MarksObtained: 85, FullMarks: 100}, // A+ (5.0)
	}

	svc := NewTranscriptService(repo, LoadTranscriptConfig())

	// Testimonial
	testimonial, err := svc.BuildTestimonialData(10)
	if err != nil {
		t.Fatalf("BuildTestimonialData() error = %v", err)
	}
	if testimonial.Student.Name != "Farhana Akter" {
		t.Errorf("expected student name 'Farhana Akter', got %s", testimonial.Student.Name)
	}
	if testimonial.LatestFinalGPA == nil || *testimonial.LatestFinalGPA != 5.00 {
		t.Errorf("expected LatestFinalGPA 5.00, got %v", testimonial.LatestFinalGPA)
	}

	// Bonafide
	bonafide, err := svc.BuildBonafideData(10)
	if err != nil {
		t.Fatalf("BuildBonafideData() error = %v", err)
	}
	if bonafide.Student.RollNumber != "ROLL-555" {
		t.Errorf("expected roll 'ROLL-555', got %s", bonafide.Student.RollNumber)
	}
	if bonafide.Session != "2021" {
		t.Errorf("expected session '2021', got %s", bonafide.Session)
	}
}

func TestRoundTo2(t *testing.T) {
	cases := []struct {
		in   float64
		want float64
	}{
		{3.14159, 3.14},
		{4.16666, 4.17},
		{5.00000, 5.00},
		{0.0, 0.0},
	}
	for _, c := range cases {
		got := roundTo2(c.in)
		if got != c.want {
			t.Errorf("roundTo2(%f) = %f, want %f", c.in, got, c.want)
		}
	}
}
