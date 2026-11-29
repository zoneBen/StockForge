package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/httpx"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

type downloadInput struct {
	Name string `path:"name" required:"true" doc:"Backup archive file name"`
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
		OperationID: "system.backup.run",
		Method:      http.MethodPost,
		Path:        "/api/v1/system/backups/run-now",
		Summary:     "Create a backup archive immediately",
		Tags:        []string{"system"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth(), authx.RequirePerm("system.backup.manage")},
	}, func(ctx context.Context, _ *struct{}) (*httpx.Item[BackupInfo], error) {
		if svc == nil {
			return nil, apperr.Internal("backup service is not configured")
		}
		info, err := svc.Run(ctx)
		if err != nil {
			return nil, mapRunError(svc, err)
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *info), nil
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
			switch {
			case errors.Is(err, ErrInvalidName):
				return nil, apperr.Validation("备份文件名不合法")
			case errors.Is(err, ErrNotFound):
				return nil, apperr.NotFound("备份文件不存在")
			default:
				return nil, apperr.Internal("backup download failed").WithCause(err)
			}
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
}

func mapRunError(svc *Service, err error) error {
	svc.LogError(err)
	switch {
	case errors.Is(err, ErrAlreadyRunning):
		return apperr.Conflict("备份正在进行中，请稍后再试")
	case errors.Is(err, ErrDatabaseName):
		return apperr.Internal("数据库名称未配置，请检查 database.dsn")
	case errors.Is(err, ErrMysqldumpNotFound):
		return apperr.Internal("未找到 mysqldump，请安装 MySQL 客户端或配置 backup.mysqldump_path")
	default:
		return apperr.Internal("备份失败，请查看服务器日志").WithCause(err)
	}
}
