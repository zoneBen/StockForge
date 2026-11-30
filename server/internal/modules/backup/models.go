package backup

import (
	"encoding/json"
	"strconv"
	"time"
)

func formatID(id int64) string { return strconv.FormatInt(id, 10) }

// Kind identifies the part of the system a backup covers. "BOTH" only appears
// in legacy combined archives and in manual run requests.
type Kind string

const (
	KindDB    Kind = "DB"
	KindFiles Kind = "FILES"
	KindBoth  Kind = "BOTH"
)

func (k Kind) valid() bool {
	return k == KindDB || k == KindFiles || k == KindBoth
}

// Trigger records why a run started.
type Trigger string

const (
	TriggerManual   Trigger = "MANUAL"
	TriggerSchedule Trigger = "SCHEDULE"
	TriggerRestore  Trigger = "RESTORE"
)

func (t Trigger) valid() bool {
	return t == TriggerManual || t == TriggerSchedule || t == TriggerRestore
}

// RunStatus is the lifecycle state of a backup or restore run.
type RunStatus string

const (
	RunRunning RunStatus = "RUNNING"
	RunSuccess RunStatus = "SUCCESS"
	RunFailed  RunStatus = "FAILED"
	RunSkipped RunStatus = "SKIPPED"
)

// Schedule values accepted for a policy.
const (
	ScheduleHourly = "HOURLY"
	ScheduleDaily  = "DAILY"
	ScheduleWeekly = "WEEKLY"
)

// BackupInfo describes one backup archive on disk.
type BackupInfo struct {
	Name      string `json:"name" doc:"Archive file name"`
	SizeBytes int64  `json:"size_bytes" doc:"Archive size in bytes"`
	CreatedAt string `json:"created_at" doc:"RFC3339 UTC timestamp parsed from the file name"`
	Kind      string `json:"kind,omitempty" doc:"DB, FILES or BOTH"`
}

// Policy is one sys_backup_policy row.
type Policy struct {
	TenantID      int64
	Kind          Kind
	Enabled       bool
	Schedule      string
	IntervalHours int
	AtTime        string
	Weekday       int
	RetentionDays int
	UpdatedAt     time.Time
}

// PolicyDTO is the JSON form of a policy.
type PolicyDTO struct {
	Kind          string `json:"kind" doc:"DB or FILES"`
	Enabled       bool   `json:"enabled"`
	Schedule      string `json:"schedule" doc:"HOURLY, DAILY or WEEKLY"`
	IntervalHours int    `json:"interval_hours"`
	AtTime        string `json:"at_time" doc:"Local server time HH:MM"`
	Weekday       int    `json:"weekday" doc:"0=Sunday .. 6=Saturday"`
	RetentionDays int    `json:"retention_days"`
	UpdatedAt     string `json:"updated_at,omitempty"`
}

// PolicyUpdate carries a partial policy change from the API.
type PolicyUpdate struct {
	Kind          Kind
	Enabled       *bool
	Schedule      *string
	IntervalHours *int
	AtTime        *string
	Weekday       *int
	RetentionDays *int
}

// Archive is one sys_backup_archive row.
type Archive struct {
	ID             int64
	TenantID       int64
	Name           string
	Kind           Kind
	SizeBytes      int64
	FileCount      int
	DatabaseBytes  int64
	Fingerprint    string
	CreatedAt      time.Time
	LastVerifiedAt *time.Time
	Status         string
	Manifest       json.RawMessage
}

// ArchiveDTO is the JSON form of an archive.
type ArchiveDTO struct {
	ID             string  `json:"id,omitempty"`
	Name           string  `json:"name"`
	Kind           string  `json:"kind"`
	SizeBytes      int64   `json:"size_bytes"`
	FileCount      int     `json:"file_count"`
	DatabaseBytes  int64   `json:"database_bytes"`
	Fingerprint    string  `json:"fingerprint,omitempty"`
	CreatedAt      string  `json:"created_at"`
	LastVerifiedAt *string `json:"last_verified_at,omitempty"`
	Status         string  `json:"status,omitempty"`
}

// Run is one sys_backup_run row.
type Run struct {
	ID            int64
	TenantID      int64
	Kind          Kind
	Trigger       Trigger
	Status        RunStatus
	StartedAt     time.Time
	FinishedAt    *time.Time
	ArchiveName   string
	Message       string
	ErrorMessage  string
	SkippedReason string
}

// RunDTO is the JSON form of a run.
type RunDTO struct {
	ID            string `json:"id"`
	Kind          string `json:"kind"`
	Trigger       string `json:"trigger"`
	Status        string `json:"status"`
	StartedAt     string `json:"started_at"`
	FinishedAt    string `json:"finished_at,omitempty"`
	ArchiveName   string `json:"archive_name,omitempty"`
	Message       string `json:"message,omitempty"`
	ErrorMessage  string `json:"error_message,omitempty"`
	SkippedReason string `json:"skipped_reason,omitempty"`
}

// LatestArchives is the client auto-pull helper response.
type LatestArchives struct {
	DB    *ArchiveDTO `json:"db"`
	Files *ArchiveDTO `json:"files"`
}

// RunBatch is returned by the asynchronous run endpoint.
type RunBatch struct {
	Runs []RunDTO `json:"runs"`
}

// Status is returned by the maintenance status endpoint.
type Status struct {
	Maintenance bool `json:"maintenance"`
	Running     bool `json:"running"`
}

// RestoreResult describes a completed restore.
type RestoreResult struct {
	ArchiveName     string   `json:"archive_name"`
	Restored        []string `json:"restored" doc:"DB and/or FILES"`
	SafetyArchives  []string `json:"safety_archives,omitempty"`
	RestartRequired bool     `json:"restart_required"`
	Message         string   `json:"message,omitempty"`
}

// manifest is written into every archive as manifest.json. Fields added after
// the original combined archive are optional so legacy archives still decode.
type manifest struct {
	Kind           string         `json:"kind,omitempty" doc:"DB, FILES or BOTH"`
	CreatedAt      string         `json:"created_at"`
	Database       string         `json:"database"`
	AppVersion     string         `json:"app_version"`
	FileCount      int            `json:"file_count"`
	FileBytes      int64          `json:"file_bytes"`
	DatabaseBytes  int64          `json:"database_bytes"`
	DatabaseSHA256 string         `json:"database_sha256,omitempty"`
	Fingerprint    string         `json:"fingerprint,omitempty"`
	Files          []manifestFile `json:"files,omitempty"`
	ArchiveSHA256  string         `json:"archive_sha256,omitempty"`
}

// manifestFile is one entry of a dedicated files archive manifest.
type manifestFile struct {
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime string `json:"mtime"`
	SHA256  string `json:"sha256"`
}

func policyDTO(p Policy) PolicyDTO {
	dto := PolicyDTO{
		Kind:          string(p.Kind),
		Enabled:       p.Enabled,
		Schedule:      p.Schedule,
		IntervalHours: p.IntervalHours,
		AtTime:        p.AtTime,
		Weekday:       p.Weekday,
		RetentionDays: p.RetentionDays,
	}
	if !p.UpdatedAt.IsZero() {
		dto.UpdatedAt = p.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return dto
}

func archiveDTO(a Archive) ArchiveDTO {
	dto := ArchiveDTO{
		ID:            formatID(a.ID),
		Name:          a.Name,
		Kind:          string(a.Kind),
		SizeBytes:     a.SizeBytes,
		FileCount:     a.FileCount,
		DatabaseBytes: a.DatabaseBytes,
		Fingerprint:   a.Fingerprint,
		CreatedAt:     a.CreatedAt.UTC().Format(time.RFC3339),
		Status:        a.Status,
	}
	if a.LastVerifiedAt != nil {
		v := a.LastVerifiedAt.UTC().Format(time.RFC3339)
		dto.LastVerifiedAt = &v
	}
	return dto
}

func runDTO(r Run) RunDTO {
	dto := RunDTO{
		ID:            formatID(r.ID),
		Kind:          string(r.Kind),
		Trigger:       string(r.Trigger),
		Status:        string(r.Status),
		StartedAt:     r.StartedAt.UTC().Format(time.RFC3339),
		ArchiveName:   r.ArchiveName,
		Message:       r.Message,
		ErrorMessage:  r.ErrorMessage,
		SkippedReason: r.SkippedReason,
	}
	if r.FinishedAt != nil {
		dto.FinishedAt = r.FinishedAt.UTC().Format(time.RFC3339)
	}
	return dto
}
