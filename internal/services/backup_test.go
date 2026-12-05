package services

import (
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
)

type fakePgDumpRunner struct {
	available bool
	sqlOutput string
	runErr    error
	delayCh   chan struct{}
	onRun     func()
}

func (f *fakePgDumpRunner) IsAvailable(pgDumpPath string) bool {
	return f.available
}

func (f *fakePgDumpRunner) RunDump(ctx context.Context, pgDumpPath string, target ParsedDatabaseTarget, out io.Writer) error {
	if f.onRun != nil {
		f.onRun()
	}
	if f.delayCh != nil {
		select {
		case <-f.delayCh:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if f.runErr != nil {
		return f.runErr
	}
	_, err := io.WriteString(out, f.sqlOutput)
	return err
}

type fakeBackupRepo struct {
	mu      sync.Mutex
	records map[uint]*models.BackupRecord
	nextID  uint
}

func newFakeBackupRepo() *fakeBackupRepo {
	return &fakeBackupRepo{
		records: make(map[uint]*models.BackupRecord),
		nextID:  1,
	}
}

func (f *fakeBackupRepo) CreateRecord(rec *models.BackupRecord) (*models.BackupRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *rec
	cp.ID = f.nextID
	f.nextID++
	cp.CreatedAt = cp.StartedAt
	f.records[cp.ID] = &cp
	out := cp
	return &out, nil
}

func (f *fakeBackupRepo) UpdateRecord(rec *models.BackupRecord) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *rec
	f.records[cp.ID] = &cp
	return nil
}

func (f *fakeBackupRepo) GetRecord(id uint) (*models.BackupRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.records[id]
	if !ok {
		return nil, ErrBackupNotFound
	}
	cp := *r
	return &cp, nil
}

func (f *fakeBackupRepo) ListRecords() ([]models.BackupRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.BackupRecord
	for _, r := range f.records {
		if !r.DeletedAt.Valid {
			out = append(out, *r)
		}
	}
	return out, nil
}

func (f *fakeBackupRepo) SoftDeleteRecord(id uint) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.records, id)
	return nil
}

func (f *fakeBackupRepo) ListSuccessfulOrderedNewest() ([]models.BackupRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []models.BackupRecord
	for id := f.nextID - 1; id >= 1; id-- {
		if r, ok := f.records[id]; ok && r.Status == models.BackupStatusSuccess {
			out = append(out, *r)
		}
		if id == 1 {
			break
		}
	}
	return out, nil
}

func TestBackupService_SuccessUploadsSymlinkGuardAndVerify(t *testing.T) {
	tmp := t.TempDir()
	bDir := filepath.Join(tmp, "backups")
	uDir := filepath.Join(tmp, "uploads")
	_ = os.MkdirAll(uDir, 0o750)
	_ = os.WriteFile(filepath.Join(uDir, "syllabus.txt"), []byte("math notes"), 0o644)
	_ = os.Symlink("/etc/passwd", filepath.Join(uDir, "evil_link"))

	dbSecret := "MyUltraSecretPass987!"
	cfg := BackupConfig{
		BackupDir:      bDir,
		UploadsDir:     uDir,
		RetentionDays:  14,
		KeepMin:        3,
		Enabled:        true,
		IncludeUploads: true,
		PgDumpPath:     "pg_dump",
		MaxRunSeconds:  30,
		MinFreeBytes:   1024,
		DatabaseURL:    "postgres://bp_user:" + dbSecret + "@localhost:5432/bidya?sslmode=disable",
	}

	runner := &fakePgDumpRunner{available: true, sqlOutput: "-- PostgreSQL dump\nCREATE TABLE demo(id int);\n"}
	repo := newFakeBackupRepo()
	svc := NewBackupService(repo, cfg, runner)

	// 1. Successful DB backup + gunzip verification + SHA256 verify
	rec, err := svc.RunBackup(context.Background(), models.BackupKindManual, nil)
	if err != nil {
		t.Fatalf("RunBackup failed: %v", err)
	}
	if rec.Status != models.BackupStatusSuccess || rec.SizeBytes <= 0 || !strings.HasSuffix(rec.FileName, ".sql.gz") {
		t.Fatalf("unexpected backup record: %+v", rec)
	}

	// Verify gzip content
	path, _, err := svc.GetDownloadFile(rec.ID)
	if err != nil {
		t.Fatalf("GetDownloadFile error: %v", err)
	}
	gzF, _ := os.Open(path)
	gzR, _ := gzip.NewReader(gzF)
	rawSQL, _ := io.ReadAll(gzR)
	gzR.Close()
	gzF.Close()
	if !strings.Contains(string(rawSQL), "CREATE TABLE demo") {
		t.Fatalf("decompressed SQL mismatch: %s", string(rawSQL))
	}

	// Verify checksum positive then tampered negative
	vRes, err := svc.VerifyBackup(rec.ID)
	if err != nil || !vRes.Verified {
		t.Fatalf("expected verified=true, got %+v err=%v", vRes, err)
	}
	_ = os.WriteFile(path, []byte("tampered"), 0o600)
	vTampered, _ := svc.VerifyBackup(rec.ID)
	if vTampered.Verified {
		t.Fatalf("expected verified=false after tampering")
	}

	// 2. Uploads backup includes regular file and ignores symlink
	upRec, err := svc.RunBackup(context.Background(), models.BackupKindUploads, nil)
	if err != nil || upRec.Status != models.BackupStatusSuccess {
		t.Fatalf("uploads backup failed: err=%v rec=%+v", err, upRec)
	}
	zr, err := zip.OpenReader(filepath.Join(bDir, upRec.FileName))
	if err != nil {
		t.Fatalf("open zip error: %v", err)
	}
	defer zr.Close()
	if len(zr.File) != 1 || zr.File[0].Name != "syllabus.txt" {
		t.Fatalf("expected only syllabus.txt (no symlinks), got %+v", zr.File)
	}
}

func TestBackupService_MissingToolTimeoutConcurrentAndPasswordRedaction(t *testing.T) {
	tmp := t.TempDir()
	dbSecret := "SuperSecretPW456!"
	dbURL := "postgresql://admin:" + dbSecret + "@db.host:5432/prod"
	cfg := BackupConfig{
		BackupDir:     filepath.Join(tmp, "backups"),
		UploadsDir:    filepath.Join(tmp, "uploads"),
		KeepMin:       3,
		RetentionDays: 14,
		MaxRunSeconds: 5,
		DatabaseURL:   dbURL,
	}

	// 1. Missing pg_dump -> ErrBackupToolMissing + record marked failed
	repo1 := newFakeBackupRepo()
	svcMissing := NewBackupService(repo1, cfg, &fakePgDumpRunner{available: false})
	recMiss, err := svcMissing.RunBackup(context.Background(), models.BackupKindManual, nil)
	if !errors.Is(err, ErrBackupToolMissing) || recMiss == nil || recMiss.Status != models.BackupStatusFailed {
		t.Fatalf("expected ErrBackupToolMissing and failed record, got err=%v rec=%+v", err, recMiss)
	}

	// 2. Password never in logs or errors even if tool leaks it in stderr
	repo2 := newFakeBackupRepo()
	svcLeak := NewBackupService(repo2, cfg, &fakePgDumpRunner{
		available: true,
		runErr:    errors.New("pg_dump: connection failed for " + dbURL + " password=" + dbSecret),
	})
	recLeak, err := svcLeak.RunBackup(context.Background(), models.BackupKindManual, nil)
	if err == nil || strings.Contains(err.Error(), dbSecret) || strings.Contains(recLeak.ErrorMsg, dbSecret) {
		t.Fatalf("password leaked into error/record: err=%v recErr=%s", err, recLeak.ErrorMsg)
	}

	// 3. Timeout via cancelled/expired context
	delayCh := make(chan struct{})
	defer close(delayCh)
	svcTimeout := NewBackupService(newFakeBackupRepo(), cfg, &fakePgDumpRunner{available: true, delayCh: delayCh})
	tCtx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	recTO, err := svcTimeout.RunBackup(tCtx, models.BackupKindManual, nil)
	if err == nil || recTO.Status != models.BackupStatusFailed {
		t.Fatalf("expected timeout failure, got err=%v rec=%+v", err, recTO)
	}

	// 4. Concurrent lock rejects second backup with ErrBackupInProgress
	started := make(chan struct{})
	release := make(chan struct{})
	svcConc := NewBackupService(newFakeBackupRepo(), cfg, &fakePgDumpRunner{
		available: true,
		sqlOutput: "SELECT 1;",
		onRun:     func() { close(started) },
		delayCh:   release,
	})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = svcConc.RunBackup(context.Background(), models.BackupKindManual, nil)
	}()
	<-started
	if _, err := svcConc.RunBackup(context.Background(), models.BackupKindManual, nil); !errors.Is(err, ErrBackupInProgress) {
		t.Fatalf("expected ErrBackupInProgress for concurrent backup, got %v", err)
	}
	close(release)
	wg.Wait()
}

func TestBackupService_RetentionMinimumDiskAndPathTraversal(t *testing.T) {
	tmp := t.TempDir()
	bDir := filepath.Join(tmp, "backups")
	_ = os.MkdirAll(bDir, 0o750)

	cfg := BackupConfig{
		BackupDir:     bDir,
		KeepMin:       3,
		RetentionDays: 14,
		MinFreeBytes:  1000,
		DatabaseURL:   "postgres://u:p@localhost:5432/db",
	}
	repo := newFakeBackupRepo()
	svc := NewBackupService(repo, cfg, &fakePgDumpRunner{available: true, sqlOutput: "SELECT 1;"})

	// Create 5 old successful backups (> 30 days ago)
	oldTime := time.Now().UTC().AddDate(0, 0, -40)
	for i := 1; i <= 5; i++ {
		fname := "vp_old_" + string(rune('0'+i)) + ".sql.gz"
		_ = os.WriteFile(filepath.Join(bDir, fname), []byte("data"), 0o600)
		_, _ = repo.CreateRecord(&models.BackupRecord{
			FileName:  fname,
			Kind:      models.BackupKindScheduled,
			Status:    models.BackupStatusSuccess,
			SizeBytes: 4,
			StartedAt: oldTime.Add(time.Duration(i) * time.Hour),
		})
	}

	if err := svc.ApplyRetention(time.Now().UTC()); err != nil {
		t.Fatalf("ApplyRetention failed: %v", err)
	}
	remaining, _ := repo.ListRecords()
	if len(remaining) != 3 {
		t.Fatalf("expected exactly KeepMin=3 records preserved, got %d", len(remaining))
	}

	// Path traversal & symlink protection
	if _, err := svc.ResolveSafeBackupPath("../../etc/passwd"); !errors.Is(err, ErrBackupPathViolation) {
		t.Errorf("expected ErrBackupPathViolation for path traversal, got %v", err)
	}
	if _, err := svc.ResolveSafeBackupPath("sub/evil.sql.gz"); !errors.Is(err, ErrBackupPathViolation) {
		t.Errorf("expected ErrBackupPathViolation for slash in filename, got %v", err)
	}

	// Low disk space refusal
	svc.diskSpaceFn = func(dir string) (uint64, bool) { return 100, true }
	if _, err := svc.RunBackup(context.Background(), models.BackupKindManual, nil); !errors.Is(err, ErrBackupLowDiskSpace) {
		t.Errorf("expected ErrBackupLowDiskSpace, got %v", err)
	}
}
