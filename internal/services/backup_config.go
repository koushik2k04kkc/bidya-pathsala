package services

import (
	"os"
	"strconv"
	"strings"
)

const (
	DefaultBackupDir            = "backups"
	DefaultBackupUploadsDir     = "uploads"
	DefaultBackupRetentionDays  = 14
	DefaultBackupKeepMin        = 3
	DefaultBackupCron           = "0 2 * * *"
	DefaultBackupsEnabled       = true
	DefaultBackupIncludeUploads = true
	DefaultBackupPgDumpPath     = "pg_dump"
	DefaultBackupMaxRunSeconds  = 300
	DefaultBackupMinFreeBytes   = int64(25 * 1024 * 1024) // 25 MiB safety threshold
)

// BackupConfig stores operational settings for database and uploads backups.
// Deliberately omits secrets from JSON serialization.
type BackupConfig struct {
	BackupDir      string `json:"backup_dir"`
	UploadsDir     string `json:"uploads_dir"`
	RetentionDays  int    `json:"retention_days"`
	KeepMin        int    `json:"keep_min"`
	Cron           string `json:"backup_cron"`
	Enabled        bool   `json:"backups_enabled"`
	IncludeUploads bool   `json:"include_uploads"`
	PgDumpPath     string `json:"pg_dump_path"`
	MaxRunSeconds  int    `json:"max_run_seconds"`
	MinFreeBytes   int64  `json:"min_free_bytes"`
	DatabaseURL    string `json:"-"` // Never expose DATABASE_URL in JSON
}

// LoadBackupConfig reads backup configuration from environment variables with safe defaults.
func LoadBackupConfig() BackupConfig {
	cfg := BackupConfig{
		BackupDir:      DefaultBackupDir,
		UploadsDir:     DefaultBackupUploadsDir,
		RetentionDays:  DefaultBackupRetentionDays,
		KeepMin:        DefaultBackupKeepMin,
		Cron:           DefaultBackupCron,
		Enabled:        DefaultBackupsEnabled,
		IncludeUploads: DefaultBackupIncludeUploads,
		PgDumpPath:     DefaultBackupPgDumpPath,
		MaxRunSeconds:  DefaultBackupMaxRunSeconds,
		MinFreeBytes:   DefaultBackupMinFreeBytes,
		DatabaseURL:    strings.TrimSpace(os.Getenv("DATABASE_URL")),
	}

	if v := strings.TrimSpace(os.Getenv("BACKUP_DIR")); v != "" {
		cfg.BackupDir = v
	}
	if v := strings.TrimSpace(os.Getenv("BACKUP_UPLOADS_DIR")); v != "" {
		cfg.UploadsDir = v
	}
	if v := strings.TrimSpace(os.Getenv("BACKUP_RETENTION_DAYS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			cfg.RetentionDays = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("BACKUP_KEEP_MIN")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 {
			cfg.KeepMin = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("BACKUP_CRON")); v != "" {
		cfg.Cron = v
	}
	if v := strings.TrimSpace(os.Getenv("BACKUPS_ENABLED")); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.Enabled = b
		}
	}
	if v := strings.TrimSpace(os.Getenv("BACKUP_INCLUDE_UPLOADS")); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			cfg.IncludeUploads = b
		}
	}
	if v := strings.TrimSpace(os.Getenv("PG_DUMP_PATH")); v != "" {
		cfg.PgDumpPath = v
	}
	if v := strings.TrimSpace(os.Getenv("BACKUP_MAX_RUN_SECONDS")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 5 {
			cfg.MaxRunSeconds = n
		}
	}
	if v := strings.TrimSpace(os.Getenv("BACKUP_MIN_FREE_BYTES")); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil && n >= 0 {
			cfg.MinFreeBytes = n
		}
	}
	return cfg
}
