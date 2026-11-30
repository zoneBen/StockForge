package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

type downloadInput struct {
	Name string `path:"name" required:"true" doc:"Backup archive file name"`
}

type runBody struct {
	Kinds string `json:"kinds,omitempty" doc:"DB, FILES or BOTH (default BOTH)"`
}

// runInput keeps the body optional so the legacy POST /run-now still works
// without a request body.
type runInput struct {
	Body *runBody
}

type runsInput struct {
	Limit int `query:"limit" default:"50" minimum:"1" maximum:"500"`
}

type policyBody struct {
	Enabled       *bool   `json:"enabled,omitempty"`
	Schedule      *string `json:"schedule,omitempty" doc:"HOURLY, DAILY or WEEKLY"`
	IntervalHours *int    `json:"interval_hours,omitempty"`
	AtTime        *string `json:"at_time,omitempty" doc:"Local server time HH:MM"`
	Weekday       *int    `json:"weekday,omitempty" doc:"0=Sunday .. 6=Saturday"`
	RetentionDays *int    `json:"retention_days,omitempty"`
}

type policiesInput struct {
	Body struct {
		DB    *policyBody `json:"db,omitempty"`
		Files *policyBody `json:"files,omitempty"`
	}
}

type restoreInput struct {
	Name string `path:"name" required:"true" doc:"Backup archive file name"`
	Body struct {
		Confirm string `json:"confirm" required:"true" doc:"Must be RESTORE"`
	}
}

type restoreUploadInput struct {
	RawBody huma.MultipartFormFiles[struct {
		File    huma.FormFile `form:"file" required:"true" doc:"Backup zip to restore"`
		Confirm string        `form:"confirm" required:"true" doc:"Must be RESTORE"`
	}]
}

// RunNowResult keeps the legacy name/size/created_at fields while exposing the
// per-kind run rows created by the new engine.
type RunNowResult struct {
	Name      string   `json:"name"`
	SizeBytes int64    `json:"size_bytes"`
	CreatedAt string   `json:"created_at"`
	Runs      []RunDTO `json:"runs"`
}

// Register mounts the backup endpoints. A nil service still registers routes
// so OpenAPI generation works without a database.
func Register(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "system.backup.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/system/backups",
		Summary:     "List database and document backup archives",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.backup.view")},
	}, func(ctx context.Context, _ *struct{}) (*httpx.List[BackupInfo], error) {
		if svc == nil {
			return nil, apperr.Internal("backup service is not configured")
		}
		items, err := svc.List()
		if err != nil {
			return nil, apperr.Internal("backup list failed").WithCause(err)
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, httpx.DefaultPagination(), int64(len(items))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.backup.latest",
		Method:      http.MethodGet,
		Path:        "/api/v1/system/backups/latest",
		Summary:     "Return the newest DB and files archive for client auto-pull",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.backup.view")},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[LatestArchives], error) {
		if svc == nil {
			return nil, apperr.Internal("backup service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.LatestArchives(ctx, tenantID)
		if err != nil {
			return nil, apperr.Internal("load latest backups failed").WithCause(err)
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.backup.policies.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/system/backups/policies",
		Summary:     "Get DB and files backup policies",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.backup.view")},
	}, func(ctx context.Context, _ *struct{}) (*httpx.List[PolicyDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("backup service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		items, err := svc.Policies(ctx, tenantID)
		if err != nil {
			return nil, apperr.Internal("load backup policies failed").WithCause(err)
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, httpx.DefaultPagination(), int64(len(items))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.backup.policies.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/system/backups/policies",
		Summary:     "Update DB and files backup schedules and retention",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.backup.manage")},
	}, func(ctx context.Context, in *policiesInput) (*httpx.List[PolicyDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("backup service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		var updates []PolicyUpdate
		if in.Body.DB != nil {
			updates = append(updates, policyUpdate(KindDB, in.Body.DB))
		}
		if in.Body.Files != nil {
			updates = append(updates, policyUpdate(KindFiles, in.Body.Files))
		}
		if len(updates) == 0 {
			return nil, apperr.Validation("请至少提供 db 或 files 策略")
		}
		items, err := svc.UpdatePolicies(ctx, actor, tenantID, updates)
		if err != nil {
			return nil, mapBackupError(err)
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, httpx.DefaultPagination(), int64(len(items))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.backup.runs",
		Method:      http.MethodGet,
		Path:        "/api/v1/system/backups/runs",
		Summary:     "List recent backup and restore runs",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.backup.view")},
	}, func(ctx context.Context, in *runsInput) (*httpx.List[RunDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("backup service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		items, err := svc.RecentRuns(ctx, tenantID, in.Limit)
		if err != nil {
			return nil, apperr.Internal("load backup runs failed").WithCause(err)
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, httpx.DefaultPagination(), int64(len(items))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "system.backup.run",
		Method:        http.MethodPost,
		Path:          "/api/v1/system/backups/run",
		Summary:       "Start DB and/or files backups in the background",
		DefaultStatus: http.StatusAccepted,
		Tags:          []string{"system"},
		Security:      secured,
		Middlewares:   huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.backup.manage")},
	}, func(ctx context.Context, in *runInput) (*httpx.Item[RunBatch], error) {
		if svc == nil {
			return nil, apperr.Internal("backup service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		kinds, err := parseKinds(runKinds(in))
		if err != nil {
			return nil, err
		}
		runs, err := svc.StartRunAsync(tenantID, kinds, TriggerManual, actor)
		if err != nil {
			return nil, mapBackupError(err)
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), RunBatch{Runs: runs}), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.backup.run.now",
		Method:      http.MethodPost,
		Path:        "/api/v1/system/backups/run-now",
		Summary:     "Create DB and/or files archives immediately",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.backup.manage")},
	}, func(ctx context.Context, in *runInput) (*httpx.Item[RunNowResult], error) {
		if svc == nil {
			return nil, apperr.Internal("backup service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		kinds, err := parseKinds(runKinds(in))
		if err != nil {
			return nil, err
		}
		// Detach from the request context: a client disconnect must not abort
		// a running dump.
		runs, runErr := svc.RunNow(svc.BackgroundContext(), tenantID, kinds, TriggerManual, actor)
		result := RunNowResult{Runs: runs}
		for _, run := range runs {
			if run.ArchiveName == "" {
				continue
			}
			if path, err := svc.Open(run.ArchiveName); err == nil {
				if info, err := os.Stat(path); err == nil {
					result.Name = run.ArchiveName
					result.SizeBytes = info.Size()
					result.CreatedAt = run.StartedAt
					break
				}
			}
		}
		if runErr != nil {
			return nil, mapBackupError(runErr)
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), result), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.backup.download",
		Method:      http.MethodGet,
		Path:        "/api/v1/system/backups/{name}/download",
		Summary:     "Download a backup archive",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.backup.manage")},
	}, func(ctx context.Context, in *downloadInput) (*huma.StreamResponse, error) {
		if svc == nil {
			return nil, apperr.Internal("backup service is not configured")
		}
		path, err := svc.Open(in.Name)
		if err != nil {
			return nil, mapBackupError(err)
		}
		file, err := os.Open(path)
		if err != nil {
			return nil, apperr.Internal("backup download failed").WithCause(err)
		}
		info, err := file.Stat()
		if err != nil {
			_ = file.Close()
			return nil, apperr.Internal("backup download failed").WithCause(err)
		}
		name := info.Name()
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			defer func() { _ = file.Close() }()
			hctx.SetHeader("Content-Type", "application/zip")
			hctx.SetHeader("Content-Length", strconv.FormatInt(info.Size(), 10))
			hctx.SetHeader("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
			hctx.SetHeader("X-Content-Type-Options", "nosniff")
			hctx.SetHeader("Cache-Control", "private, no-store")
			hctx.SetStatus(http.StatusOK)
			_, _ = io.Copy(hctx.BodyWriter(), file)
		}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.backup.status",
		Method:      http.MethodGet,
		Path:        "/api/v1/system/backups/status",
		Summary:     "Report maintenance mode and active backup/restore state",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.backup.view")},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[Status], error) {
		if svc == nil {
			return nil, apperr.Internal("backup service is not configured")
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), svc.Status()), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.backup.restore",
		Method:      http.MethodPost,
		Path:        "/api/v1/system/backups/{name}/restore",
		Summary:     "Restore an existing server archive (DB and/or files)",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.backup.manage")},
	}, func(ctx context.Context, in *restoreInput) (*httpx.Item[RestoreResult], error) {
		if svc == nil {
			return nil, apperr.Internal("backup service is not configured")
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		result, err := svc.Restore(svc.BackgroundContext(), RestoreInput{
			TenantID:    tenantID,
			Actor:       actor,
			ArchiveName: in.Name,
			Confirm:     in.Body.Confirm,
		})
		if err != nil {
			return nil, mapBackupError(err)
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *result), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "system.backup.restore.upload",
		Method:      http.MethodPost,
		Path:        "/api/v1/system/backups/restore-upload",
		Summary:     "Restore an uploaded backup zip (DB and/or files)",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.backup.manage")},
	}, func(ctx context.Context, in *restoreUploadInput) (*httpx.Item[RestoreResult], error) {
		if svc == nil {
			return nil, apperr.Internal("backup service is not configured")
		}
		if in.RawBody.Form != nil {
			defer func() { _ = in.RawBody.Form.RemoveAll() }()
		}
		data := in.RawBody.Data()
		if data == nil || !data.File.IsSet {
			return nil, apperr.Validation("请选择要恢复的备份文件")
		}
		defer func() { _ = data.File.Close() }()
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		result, err := svc.RestoreUpload(svc.BackgroundContext(), tenantID, actor,
			data.File.Filename, data.Confirm, data.File.Size, data.File)
		if err != nil {
			return nil, mapBackupError(err)
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *result), nil
	})
}

func policyUpdate(kind Kind, body *policyBody) PolicyUpdate {
	return PolicyUpdate{
		Kind:          kind,
		Enabled:       body.Enabled,
		Schedule:      body.Schedule,
		IntervalHours: body.IntervalHours,
		AtTime:        body.AtTime,
		Weekday:       body.Weekday,
		RetentionDays: body.RetentionDays,
	}
}

func runKinds(in *runInput) string {
	if in == nil || in.Body == nil {
		return ""
	}
	return in.Body.Kinds
}

func parseKinds(raw string) (Kind, error) {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "", "BOTH":
		return KindBoth, nil
	case "DB":
		return KindDB, nil
	case "FILES", "FILE":
		return KindFiles, nil
	default:
		return "", apperr.Validation("kinds 只能是 DB、FILES 或 BOTH")
	}
}

func tenantFrom(ctx context.Context) (int64, error) {
	ac := authx.FromContext(ctx)
	if ac == nil {
		return 0, apperr.Unauthorized("authentication required")
	}
	return ac.TenantID, nil
}

func actorFrom(ctx context.Context) (audit.Actor, error) {
	ac := authx.FromContext(ctx)
	if ac == nil {
		return audit.Actor{}, apperr.Unauthorized("authentication required")
	}
	return audit.Actor{TenantID: ac.TenantID, UserID: ac.UserID, TraceID: httpx.TraceFrom(ctx)}, nil
}

func mapBackupError(err error) error {
	switch {
	case errors.Is(err, ErrPolicyInvalid):
		return apperr.Validation("备份策略参数不合法").WithCause(err)
	case errors.Is(err, ErrRestoreConfirm):
		return apperr.Validation("请输入 RESTORE 以确认恢复")
	case errors.Is(err, ErrAlreadyRunning):
		return apperr.Conflict("备份或恢复正在进行中，请稍后再试")
	case errors.Is(err, ErrInvalidName):
		return apperr.Validation("备份文件名不合法")
	case errors.Is(err, ErrNotFound):
		return apperr.NotFound("备份文件不存在")
	case errors.Is(err, ErrArchiveInvalid):
		return apperr.Validation("备份文件无效或已损坏").WithCause(err)
	case errors.Is(err, ErrChecksum):
		return apperr.Validation("备份文件校验失败").WithCause(err)
	case errors.Is(err, ErrRestoreTooLarge):
		return apperr.Validation("上传的备份文件超过大小限制").WithCause(err)
	case errors.Is(err, ErrNotConfigured):
		return apperr.Internal("备份持久化存储未配置").WithCause(err)
	case errors.Is(err, ErrDatabaseName):
		return apperr.Internal("数据库名称未配置，请检查 database.dsn")
	case errors.Is(err, ErrMysqldumpNotFound):
		return apperr.Internal("未找到 mysqldump，请安装 MySQL 客户端或配置 backup.mysqldump_path")
	case errors.Is(err, ErrMysqlNotFound):
		return apperr.Internal("未找到 mysql 客户端，请安装 MySQL 客户端或配置 backup.mysql_path")
	default:
		return apperr.Internal("备份操作失败，请查看服务器日志").WithCause(err)
	}
}
