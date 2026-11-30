package manufacturing

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
	"stockforge/server/internal/core/authx"
	"stockforge/server/internal/core/dec"
	"stockforge/server/internal/core/httpx"
	"stockforge/server/internal/core/policy"
	"stockforge/server/internal/modules/purchasing"
)

var secured = []map[string][]string{{"bearerAuth": {}}}

// Permission codes (seeded in internal/meta).
const (
	PermBOMView     = "manufacturing.bom.view"
	PermBOMCreate   = "manufacturing.bom.create"
	PermBOMEdit     = "manufacturing.bom.edit"
	PermBOMActivate = "manufacturing.bom.activate"
	PermBOMViewCost = "manufacturing.bom.view_cost"
	PermWOView      = "manufacturing.work_order.view"
	PermWOCreate    = "manufacturing.work_order.create"
	PermWOEdit      = "manufacturing.work_order.edit"
	PermWORelease   = "manufacturing.work_order.release"
	PermWOIssue     = "manufacturing.work_order.issue"
	PermWOReport    = "manufacturing.work_order.report"
	PermWOComplete  = "manufacturing.work_order.complete"
	PermWOClose     = "manufacturing.work_order.close"
	PermLaserManage = "manufacturing.laser.manage"
)

/* ------------------------------------------------------------------ */
/* Request bodies                                                     */
/* ------------------------------------------------------------------ */

type bomLineBody struct {
	ProductID     string `json:"product_id" required:"true"`
	SKUID         string `json:"sku_id,omitempty"`
	UnitID        string `json:"unit_id,omitempty"`
	QtyPer        string `json:"qty_per" required:"true"`
	ScrapRate     string `json:"scrap_rate,omitempty" doc:"0.02 = 2%"`
	IsOptional    bool   `json:"is_optional,omitempty"`
	SubstituteGrp string `json:"substitute_group,omitempty"`
	Remark        string `json:"remark,omitempty"`
}

type bomOperationBody struct {
	SeqNo         int    `json:"seq_no,omitempty"`
	OperationType string `json:"operation_type" required:"true"`
	Name          string `json:"name" required:"true"`
	WorkCenter    string `json:"work_center,omitempty"`
	SetupMinutes  string `json:"setup_minutes,omitempty"`
	RunMinutes    string `json:"run_minutes,omitempty"`
	CostMode      string `json:"cost_mode,omitempty" doc:"TIME / PIECE / FIXED"`
	CostRate      string `json:"cost_rate,omitempty"`
	Remark        string `json:"remark,omitempty"`
}

type bomBody struct {
	ProductID     string             `json:"product_id" required:"true"`
	Version       string             `json:"version,omitempty"`
	Name          string             `json:"name" required:"true"`
	BaseQty       string             `json:"base_qty,omitempty"`
	Status        string             `json:"status,omitempty"`
	EffectiveFrom string             `json:"effective_from,omitempty"`
	EffectiveTo   string             `json:"effective_to,omitempty"`
	Remark        string             `json:"remark,omitempty"`
	VersionNo     int                `json:"version_no,omitempty"`
	Lines         []bomLineBody      `json:"lines" required:"true"`
	Operations    []bomOperationBody `json:"operations,omitempty"`
}

type bomListRequest struct {
	ProductID   string `query:"product_id"`
	Status      string `query:"status"`
	Q           string `query:"q"`
	ComponentID string `query:"component_id"`
}

type bomIDRequest struct {
	ID string `path:"id" required:"true"`
}

type bomCostRequest struct {
	ID       string `path:"id" required:"true"`
	Quantity string `query:"quantity"`
	Basis    string `query:"basis"`
}

type bomUsageRequest struct {
	ComponentID string `query:"component_id" required:"true"`
}

type workOrderBody struct {
	ProductID    string         `json:"product_id,omitempty"`
	BOMID        string         `json:"bom_id,omitempty"`
	WarehouseID  string         `json:"warehouse_id,omitempty"`
	PartnerID    string         `json:"partner_id,omitempty"`
	SourceDocID  string         `json:"source_doc_id,omitempty"`
	PlannedQty   string         `json:"planned_qty" required:"true"`
	PlannedStart string         `json:"planned_start,omitempty"`
	PlannedEnd   string         `json:"planned_end,omitempty"`
	CustomFields map[string]any `json:"custom_fields,omitempty"`
	Remark       string         `json:"remark,omitempty"`
}

type workOrderUpdateBody struct {
	PlannedQty   string         `json:"planned_qty,omitempty"`
	PlannedStart string         `json:"planned_start,omitempty"`
	PlannedEnd   string         `json:"planned_end,omitempty"`
	CustomFields map[string]any `json:"custom_fields,omitempty"`
	Remark       string         `json:"remark,omitempty"`
	Version      int            `json:"version,omitempty"`
}

type workOrderListRequest struct {
	Status    string `query:"status"`
	ProductID string `query:"product_id"`
	SourceID  string `query:"source_doc_id"`
	Q         string `query:"q"`
	From      string `query:"from"`
	To        string `query:"to"`
}

type workOrderIDRequest struct {
	ID string `path:"id" required:"true"`
}

type materialLineBody struct {
	MaterialID string `json:"material_id" required:"true"`
	Quantity   string `json:"quantity" required:"true"`
	BatchNo    string `json:"batch_no,omitempty"`
}

type materialMovementBody struct {
	WarehouseID string             `json:"warehouse_id,omitempty"`
	OccurredAt  string             `json:"occurred_at,omitempty"`
	Remark      string             `json:"remark,omitempty"`
	Lines       []materialLineBody `json:"lines" required:"true"`
}

type reportBody struct {
	OperationID  string         `json:"operation_id" required:"true"`
	GoodQty      string         `json:"good_qty,omitempty"`
	ScrapQty     string         `json:"scrap_qty,omitempty"`
	OperatorID   string         `json:"operator_id,omitempty"`
	StartedAt    string         `json:"started_at,omitempty"`
	FinishedAt   string         `json:"finished_at,omitempty"`
	CustomFields map[string]any `json:"custom_fields,omitempty"`
	Remark       string         `json:"remark,omitempty"`
}

type completionBody struct {
	Quantity    string `json:"quantity" required:"true"`
	WarehouseID string `json:"warehouse_id" required:"true"`
	BatchNo     string `json:"batch_no,omitempty"`
	OccurredAt  string `json:"occurred_at,omitempty"`
	Remark      string `json:"remark,omitempty"`
}

type workOrderActionRequest struct {
	ID string `path:"id" required:"true"`
}

/* ------------------------------------------------------------------ */
/* Registration                                                       */
/* ------------------------------------------------------------------ */

// Register mounts BOM and work-order endpoints.
func Register(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.bom.list", Method: http.MethodGet, Path: "/api/v1/bom",
		Summary: "List BOMs", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *bomListRequest) (*httpx.List[BOMSummaryDTO], error) {
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermBOMView); err != nil {
			return nil, err
		}
		filter := BOMListFilter{Status: strings.ToUpper(strings.TrimSpace(in.Status)), Q: strings.TrimSpace(in.Q)}
		if filter.ProductID, err = optionalIDString(in.ProductID); err != nil {
			return nil, err
		}
		if filter.ComponentID, err = optionalIDString(in.ComponentID); err != nil {
			return nil, err
		}
		out, err := svc.ListBOM(ctx, tenantID, filter)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, httpx.DefaultPagination(), int64(len(out))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.bom.create", Method: http.MethodPost, Path: "/api/v1/bom",
		Summary: "Create a BOM", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *struct{ Body bomBody }) (*httpx.Item[BOMDTO], error) {
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermBOMCreate); err != nil {
			return nil, err
		}
		input, err := parseBOMBody(in.Body)
		if err != nil {
			return nil, err
		}
		out, err := svc.CreateBOM(ctx, actor, input)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.bom.get", Method: http.MethodGet, Path: "/api/v1/bom/{id}",
		Summary: "Get a BOM", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *bomIDRequest) (*httpx.Item[BOMDTO], error) {
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermBOMView); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		out, err := svc.GetBOM(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		if caps := authx.CapabilitiesFrom(ctx); caps == nil || !caps.Has(PermBOMViewCost) {
			for index := range out.Operations {
				out.Operations[index].CostRate = "***"
			}
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.bom.update", Method: http.MethodPut, Path: "/api/v1/bom/{id}",
		Summary: "Update a draft BOM", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id" required:"true"`
		Body bomBody
	}) (*httpx.Item[BOMDTO], error) {
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermBOMEdit); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		input, err := parseBOMBody(in.Body)
		if err != nil {
			return nil, err
		}
		out, err := svc.UpdateBOM(ctx, actor, id, input)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.bom.activate", Method: http.MethodPost, Path: "/api/v1/bom/{id}/activate",
		Summary: "Activate a BOM version", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id" required:"true"`
		Body struct {
			VersionNo int `json:"version_no,omitempty"`
		}
	}) (*httpx.Item[BOMDTO], error) {
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermBOMActivate); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		out, err := svc.ActivateBOM(ctx, actor, id, in.Body.VersionNo)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.bom.deactivate", Method: http.MethodPost, Path: "/api/v1/bom/{id}/deactivate",
		Summary: "Deactivate a BOM version", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id" required:"true"`
		Body struct {
			VersionNo int `json:"version_no,omitempty"`
		}
	}) (*httpx.Item[BOMDTO], error) {
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermBOMActivate); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		out, err := svc.DeactivateBOM(ctx, actor, id, in.Body.VersionNo)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.bom.cost", Method: http.MethodGet, Path: "/api/v1/bom/{id}/cost",
		Summary: "Simulate BOM cost", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *bomCostRequest) (*httpx.Item[CostSimulationDTO], error) {
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermBOMViewCost); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		quantity, err := parseOptionalInt(in.Quantity, "quantity")
		if err != nil {
			return nil, err
		}
		out, err := svc.SimulateCost(ctx, tenantID, id, CostSimulationInput{Quantity: quantity, Basis: in.Basis})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.bom.usage", Method: http.MethodGet, Path: "/api/v1/bom/usage",
		Summary: "Find active BOMs using a component", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *bomUsageRequest) (*httpx.List[ReverseUsageDTO], error) {
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermBOMView); err != nil {
			return nil, err
		}
		componentID, err := parseID(in.ComponentID, "component_id")
		if err != nil {
			return nil, err
		}
		out, err := svc.ReverseUsage(ctx, tenantID, componentID)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, httpx.DefaultPagination(), int64(len(out))), nil
	})

	registerWorkOrders(api, svc)
	registerBOMExplode(api, svc)
	registerProductionDocuments(api, svc)
}

func registerWorkOrders(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.work_orders.list", Method: http.MethodGet, Path: "/api/v1/work-orders",
		Summary: "List work orders", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *workOrderListRequest) (*httpx.List[WorkOrderSummaryDTO], error) {
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermWOView); err != nil {
			return nil, err
		}
		filter, err := parseWorkOrderFilter(in)
		if err != nil {
			return nil, err
		}
		out, err := svc.ListWorkOrders(ctx, tenantID, authx.CapabilitiesFrom(ctx), filter)
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, httpx.DefaultPagination(), int64(len(out))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.work_orders.create", Method: http.MethodPost, Path: "/api/v1/work-orders",
		Summary: "Create a work order", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *struct{ Body workOrderBody }) (*httpx.Item[WorkOrderDTO], error) {
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermWOCreate); err != nil {
			return nil, err
		}
		input, err := parseWorkOrderBody(in.Body)
		if err != nil {
			return nil, err
		}
		out, err := svc.CreateWorkOrder(ctx, actor, authx.CapabilitiesFrom(ctx), input)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.work_orders.get", Method: http.MethodGet, Path: "/api/v1/work-orders/{id}",
		Summary: "Get a work order", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *workOrderIDRequest) (*httpx.Item[WorkOrderDTO], error) {
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermWOView); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		out, err := svc.GetWorkOrder(ctx, tenantID, authx.CapabilitiesFrom(ctx), id)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.work_orders.update", Method: http.MethodPut, Path: "/api/v1/work-orders/{id}",
		Summary: "Update a draft work order", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id" required:"true"`
		Body workOrderUpdateBody
	}) (*httpx.Item[WorkOrderDTO], error) {
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermWOEdit); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		update, err := parseWorkOrderUpdate(in.Body)
		if err != nil {
			return nil, err
		}
		out, err := svc.UpdateWorkOrder(ctx, actor, authx.CapabilitiesFrom(ctx), id, update)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.work_orders.delete", Method: http.MethodDelete, Path: "/api/v1/work-orders/{id}",
		Summary: "Delete a draft work order", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *workOrderIDRequest) (*httpx.Item[map[string]string], error) {
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermWOEdit); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		if err := svc.DeleteWorkOrder(ctx, tenantID, authx.CapabilitiesFrom(ctx), id); err != nil {
			return nil, err
		}
		svc.RecordAudit(ctx, audit.Actor{TenantID: tenantID, UserID: authx.CapabilitiesFrom(ctx).UserID, TraceID: httpx.TraceFrom(ctx)},
			"DELETE", "mfg_work_order", id, map[string]string{"id": idString(id)})
		return httpx.NewItem(httpx.TraceFrom(ctx), map[string]string{"id": idString(id)}), nil
	})

	action := func(operationID, path, permission string, fn func(context.Context, audit.Actor, int64) (*WorkOrderDTO, error)) {
		huma.Register(api, huma.Operation{
			OperationID: operationID, Method: http.MethodPost, Path: path,
			Summary: operationID, Tags: []string{"manufacturing"},
			Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
		}, func(ctx context.Context, in *workOrderActionRequest) (*httpx.Item[WorkOrderDTO], error) {
			actor, err := actorFrom(ctx)
			if err != nil {
				return nil, err
			}
			if err := requirePerm(ctx, permission); err != nil {
				return nil, err
			}
			id, err := parseID(in.ID, "id")
			if err != nil {
				return nil, err
			}
			out, err := fn(ctx, actor, id)
			if err != nil {
				return nil, err
			}
			actionName := strings.ToUpper(operationID[strings.LastIndex(operationID, ".")+1:])
			svc.RecordAudit(ctx, actor, actionName, "mfg_work_order", id, out)
			return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
		})
	}
	action("manufacturing.work_orders.release", "/api/v1/work-orders/{id}/release", PermWORelease,
		func(ctx context.Context, actor audit.Actor, id int64) (*WorkOrderDTO, error) {
			return svc.ReleaseWorkOrder(ctx, actor.TenantID, authx.CapabilitiesFrom(ctx), id)
		})
	action("manufacturing.work_orders.start", "/api/v1/work-orders/{id}/start", PermWOIssue,
		func(ctx context.Context, actor audit.Actor, id int64) (*WorkOrderDTO, error) {
			return svc.StartWorkOrder(ctx, actor.TenantID, authx.CapabilitiesFrom(ctx), id)
		})
	action("manufacturing.work_orders.close", "/api/v1/work-orders/{id}/close", PermWOClose,
		func(ctx context.Context, actor audit.Actor, id int64) (*WorkOrderDTO, error) {
			return svc.CloseWorkOrder(ctx, actor.TenantID, authx.CapabilitiesFrom(ctx), id)
		})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.work_orders.issue", Method: http.MethodPost, Path: "/api/v1/work-orders/{id}/issue",
		Summary: "Issue materials to a work order", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id" required:"true"`
		Body materialMovementBody
	}) (*httpx.Item[WorkOrderDTO], error) {
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermWOIssue); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		movement, err := parseMaterialMovement(in.Body)
		if err != nil {
			return nil, err
		}
		out, err := svc.IssueMaterials(ctx, actor, authx.CapabilitiesFrom(ctx), id, movement)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.work_orders.return", Method: http.MethodPost, Path: "/api/v1/work-orders/{id}/return",
		Summary: "Return materials from a work order", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id" required:"true"`
		Body materialMovementBody
	}) (*httpx.Item[WorkOrderDTO], error) {
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermWOIssue); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		movement, err := parseMaterialMovement(in.Body)
		if err != nil {
			return nil, err
		}
		out, err := svc.ReturnMaterials(ctx, actor, authx.CapabilitiesFrom(ctx), id, movement)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.work_orders.report", Method: http.MethodPost, Path: "/api/v1/work-orders/{id}/report",
		Summary: "Report operation progress", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id" required:"true"`
		Body reportBody
	}) (*httpx.Item[WorkOrderDTO], error) {
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermWOReport); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		report, err := parseReportBody(in.Body)
		if err != nil {
			return nil, err
		}
		out, err := svc.ReportOperation(ctx, actor, authx.CapabilitiesFrom(ctx), id, report)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.work_orders.complete", Method: http.MethodPost, Path: "/api/v1/work-orders/{id}/complete",
		Summary: "Post finished goods", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *struct {
		ID   string `path:"id" required:"true"`
		Body completionBody
	}) (*httpx.Item[WorkOrderDTO], error) {
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermWOComplete); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		completion, err := parseCompletionBody(in.Body)
		if err != nil {
			return nil, err
		}
		out, err := svc.CompleteWorkOrder(ctx, actor, authx.CapabilitiesFrom(ctx), id, completion)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.shortage.list", Method: http.MethodGet, Path: "/api/v1/manufacturing/shortage",
		Summary: "Component shortage analysis", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, _ *struct{}) (*httpx.List[ShortageRowDTO], error) {
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermWOView); err != nil {
			return nil, err
		}
		out, err := svc.ShortageReport(ctx, tenantID, authx.CapabilitiesFrom(ctx))
		if err != nil {
			return nil, err
		}
		return httpx.NewList(httpx.TraceFrom(ctx), out, httpx.DefaultPagination(), int64(len(out))), nil
	})
}

/* ------------------------------------------------------------------ */
/* Parsing                                                            */
/* ------------------------------------------------------------------ */

func parseBOMBody(body bomBody) (BOMInput, error) {
	productID, err := parseID(body.ProductID, "product_id")
	if err != nil {
		return BOMInput{}, err
	}
	baseQty, err := parseOptionalDecimal(body.BaseQty, "base_qty")
	if err != nil {
		return BOMInput{}, err
	}
	input := BOMInput{
		ProductID: productID, Version: body.Version, Name: body.Name, BaseQty: baseQty,
		Status: body.Status, Remark: body.Remark, VersionNo: body.VersionNo,
	}
	if input.EffectiveFrom, err = parseOptionalDate(body.EffectiveFrom, "effective_from"); err != nil {
		return BOMInput{}, err
	}
	if input.EffectiveTo, err = parseOptionalDate(body.EffectiveTo, "effective_to"); err != nil {
		return BOMInput{}, err
	}
	for index, raw := range body.Lines {
		line := BOMLineInput{SKUID: 0, UnitID: 0, IsOptional: raw.IsOptional,
			SubstituteGrp: raw.SubstituteGrp, Remark: raw.Remark}
		if line.ProductID, err = parseID(raw.ProductID, fmtField("lines[%d].product_id", index)); err != nil {
			return BOMInput{}, err
		}
		if line.SKUID, err = optionalIDString(raw.SKUID); err != nil {
			return BOMInput{}, err
		}
		if line.UnitID, err = optionalIDString(raw.UnitID); err != nil {
			return BOMInput{}, err
		}
		if line.QtyPer, err = dec.Parse(raw.QtyPer); err != nil {
			return BOMInput{}, apperr.Validation(fmtField("lines[%d].qty_per", index) + " must be a decimal")
		}
		if err := dec.Positive(line.QtyPer, "qty_per"); err != nil {
			return BOMInput{}, err
		}
		line.ScrapRate, err = dec.ParseOrZero(raw.ScrapRate)
		if err != nil {
			return BOMInput{}, apperr.Validation(fmtField("lines[%d].scrap_rate", index) + " must be a decimal")
		}
		input.Lines = append(input.Lines, line)
	}
	for index, raw := range body.Operations {
		op := BOMOperationInput{SeqNo: raw.SeqNo, OperationType: raw.OperationType,
			Name: raw.Name, WorkCenter: raw.WorkCenter, CostMode: raw.CostMode, Remark: raw.Remark}
		if op.SetupMinutes, err = dec.ParseOrZero(raw.SetupMinutes); err != nil {
			return BOMInput{}, apperr.Validation(fmtField("operations[%d].setup_minutes", index) + " must be a decimal")
		}
		if op.RunMinutes, err = dec.ParseOrZero(raw.RunMinutes); err != nil {
			return BOMInput{}, apperr.Validation(fmtField("operations[%d].run_minutes", index) + " must be a decimal")
		}
		if op.CostRate, err = dec.ParseOrZero(raw.CostRate); err != nil {
			return BOMInput{}, apperr.Validation(fmtField("operations[%d].cost_rate", index) + " must be a decimal")
		}
		input.Operations = append(input.Operations, op)
	}
	return input, nil
}

func parseWorkOrderBody(body workOrderBody) (WorkOrderInput, error) {
	planned, err := dec.Parse(body.PlannedQty)
	if err != nil {
		return WorkOrderInput{}, apperr.Validation("planned_qty must be a decimal")
	}
	if err := dec.Positive(planned, "planned_qty"); err != nil {
		return WorkOrderInput{}, err
	}
	input := WorkOrderInput{PlannedQty: planned, CustomFields: body.CustomFields, Remark: body.Remark}
	if input.ProductID, err = optionalIDString(body.ProductID); err != nil {
		return WorkOrderInput{}, err
	}
	if input.BOMID, err = optionalIDString(body.BOMID); err != nil {
		return WorkOrderInput{}, err
	}
	if input.WarehouseID, err = optionalIDString(body.WarehouseID); err != nil {
		return WorkOrderInput{}, err
	}
	if input.PartnerID, err = optionalIDString(body.PartnerID); err != nil {
		return WorkOrderInput{}, err
	}
	if input.SourceDocID, err = optionalIDString(body.SourceDocID); err != nil {
		return WorkOrderInput{}, err
	}
	if input.PlannedStart, err = parseOptionalDate(body.PlannedStart, "planned_start"); err != nil {
		return WorkOrderInput{}, err
	}
	if input.PlannedEnd, err = parseOptionalDate(body.PlannedEnd, "planned_end"); err != nil {
		return WorkOrderInput{}, err
	}
	return input, nil
}

func parseWorkOrderUpdate(body workOrderUpdateBody) (WorkOrderUpdate, error) {
	update := WorkOrderUpdate{CustomFields: body.CustomFields, Version: body.Version}
	if strings.TrimSpace(body.PlannedQty) != "" {
		value, err := dec.Parse(body.PlannedQty)
		if err != nil {
			return WorkOrderUpdate{}, apperr.Validation("planned_qty must be a decimal")
		}
		update.PlannedQty = &value
	}
	var err error
	if update.PlannedStart, err = parseOptionalDate(body.PlannedStart, "planned_start"); err != nil {
		return WorkOrderUpdate{}, err
	}
	if update.PlannedEnd, err = parseOptionalDate(body.PlannedEnd, "planned_end"); err != nil {
		return WorkOrderUpdate{}, err
	}
	if strings.TrimSpace(body.Remark) != "" {
		update.Remark = &body.Remark
	}
	return update, nil
}

func parseMaterialMovement(body materialMovementBody) (MaterialMovementInput, error) {
	input := MaterialMovementInput{Remark: body.Remark}
	var err error
	if input.WarehouseID, err = optionalIDString(body.WarehouseID); err != nil {
		return MaterialMovementInput{}, err
	}
	occurred, err := parseOptionalDate(body.OccurredAt, "occurred_at")
	if err != nil {
		return MaterialMovementInput{}, err
	}
	if occurred != nil {
		input.OccurredAt = *occurred
	}
	if input.OccurredAt.IsZero() {
		input.OccurredAt = time.Now().UTC()
	}
	for index, raw := range body.Lines {
		line := IssueLineInput{BatchNo: raw.BatchNo}
		if line.MaterialID, err = parseID(raw.MaterialID, fmtField("lines[%d].material_id", index)); err != nil {
			return MaterialMovementInput{}, err
		}
		if line.Quantity, err = dec.Parse(raw.Quantity); err != nil {
			return MaterialMovementInput{}, apperr.Validation(fmtField("lines[%d].quantity", index) + " must be a decimal")
		}
		if err := dec.Positive(line.Quantity, "quantity"); err != nil {
			return MaterialMovementInput{}, err
		}
		input.Lines = append(input.Lines, line)
	}
	return input, nil
}

func parseReportBody(body reportBody) (ReportInput, error) {
	input := ReportInput{CustomFields: body.CustomFields, Remark: body.Remark}
	var err error
	if input.OperationID, err = parseID(body.OperationID, "operation_id"); err != nil {
		return ReportInput{}, err
	}
	if input.GoodQty, err = dec.ParseOrZero(body.GoodQty); err != nil {
		return ReportInput{}, apperr.Validation("good_qty must be a decimal")
	}
	if input.ScrapQty, err = dec.ParseOrZero(body.ScrapQty); err != nil {
		return ReportInput{}, apperr.Validation("scrap_qty must be a decimal")
	}
	if input.OperatorID, err = optionalIDString(body.OperatorID); err != nil {
		return ReportInput{}, err
	}
	if input.StartedAt, err = parseOptionalDateTime(body.StartedAt, "started_at"); err != nil {
		return ReportInput{}, err
	}
	if input.FinishedAt, err = parseOptionalDateTime(body.FinishedAt, "finished_at"); err != nil {
		return ReportInput{}, err
	}
	return input, nil
}

func parseCompletionBody(body completionBody) (CompletionInput, error) {
	input := CompletionInput{BatchNo: body.BatchNo, Remark: body.Remark}
	var err error
	if input.Quantity, err = dec.Parse(body.Quantity); err != nil {
		return CompletionInput{}, apperr.Validation("quantity must be a decimal")
	}
	if err := dec.Positive(input.Quantity, "quantity"); err != nil {
		return CompletionInput{}, err
	}
	if input.WarehouseID, err = parseID(body.WarehouseID, "warehouse_id"); err != nil {
		return CompletionInput{}, err
	}
	occurred, err := parseOptionalDate(body.OccurredAt, "occurred_at")
	if err != nil {
		return CompletionInput{}, err
	}
	if occurred != nil {
		input.OccurredAt = *occurred
	}
	if input.OccurredAt.IsZero() {
		input.OccurredAt = time.Now().UTC()
	}
	return input, nil
}

/* ------------------------------------------------------------------ */
/* Small helpers                                                      */
/* ------------------------------------------------------------------ */

func parseWorkOrderFilter(in *workOrderListRequest) (WorkOrderListFilter, error) {
	filter := WorkOrderListFilter{Status: strings.ToUpper(strings.TrimSpace(in.Status)), Q: strings.TrimSpace(in.Q)}
	var err error
	if filter.ProductID, err = optionalIDString(in.ProductID); err != nil {
		return WorkOrderListFilter{}, err
	}
	if filter.SourceID, err = optionalIDString(in.SourceID); err != nil {
		return WorkOrderListFilter{}, err
	}
	if filter.From, err = parseOptionalDate(in.From, "from"); err != nil {
		return WorkOrderListFilter{}, err
	}
	if filter.To, err = parseOptionalDate(in.To, "to"); err != nil {
		return WorkOrderListFilter{}, err
	}
	return filter, nil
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

func requirePerm(ctx context.Context, code string) error {
	caps := authx.CapabilitiesFrom(ctx)
	if caps == nil || !caps.Has(code) {
		return apperr.Forbidden("missing permission: " + code)
	}
	return nil
}

func optionalIDString(raw string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation("id must be a positive integer")
	}
	return id, nil
}

func parseOptionalInt(raw string, field string) (int64, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(trimmed, 10, 64)
	if err != nil || value < 0 {
		return 0, apperr.Validation(field + " must be a non-negative integer")
	}
	return value, nil
}

func parseOptionalDecimal(raw string, field string) (decimal.Decimal, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return decimal.Zero, nil
	}
	value, err := dec.Parse(trimmed)
	if err != nil {
		return decimal.Zero, apperr.Validation(field + " must be a decimal")
	}
	return value, nil
}

func parseOptionalDate(raw string, field string) (*time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	value, err := time.ParseInLocation("2006-01-02", trimmed, time.UTC)
	if err != nil {
		return nil, apperr.Validation(field + " must be YYYY-MM-DD")
	}
	return &value, nil
}

func parseOptionalDateTime(raw string, field string) (*time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		value, err := time.ParseInLocation(layout, trimmed, time.UTC)
		if err == nil {
			return &value, nil
		}
	}
	return nil, apperr.Validation(field + " must be RFC3339 or YYYY-MM-DD HH:MM:SS")
}

func fmtField(format string, index int) string {
	return strings.Replace(format, "%d", strconv.Itoa(index), 1)
}

type bomExplodeRequest struct {
	ID       string `path:"id" required:"true"`
	Quantity string `query:"quantity"`
	MaxDepth string `query:"max_depth" doc:"1-5, default 5"`
}

func registerBOMExplode(api huma.API, svc *Service) {
	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.bom.explode", Method: http.MethodGet, Path: "/api/v1/bom/{id}/explode",
		Summary: "Explode a multi-level BOM", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *bomExplodeRequest) (*httpx.Item[BOMExplosionDTO], error) {
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		if err := requirePerm(ctx, PermBOMView); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		quantity, err := parseOptionalInt(in.Quantity, "quantity")
		if err != nil {
			return nil, err
		}
		depth, err := parseOptionalInt(in.MaxDepth, "max_depth")
		if err != nil {
			return nil, err
		}
		if depth > 5 {
			return nil, apperr.Validation("max_depth must be <= 5")
		}
		out, err := svc.ExplodeBOM(ctx, tenantID, authx.CapabilitiesFrom(ctx), id, quantity, int(depth))
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})
}

type productionDocumentListRequest struct {
	DocType     string `query:"doc_type"`
	Status      string `query:"status"`
	WarehouseID string `query:"warehouse_id"`
	From        string `query:"from"`
	To          string `query:"to"`
	Q           string `query:"q"`
	Page        string `query:"page"`
	PageSize    string `query:"page_size"`
}

type productionDocumentRequest struct {
	ID      string `path:"id" required:"true"`
	DocType string `query:"doc_type" required:"true"`
}

// registerProductionDocuments exposes read-only production documents for the
// shared document center. Create/update stays on the work-order workflow.
func registerProductionDocuments(api huma.API, svc *Service) {
	proj := policy.New()
	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.documents.list", Method: http.MethodGet, Path: "/api/v1/manufacturing/documents",
		Summary: "List production documents", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *productionDocumentListRequest) (*httpx.List[httpx.Projected[purchasing.DocumentSummaryDTO]], error) {
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		if err := requirePerm(ctx, PermWOView); err != nil {
			return nil, err
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		filter := ProductionDocFilter{Status: strings.ToUpper(strings.TrimSpace(in.Status)), Q: strings.TrimSpace(in.Q)}
		docType := strings.ToUpper(strings.TrimSpace(in.DocType))
		if docType != "" && !IsProductionDocType(docType) {
			return nil, apperr.Validation("doc_type must be PRODUCTION_ISSUE, PRODUCTION_RETURN or PRODUCTION_RECEIPT")
		}
		filter.DocType = docType
		if filter.WarehouseID, err = optionalIDString(in.WarehouseID); err != nil {
			return nil, err
		}
		if filter.From, err = parseOptionalDate(in.From, "from"); err != nil {
			return nil, err
		}
		if filter.To, err = parseOptionalDate(in.To, "to"); err != nil {
			return nil, err
		}
		rows, total, err := svc.ListProductionDocuments(ctx, tenantID, caps, filter, page)
		if err != nil {
			return nil, err
		}
		items := make([]httpx.Projected[purchasing.DocumentSummaryDTO], 0, len(rows))
		for _, row := range rows {
			items = append(items, httpx.NewProjected[purchasing.DocumentSummaryDTO](
				proj.Project("manufacturing.work_order", row, caps)))
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "manufacturing.documents.get", Method: http.MethodGet, Path: "/api/v1/manufacturing/documents/{id}",
		Summary: "Get a production document", Tags: []string{"manufacturing"},
		Security: secured, Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *productionDocumentRequest) (*httpx.Item[httpx.Projected[purchasing.DocumentDTO]], error) {
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		if err := requirePerm(ctx, PermWOView); err != nil {
			return nil, err
		}
		id, err := parseID(in.ID, "id")
		if err != nil {
			return nil, err
		}
		doc, err := svc.GetProductionDocument(ctx, tenantID, caps, in.DocType, id)
		if err != nil {
			return nil, err
		}
		projected := proj.Project("manufacturing.work_order", doc, caps)
		return httpx.NewItem(httpx.TraceFrom(ctx), httpx.NewProjected[purchasing.DocumentDTO](projected)), nil
	})
}
