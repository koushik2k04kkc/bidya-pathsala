package services

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/user/vidya-pathsala/internal/models"
	"gorm.io/gorm"
)

var (
	ErrBackupInProgress     = errors.New("a backup operation is already in progress")
	ErrBackupToolMissing    = errors.New("pg_dump tool is not available on this host")
	ErrBackupNotFound       = errors.New("backup record not found")
	ErrBackupInvalidKind    = errors.New("invalid backup kind: must be manual, scheduled, or uploads")
	ErrBackupPathViolation  = errors.New("invalid backup file path")
	ErrBackupLowDiskSpace   = errors.New("insufficient free disk space for backup")
	ErrBackupConfigInvalid  = errors.New("invalid database configuration for backup")
	ErrBackupNotReadyFile   = errors.New("backup archive file is not available on disk")
)

var urlCredRegex = regexp.MustCompile(`postgres(?:ql)?://[^\s"']+`)

// ParsedDatabaseTarget stores non-shell pg_dump target fields extracted with net/url.
type ParsedDatabaseTarget struct {
	Host     string
	Port     string
	User     string
	Password string
	Database string
	SSLMode  string
}

// ParseDatabaseURL parses DATABASE_URL with net/url so credentials are never assembled into a shell string.
// When DATABASE_URL uses libpq key=value format (no scheme), falls back to extracting fields safely.
func ParseDatabaseURL(rawURL string) (ParsedDatabaseTarget, error) {
	rawURL = strings.TrimSpace(rawURL)
	if rawURL == "" {
		return ParsedDatabaseTarget{}, fmt.Errorf("%w: DATABASE_URL is empty", ErrBackupConfigInvalid)
	}
	u, err := url.Parse(rawURL)
	if err == nil && (u.Scheme == "postgres" || u.Scheme == "postgresql") {
		dbName := strings.TrimPrefix(u.Path, "/")
		if dbName == "" {
			return ParsedDatabaseTarget{}, fmt.Errorf("%w: database name missing in URL", ErrBackupConfigInvalid)
		}

		target := ParsedDatabaseTarget{
			Host:     u.Hostname(),
			Port:     u.Port(),
			Database: dbName,
			SSLMode:  u.Query().Get("sslmode"),
		}
		if u.User != nil {
			target.User = u.User.Username()
			if pw, has := u.User.Password(); has {
				target.Password = pw
			}
		}
		if target.Host == "" && u.Query().Get("host") != "" {
			target.Host = u.Query().Get("host")
		}
		return target, nil
	}

	if (err == nil && u.Scheme == "") && strings.Contains(rawURL, "=") {
		target := parseKeyValueDSN(rawURL)
		if target.Database != "" {
			return target, nil
		}
		return ParsedDatabaseTarget{}, fmt.Errorf("%w: database name missing in DSN", ErrBackupConfigInvalid)
	}

	if err != nil {
		return ParsedDatabaseTarget{}, fmt.Errorf("%w: malformed DATABASE_URL", ErrBackupConfigInvalid)
	}
	return ParsedDatabaseTarget{}, fmt.Errorf("%w: unsupported database scheme %q", ErrBackupConfigInvalid, u.Scheme)
}

func parseKeyValueDSN(dsn string) ParsedDatabaseTarget {
	var target ParsedDatabaseTarget
	for _, tok := range strings.Fields(dsn) {
		kv := strings.SplitN(tok, "=", 2)
		if len(kv) != 2 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(kv[0]))
		v := strings.Trim(strings.TrimSpace(kv[1]), `"'`)
		switch k {
		case "host":
			target.Host = v
		case "port":
			target.Port = v
		case "user":
			target.User = v
		case "password":
			target.Password = v
		case "dbname", "database":
			target.Database = v
		case "sslmode":
			target.SSLMode = v
		}
	}
	return target
}

// SanitizeBackupMessage removes database passwords or connection strings from error text before logging or storing.
func SanitizeBackupMessage(msg, password, rawDBURL string) string {
	out := urlCredRegex.ReplaceAllString(msg, "postgres://[REDACTED]")
	if rawDBURL != "" {
		out = strings.ReplaceAll(out, rawDBURL, "[REDACTED_DATABASE_URL]")
	}
	if password != "" {
		out = strings.ReplaceAll(out, password, "[REDACTED]")
	}
	if len(out) > 1000 {
		out = out[:1000] + "..."
	}
	return out
}

// PgDumpRunner executes a logical SQL dump writing plain SQL to out.
type PgDumpRunner interface {
	IsAvailable(pgDumpPath string) bool
	RunDump(ctx context.Context, pgDumpPath string, target ParsedDatabaseTarget, out io.Writer) error
}

// ExecPgDumpRunner executes the real pg_dump binary via exec.CommandContext with argument lists (never shell).
type ExecPgDumpRunner struct{}

func (ExecPgDumpRunner) IsAvailable(pgDumpPath string) bool {
	if pgDumpPath == "" {
		pgDumpPath = DefaultBackupPgDumpPath
	}
	_, err := exec.LookPath(pgDumpPath)
	return err == nil
}

func (ExecPgDumpRunner) RunDump(ctx context.Context, pgDumpPath string, target ParsedDatabaseTarget, out io.Writer) error {
	if pgDumpPath == "" {
		pgDumpPath = DefaultBackupPgDumpPath
	}
	resolvedPath, err := exec.LookPath(pgDumpPath)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBackupToolMissing, err)
	}

	args := []string{"--no-owner", "--no-privileges", "--format=plain"}
	if target.Host != "" {
		args = append(args, "-h", target.Host)
	}
	if target.Port != "" {
		args = append(args, "-p", target.Port)
	}
	if target.User != "" {
		args = append(args, "-U", target.User)
	}
	args = append(args, target.Database)

	cmd := exec.CommandContext(ctx, resolvedPath, args...)
	cmd.Stdout = out
	var errBuf bytes.Buffer
	cmd.Stderr = &limitedWriter{w: &errBuf, remain: 4096}

	// Pass password strictly through child process PGPASSWORD env var.
	env := filteredBaseEnv()
	if target.Password != "" {
		env = append(env, "PGPASSWORD="+target.Password)
	}
	if target.SSLMode != "" {
		env = append(env, "PGSSLMODE="+target.SSLMode)
	}
	cmd.Env = env

	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("backup timed out: %w", ctx.Err())
		}
		errMsg := strings.TrimSpace(errBuf.String())
		if errMsg == "" {
			errMsg = err.Error()
		}
		return fmt.Errorf("pg_dump failed: %s", errMsg)
	}
	return nil
}

func filteredBaseEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "DATABASE_URL=") || strings.HasPrefix(kv, "PGPASSWORD=") {
			continue
		}
		env = append(env, kv)
	}
	return env
}

type limitedWriter struct {
	w      *bytes.Buffer
	remain int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.remain > 0 {
		n := len(p)
		if n > l.remain {
			n = l.remain
		}
		l.w.Write(p[:n])
		l.remain -= n
	}
	return len(p), nil
}

// BackupRepository handles persistence for BackupRecord items.
type BackupRepository interface {
	CreateRecord(rec *models.BackupRecord) (*models.BackupRecord, error)
	UpdateRecord(rec *models.BackupRecord) error
	GetRecord(id uint) (*models.BackupRecord, error)
	ListRecords() ([]models.BackupRecord, error)
	SoftDeleteRecord(id uint) error
	ListSuccessfulOrderedNewest() ([]models.BackupRecord, error)
}

// GORMBackupRepository implements BackupRepository with GORM.
type GORMBackupRepository struct {
	db *gorm.DB
}

func NewGORMBackupRepository(db *gorm.DB) *GORMBackupRepository {
	return &GORMBackupRepository{db: db}
}

func (r *GORMBackupRepository) CreateRecord(rec *models.BackupRecord) (*models.BackupRecord, error) {
	if r.db == nil {
		return nil, errors.New("database is nil")
	}
	if err := r.db.Create(rec).Error; err != nil {
		return nil, err
	}
	cp := *rec
	return &cp, nil
}

func (r *GORMBackupRepository) UpdateRecord(rec *models.BackupRecord) error {
	if r.db == nil {
		return errors.New("database is nil")
	}
	return r.db.Save(rec).Error
}

func (r *GORMBackupRepository) GetRecord(id uint) (*models.BackupRecord, error) {
	if r.db == nil {
		return nil, ErrBackupNotFound
	}
	var rec models.BackupRecord
	if err := r.db.Preload("Creator").First(&rec, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrBackupNotFound
		}
		return nil, err
	}
	return &rec, nil
}

func (r *GORMBackupRepository) ListRecords() ([]models.BackupRecord, error) {
	if r.db == nil {
		return []models.BackupRecord{}, nil
	}
	var list []models.BackupRecord
	err := r.db.Preload("Creator").Order("started_at DESC, id DESC").Find(&list).Error
	return list, err
}

func (r *GORMBackupRepository) SoftDeleteRecord(id uint) error {
	if r.db == nil {
		return errors.New("database is nil")
	}
	return r.db.Delete(&models.BackupRecord{}, id).Error
}

func (r *GORMBackupRepository) ListSuccessfulOrderedNewest() ([]models.BackupRecord, error) {
	if r.db == nil {
		return []models.BackupRecord{}, nil
	}
	var list []models.BackupRecord
	err := r.db.Where("status = ?", models.BackupStatusSuccess).Order("started_at DESC, id DESC").Find(&list).Error
	return list, err
}

// BackupStatusResponse presents system backup readiness and recent execution status (strictly no secrets).
type BackupStatusResponse struct {
	BackupsEnabled    bool                 `json:"backups_enabled"`
	BackupCron        string               `json:"backup_cron"`
	Timezone          string               `json:"timezone"`
	RetentionDays     int                  `json:"retention_days"`
	KeepMin           int                  `json:"keep_min"`
	MaxRunSeconds     int                  `json:"max_run_seconds"`
	IncludeUploads    bool                 `json:"include_uploads"`
	BackupDir         string               `json:"backup_dir"`
	PgDumpAvailable   bool                 `json:"pg_dump_available"`
	IsRunning         bool                 `json:"is_running"`
	FreeDiskBytes     *uint64              `json:"free_disk_bytes,omitempty"`
	TotalBackups      int                  `json:"total_backups"`
	LastBackup        *models.BackupRecord `json:"last_backup,omitempty"`
}

// BackupVerifyResponse represents SHA256 integrity verification outcome.
type BackupVerifyResponse struct {
	ID             uint   `json:"id"`
	FileName       string `json:"file_name"`
	Verified       bool   `json:"verified"`
	ExpectedSHA256 string `json:"expected_sha256"`
	ActualSHA256   string `json:"actual_sha256"`
	SizeBytes      int64  `json:"size_bytes"`
}

// BackupService executes safe compressed backups, uploads archiving, retention cleanup, and verification.
type BackupService struct {
	repo        BackupRepository
	cfg         BackupConfig
	runner      PgDumpRunner
	runMu       sync.Mutex
	isRunning   bool
	diskSpaceFn func(dir string) (uint64, bool)
	nowFn       func() time.Time
}

// NewBackupService constructs a BackupService.
func NewBackupService(repo BackupRepository, cfg BackupConfig, runner PgDumpRunner) *BackupService {
	if runner == nil {
		runner = ExecPgDumpRunner{}
	}
	return &BackupService{
		repo:        repo,
		cfg:         cfg,
		runner:      runner,
		diskSpaceFn: queryFreeDiskBytes,
		nowFn:       func() time.Time { return time.Now().UTC() },
	}
}

func queryFreeDiskBytes(dir string) (uint64, bool) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(dir, &stat); err != nil {
		return 0, false
	}
	return stat.Bavail * uint64(stat.Bsize), true
}

func (s *BackupService) ensureBackupDir() (string, error) {
	dir := strings.TrimSpace(s.cfg.BackupDir)
	if dir == "" {
		dir = DefaultBackupDir
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(absDir, 0o750); err != nil {
		return "", err
	}
	return absDir, nil
}

// ResolveSafeBackupPath validates that a DB record's filename resolves strictly inside BACKUP_DIR without symlinks or traversal.
func (s *BackupService) ResolveSafeBackupPath(fileName string) (string, error) {
	absDir, err := s.ensureBackupDir()
	if err != nil {
		return "", err
	}
	cleanName := filepath.Base(strings.TrimSpace(fileName))
	if cleanName == "" || cleanName == "." || cleanName == ".." || cleanName != fileName || strings.ContainsAny(cleanName, "/\\") {
		return "", ErrBackupPathViolation
	}
	target := filepath.Join(absDir, cleanName)
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", ErrBackupPathViolation
	}
	if !strings.HasPrefix(absTarget, absDir+string(filepath.Separator)) {
		return "", ErrBackupPathViolation
	}
	if info, statErr := os.Lstat(absTarget); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return "", ErrBackupPathViolation
	}
	return absTarget, nil
}

func generateBackupFileName(now time.Time, suffix string) (string, error) {
	var rnd [4]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("vp_%s_%s%s", now.UTC().Format("20060102T150405Z"), hex.EncodeToString(rnd[:]), suffix), nil
}

// RunBackup triggers a manual, scheduled, or uploads backup synchronously (1 backup at a time).
func (s *BackupService) RunBackup(ctx context.Context, kind string, createdBy *uint) (*models.BackupRecord, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind == "" {
		kind = models.BackupKindManual
	}
	if kind != models.BackupKindManual && kind != models.BackupKindScheduled && kind != models.BackupKindUploads {
		return nil, ErrBackupInvalidKind
	}

	s.runMu.Lock()
	if s.isRunning {
		s.runMu.Unlock()
		return nil, ErrBackupInProgress
	}
	s.isRunning = true
	s.runMu.Unlock()

	defer func() {
		s.runMu.Lock()
		s.isRunning = false
		s.runMu.Unlock()
	}()

	absDir, err := s.ensureBackupDir()
	if err != nil {
		return nil, err
	}

	if s.diskSpaceFn != nil && s.cfg.MinFreeBytes > 0 {
		if freeBytes, ok := s.diskSpaceFn(absDir); ok && freeBytes < uint64(s.cfg.MinFreeBytes) {
			return nil, fmt.Errorf("%w (free %d bytes < required %d bytes)", ErrBackupLowDiskSpace, freeBytes, s.cfg.MinFreeBytes)
		}
	}

	startedAt := s.nowFn()
	ext := ".sql.gz"
	if kind == models.BackupKindUploads {
		ext = "_uploads.zip"
	}
	fileName, err := generateBackupFileName(startedAt, ext)
	if err != nil {
		return nil, err
	}
	finalPath, err := s.ResolveSafeBackupPath(fileName)
	if err != nil {
		return nil, err
	}

	rec := &models.BackupRecord{
		FileName:  fileName,
		Kind:      kind,
		Status:    models.BackupStatusRunning,
		CreatedBy: createdBy,
		StartedAt: startedAt,
	}
	created, err := s.repo.CreateRecord(rec)
	if err != nil {
		return nil, err
	}

	timeout := time.Duration(s.cfg.MaxRunSeconds) * time.Second
	if timeout <= 0 {
		timeout = DefaultBackupMaxRunSeconds * time.Second
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var parsedTarget ParsedDatabaseTarget
	if kind != models.BackupKindUploads {
		if !s.runner.IsAvailable(s.cfg.PgDumpPath) {
			fin := s.nowFn()
			created.Status = models.BackupStatusFailed
			created.ErrorMsg = ErrBackupToolMissing.Error()
			created.FinishedAt = &fin
			_ = s.repo.UpdateRecord(created)
			return created, ErrBackupToolMissing
		}
		parsedTarget, err = ParseDatabaseURL(s.cfg.DatabaseURL)
		if err != nil {
			fin := s.nowFn()
			created.Status = models.BackupStatusFailed
			created.ErrorMsg = SanitizeBackupMessage(err.Error(), "", s.cfg.DatabaseURL)
			created.FinishedAt = &fin
			_ = s.repo.UpdateRecord(created)
			return created, err
		}
	}

	tmpPath := finalPath + ".tmp"
	defer func() { _ = os.Remove(tmpPath) }()

	var shaHex string
	var sizeBytes int64
	if kind == models.BackupKindUploads {
		sizeBytes, shaHex, err = s.createUploadsZip(s.cfg.UploadsDir, tmpPath)
	} else {
		sizeBytes, shaHex, err = s.createDatabaseGzipDump(runCtx, parsedTarget, tmpPath)
	}

	fin := s.nowFn()
	if err != nil {
		created.Status = models.BackupStatusFailed
		created.ErrorMsg = SanitizeBackupMessage(err.Error(), parsedTarget.Password, s.cfg.DatabaseURL)
		created.FinishedAt = &fin
		_ = s.repo.UpdateRecord(created)
		return created, errors.New(created.ErrorMsg)
	}

	if err := os.Rename(tmpPath, finalPath); err != nil {
		created.Status = models.BackupStatusFailed
		created.ErrorMsg = SanitizeBackupMessage(err.Error(), parsedTarget.Password, s.cfg.DatabaseURL)
		created.FinishedAt = &fin
		_ = s.repo.UpdateRecord(created)
		return created, err
	}

	created.Status = models.BackupStatusSuccess
	created.SizeBytes = sizeBytes
	created.SHA256 = shaHex
	created.ErrorMsg = ""
	created.FinishedAt = &fin
	if err := s.repo.UpdateRecord(created); err != nil {
		return nil, err
	}

	if kind == models.BackupKindScheduled {
		_ = s.ApplyRetention(fin)
	}

	return created, nil
}

func (s *BackupService) createDatabaseGzipDump(ctx context.Context, target ParsedDatabaseTarget, tmpPath string) (int64, string, error) {
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()

	hasher := sha256.New()
	cw := &countingWriter{w: io.MultiWriter(f, hasher)}
	gz := gzip.NewWriter(cw)

	runErr := s.runner.RunDump(ctx, s.cfg.PgDumpPath, target, gz)
	closeGzErr := gz.Close()
	if runErr != nil {
		return 0, "", runErr
	}
	if closeGzErr != nil {
		return 0, "", closeGzErr
	}
	if err := f.Sync(); err != nil {
		return 0, "", err
	}
	return cw.n, hex.EncodeToString(hasher.Sum(nil)), nil
}

func (s *BackupService) createUploadsZip(uploadsDir, tmpPath string) (int64, string, error) {
	f, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, "", err
	}
	defer f.Close()

	hasher := sha256.New()
	cw := &countingWriter{w: io.MultiWriter(f, hasher)}
	zw := zip.NewWriter(cw)

	absUploads, absErr := filepath.Abs(uploadsDir)
	if absErr == nil {
		if info, statErr := os.Stat(absUploads); statErr == nil && info.IsDir() {
			walkErr := filepath.WalkDir(absUploads, func(path string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				// Strictly refuse symlinks and non-regular files
				if d.Type()&os.ModeSymlink != 0 {
					return nil
				}
				if d.IsDir() {
					return nil
				}
				fi, infoErr := d.Info()
				if infoErr != nil || !fi.Mode().IsRegular() {
					return nil
				}
				rel, relErr := filepath.Rel(absUploads, path)
				if relErr != nil || strings.HasPrefix(rel, "..") {
					return nil
				}
				hdr, hdrErr := zip.FileInfoHeader(fi)
				if hdrErr != nil {
					return hdrErr
				}
				hdr.Name = filepath.ToSlash(rel)
				hdr.Method = zip.Deflate

				entryWriter, createErr := zw.CreateHeader(hdr)
				if createErr != nil {
					return createErr
				}
				src, openErr := os.Open(path)
				if openErr != nil {
					return openErr
				}
				_, copyErr := io.Copy(entryWriter, src)
				src.Close()
				return copyErr
			})
			if walkErr != nil {
				_ = zw.Close()
				return 0, "", walkErr
			}
		}
	}

	if err := zw.Close(); err != nil {
		return 0, "", err
	}
	if err := f.Sync(); err != nil {
		return 0, "", err
	}
	return cw.n, hex.EncodeToString(hasher.Sum(nil)), nil
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// ApplyRetention deletes successful archives older than RetentionDays while never dropping below KeepMin.
func (s *BackupService) ApplyRetention(now time.Time) error {
	records, err := s.repo.ListSuccessfulOrderedNewest()
	if err != nil {
		return err
	}
	keepMin := s.cfg.KeepMin
	if keepMin < 1 {
		keepMin = DefaultBackupKeepMin
	}
	if len(records) <= keepMin {
		return nil
	}

	cutoff := now.AddDate(0, 0, -s.cfg.RetentionDays)
	for i := keepMin; i < len(records); i++ {
		rec := records[i]
		if rec.StartedAt.Before(cutoff) {
			if path, pathErr := s.ResolveSafeBackupPath(rec.FileName); pathErr == nil {
				_ = os.Remove(path)
			}
			_ = s.repo.SoftDeleteRecord(rec.ID)
		}
	}
	return nil
}

func (s *BackupService) ListBackups() ([]models.BackupRecord, error) {
	return s.repo.ListRecords()
}

// GetDownloadFile validates DB record ownership, path confinement, and returns (safePath, cleanDownloadName, error).
func (s *BackupService) GetDownloadFile(id uint) (string, string, error) {
	rec, err := s.repo.GetRecord(id)
	if err != nil {
		return "", "", err
	}
	if rec.Status != models.BackupStatusSuccess {
		return "", "", ErrBackupNotReadyFile
	}
	safePath, err := s.ResolveSafeBackupPath(rec.FileName)
	if err != nil {
		return "", "", err
	}
	if _, err := os.Stat(safePath); err != nil {
		return "", "", ErrBackupNotReadyFile
	}
	return safePath, filepath.Base(safePath), nil
}

// VerifyBackup recomputes the SHA256 digest of a stored archive and compares it with the DB record.
func (s *BackupService) VerifyBackup(id uint) (*BackupVerifyResponse, error) {
	rec, err := s.repo.GetRecord(id)
	if err != nil {
		return nil, err
	}
	safePath, err := s.ResolveSafeBackupPath(rec.FileName)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(safePath)
	if err != nil {
		return nil, ErrBackupNotReadyFile
	}
	defer f.Close()

	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return nil, err
	}
	actual := hex.EncodeToString(h.Sum(nil))
	return &BackupVerifyResponse{
		ID:             rec.ID,
		FileName:       filepath.Base(safePath),
		Verified:       rec.SHA256 != "" && actual == rec.SHA256,
		ExpectedSHA256: rec.SHA256,
		ActualSHA256:   actual,
		SizeBytes:      n,
	}, nil
}

// DeleteBackup removes the stored archive safely (if present) and soft-deletes the record.
func (s *BackupService) DeleteBackup(id uint) error {
	rec, err := s.repo.GetRecord(id)
	if err != nil {
		return err
	}
	if rec.Status == models.BackupStatusRunning {
		return ErrBackupInProgress
	}
	if safePath, pathErr := s.ResolveSafeBackupPath(rec.FileName); pathErr == nil {
		_ = os.Remove(safePath)
	}
	return s.repo.SoftDeleteRecord(rec.ID)
}

// GetStatus reports operational readiness and disk/tool status without leaking secrets.
func (s *BackupService) GetStatus() (*BackupStatusResponse, error) {
	absDir, _ := s.ensureBackupDir()
	records, err := s.repo.ListRecords()
	if err != nil {
		return nil, err
	}

	s.runMu.Lock()
	running := s.isRunning
	s.runMu.Unlock()

	var freePtr *uint64
	if s.diskSpaceFn != nil && absDir != "" {
		if fb, ok := s.diskSpaceFn(absDir); ok {
			freePtr = &fb
		}
	}

	var lastPtr *models.BackupRecord
	if len(records) > 0 {
		cp := records[0]
		lastPtr = &cp
	}

	return &BackupStatusResponse{
		BackupsEnabled:  s.cfg.Enabled,
		BackupCron:      s.cfg.Cron,
		Timezone:        DefaultGateTZ,
		RetentionDays:   s.cfg.RetentionDays,
		KeepMin:         s.cfg.KeepMin,
		MaxRunSeconds:   s.cfg.MaxRunSeconds,
		IncludeUploads:  s.cfg.IncludeUploads,
		BackupDir:       s.cfg.BackupDir,
		PgDumpAvailable: s.runner.IsAvailable(s.cfg.PgDumpPath),
		IsRunning:       running,
		FreeDiskBytes:   freePtr,
		TotalBackups:    len(records),
		LastBackup:      lastPtr,
	}, nil
}
