package finance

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
)

var secured = []map[string][]string{{"bearerAuth": {}}}

type accountListRequest struct {
	Q           string `query:"q"`
	AccountType string `query:"account_type"`
	Enabled     string `query:"enabled"`
	Page        string `query:"page"`
	PageSize    string `query:"page_size"`
}

type accountBody struct {
	Name          string `json:"name" required:"true"`
	AccountType   string `json:"account_type" required:"true" doc:"CASH / BANK / WECHAT / ALIPAY / OTHER"`
	InitialAmount string `json:"initial_amount,omitempty" doc:"Decimal string; only applied on create"`
	Enabled       *bool  `json:"enabled,omitempty"`
}

type createAccountRequest struct{ Body accountBody }
type updateAccountRequest struct {
	ID   string `path:"id" required:"true"`
	Body accountBody
}

type accountIDRequest struct {
	ID string `path:"id" required:"true"`
}

type accountLedgerRequest struct {
	ID       string `path:"id" required:"true"`
	From     string `query:"from" doc:"YYYY-MM-DD inclusive"`
	To       string `query:"to" doc:"YYYY-MM-DD inclusive"`
	Page     string `query:"page"`
	PageSize string `query:"page_size"`
}

type paymentListRequest struct {
	PaymentType string `query:"payment_type" doc:"RECEIPT / PAYMENT / TRANSFER_FUND"`
	PartnerID   string `query:"partner_id"`
	Status      string `query:"status"`
	From        string `query:"from" doc:"YYYY-MM-DD inclusive"`
	To          string `query:"to" doc:"YYYY-MM-DD inclusive"`
	Q           string `query:"q"`
	Page        string `query:"page"`
	PageSize    string `query:"page_size"`
}

type allocationBody struct {
	BillID string `json:"bill_id" required:"true"`
	Amount string `json:"amount" required:"true" doc:"Decimal string > 0"`
}

type creditBody struct {
	ReturnBillID string `json:"return_bill_id" required:"true" doc:"Return bill supplying the credit"`
	TargetBillID string `json:"target_bill_id" required:"true" doc:"Bill the credit settles"`
	Amount       string `json:"amount" required:"true" doc:"Decimal string > 0"`
}

type paymentBody struct {
	PaymentType       string           `json:"payment_type,omitempty" doc:"RECEIPT / PAYMENT / TRANSFER_FUND"`
	PartnerID         string           `json:"partner_id,omitempty"`
	AccountID         string           `json:"account_id" required:"true"`
	TargetAccountID   string           `json:"target_account_id,omitempty" doc:"TRANSFER_FUND only"`
	Amount            string           `json:"amount" required:"true" doc:"Decimal string > 0"`
	DocDate           string           `json:"doc_date" required:"true" doc:"YYYY-MM-DD"`
	Remark            string           `json:"remark,omitempty"`
	SerialNo          string           `json:"serial_no,omitempty" doc:"Bank/wallet transaction reference"`
	AttachmentFileIDs []string         `json:"attachment_file_ids,omitempty" doc:"Voucher image/PDF file ids"`
	Version           int              `json:"version,omitempty" doc:"Required on update"`
	Allocations       []allocationBody `json:"allocations,omitempty"`
	Credits           []creditBody     `json:"credits,omitempty" doc:"Return credits applied alongside cash"`
}

type createPaymentRequest struct{ Body paymentBody }
type updatePaymentRequest struct {
	ID   string `path:"id" required:"true"`
	Body paymentBody
}

type paymentIDRequest struct {
	ID string `path:"id" required:"true"`
}

type arapRequest struct {
	Type      string `query:"type" required:"true" doc:"AR or AP"`
	PartnerID string `query:"partner_id"`
	From      string `query:"from" doc:"YYYY-MM-DD inclusive"`
	To        string `query:"to" doc:"YYYY-MM-DD inclusive"`
	Page      string `query:"page"`
	PageSize  string `query:"page_size"`
}

type agingRequest struct {
	Type      string `query:"type" required:"true" doc:"AR or AP"`
	AsOf      string `query:"as_of" doc:"YYYY-MM-DD; defaults to today"`
	PartnerID string `query:"partner_id"`
}

type generalLedgerRequest struct {
	From string `query:"from" doc:"YYYY-MM-DD inclusive; defaults to the first day of the period"`
	To   string `query:"to" doc:"YYYY-MM-DD inclusive; defaults to today"`
}

type chainLedgerRequest struct {
	AccountID string `query:"account_id" doc:"Optional finance account id; omitted means all visible accounts"`
	From      string `query:"from" doc:"YYYY-MM-DD inclusive; omitted starts from the initial amount"`
	To        string `query:"to" doc:"YYYY-MM-DD inclusive; defaults to today"`
	Page      string `query:"page"`
	PageSize  string `query:"page_size"`
}

// Register mounts the finance endpoints.
func Register(api huma.API, svc *Service) {
	proj := policy.New()

	huma.Register(api, huma.Operation{
		OperationID: "finance.account.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/accounts",
		Summary:     "List finance accounts (balance masked by policy)",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermAccountView)},
	}, func(ctx context.Context, in *accountListRequest) (*httpx.List[httpx.Projected[AccountDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		filter, err := accountFilter(in)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, total, err := svc.ListAccounts(ctx, tenantID, caps, filter, page)
		if err != nil {
			return nil, err
		}
		items := make([]httpx.Projected[AccountDTO], 0, len(out))
		for _, item := range out {
			items = append(items, httpx.NewProjected[AccountDTO](proj.Project(PolicyAccount, item, caps)))
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.account.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/accounts",
		Summary:     "Create a finance account",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermAccountCreate)},
	}, func(ctx context.Context, in *createAccountRequest) (*httpx.Item[httpx.Projected[AccountDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		input, err := accountInput(in.Body, false)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.CreateAccount(ctx, actor, input)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		return httpx.NewItem(httpx.TraceFrom(ctx),
			httpx.NewProjected[AccountDTO](proj.Project(PolicyAccount, *out, caps))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.account.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/accounts/{id}",
		Summary:     "Get a finance account",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermAccountView)},
	}, func(ctx context.Context, in *accountIDRequest) (*httpx.Item[httpx.Projected[AccountDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, err := svc.GetAccount(ctx, tenantID, caps, id)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx),
			httpx.NewProjected[AccountDTO](proj.Project(PolicyAccount, *out, caps))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.account.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/accounts/{id}",
		Summary:     "Update account name/type/enabled (balance is immutable)",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermAccountEdit)},
	}, func(ctx context.Context, in *updateAccountRequest) (*httpx.Item[httpx.Projected[AccountDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		input, err := accountInput(in.Body, true)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, err := svc.UpdateAccount(ctx, actor, caps, id, input)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx),
			httpx.NewProjected[AccountDTO](proj.Project(PolicyAccount, *out, caps))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.account.ledger",
		Method:      http.MethodGet,
		Path:        "/api/v1/accounts/{id}/ledger",
		Summary:     "Account ledger of approved receipts/payments/transfers",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermAccountView)},
	}, func(ctx context.Context, in *accountLedgerRequest) (*httpx.List[httpx.Projected[LedgerRowDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		from, to, err := parseDateRange(in.From, in.To)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, total, err := svc.AccountLedger(ctx, tenantID, caps, id, LedgerFilter{From: from, To: to}, page)
		if err != nil {
			return nil, err
		}
		items := make([]httpx.Projected[LedgerRowDTO], 0, len(out))
		for _, item := range out {
			items = append(items, httpx.NewProjected[LedgerRowDTO](proj.Project(PolicyAccount, item, caps)))
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.payment.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/payments",
		Summary:     "List receipts, payments and fund transfers (data-scoped)",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermPaymentView)},
	}, func(ctx context.Context, in *paymentListRequest) (*httpx.List[httpx.Projected[PaymentSummaryDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		filter, err := paymentFilter(in)
		if err != nil {
			return nil, err
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, total, err := svc.ListPayments(ctx, tenantID, caps, filter, page)
		if err != nil {
			return nil, err
		}
		items := make([]httpx.Projected[PaymentSummaryDTO], 0, len(out))
		for _, item := range out {
			items = append(items, httpx.NewProjected[PaymentSummaryDTO](
				proj.Project(PolicyPayment, item, caps)))
		}
		return httpx.NewList(httpx.TraceFrom(ctx), items, page, total), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.payment.create",
		Method:      http.MethodPost,
		Path:        "/api/v1/payments",
		Summary:     "Create a draft receipt, payment or fund transfer",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAuth()},
	}, func(ctx context.Context, in *createPaymentRequest) (*httpx.Item[httpx.Projected[PaymentDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		input, err := paymentInput(in.Body)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		if err := requirePaymentPerm(caps, input.PaymentType, "create"); err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.CreatePayment(ctx, tenantID, caps, actor, input)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx),
			httpx.NewProjected[PaymentDTO](proj.Project(PolicyPayment, *out, caps))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.payment.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/payments/{id}",
		Summary:     "Get a receipt/payment/transfer with allocations",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermPaymentView)},
	}, func(ctx context.Context, in *paymentIDRequest) (*httpx.Item[httpx.Projected[PaymentDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, err := svc.GetPayment(ctx, tenantID, caps, id)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx),
			httpx.NewProjected[PaymentDTO](proj.Project(PolicyPayment, *out, caps))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.payment.update",
		Method:      http.MethodPut,
		Path:        "/api/v1/payments/{id}",
		Summary:     "Update a draft receipt/payment/transfer",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermPaymentEdit)},
	}, func(ctx context.Context, in *updatePaymentRequest) (*httpx.Item[httpx.Projected[PaymentDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		id, err := parseID(in.ID)
		if err != nil {
			return nil, err
		}
		input, err := paymentInput(in.Body)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		if err := requirePaymentPerm(caps, input.PaymentType, "edit"); err != nil {
			return nil, err
		}
		actor, err := actorFrom(ctx)
		if err != nil {
			return nil, err
		}
		out, err := svc.UpdatePayment(ctx, tenantID, caps, actor, id, input)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx),
			httpx.NewProjected[PaymentDTO](proj.Project(PolicyPayment, *out, caps))), nil
	})

	registerPaymentAction(api, svc, proj, "submit", "finance.payment.submit", "Submit a draft (compatibility no-op)", PermPaymentEdit)
	registerPaymentAction(api, svc, proj, "unapprove", "finance.payment.unapprove", "Unapprove and reverse a payment", PermPaymentApprove, PermTransferApprov)
	registerPaymentAction(api, svc, proj, "void", "finance.payment.void", "Void a payment (reverses when approved)", PermPaymentVoid)

	huma.Register(api, huma.Operation{
		OperationID: "finance.payment.approve",
		Method:      http.MethodPost,
		Path:        "/api/v1/payments/{id}/approve",
		Summary:     "Approve a payment, moving account balances and allocations",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAnyPerm(PermPaymentApprove, PermTransferApprov)},
	}, func(ctx context.Context, in *paymentIDRequest) (*httpx.Item[httpx.Projected[PaymentDTO]], error) {
		return paymentTransition(ctx, svc, proj, in.ID, "approve")
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.arap.list",
		Method:      http.MethodGet,
		Path:        "/api/v1/ar-ap",
		Summary:     "List AR/AP bills with paid/open amounts and totals",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermARAPView)},
	}, func(ctx context.Context, in *arapRequest) (*httpx.Item[httpx.Projected[ARAPPageDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		filter, err := arapFilter(in)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, total, err := svc.ListARAP(ctx, tenantID, caps, filter, page)
		if err != nil {
			return nil, err
		}
		projected := proj.Project(PolicyARAP, *out, caps)
		body := httpx.Envelope[httpx.Projected[ARAPPageDTO]]{
			Data: httpx.NewProjected[ARAPPageDTO](projected),
			Meta: httpx.Meta{TraceID: httpx.TraceFrom(ctx), Page: page.Page, PageSize: page.PageSize, Total: total},
		}
		return &httpx.Item[httpx.Projected[ARAPPageDTO]]{Body: body}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.arap.aging",
		Method:      http.MethodGet,
		Path:        "/api/v1/ar-ap/aging",
		Summary:     "AR/AP aging buckets 0-30/31-60/61-90/90+",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermARAPView)},
	}, func(ctx context.Context, in *agingRequest) (*httpx.Item[httpx.Projected[AgingResultDTO]], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		filter, err := agingFilter(in)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, err := svc.Aging(ctx, tenantID, caps, filter)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx),
			httpx.NewProjected[AgingResultDTO](proj.Project(PolicyARAP, *out, caps))), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.general_ledger.get",
		Method:      http.MethodGet,
		Path:        "/api/v1/finance/general-ledger",
		Summary:     "General ledger: enabled account balances, open AR/AP and period cash movements",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAnyPerm(PermAccountView, PermARAPView)},
	}, func(ctx context.Context, in *generalLedgerRequest) (*httpx.Item[GeneralLedgerDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		from, to, err := parseDateRange(in.From, in.To)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, err := svc.GeneralLedger(ctx, tenantID, caps, LedgerFilter{From: from, To: to})
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "finance.ledger.chain",
		Method:      http.MethodGet,
		Path:        "/api/v1/finance/ledger",
		Summary:     "Chronological chain ledger across all accounts or one account",
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequirePerm(PermAccountView)},
	}, func(ctx context.Context, in *chainLedgerRequest) (*httpx.Item[LedgerChainDTO], error) {
		if svc == nil {
			return nil, apperr.Internal("finance service is not configured")
		}
		var accountID int64
		var err error
		if strings.TrimSpace(in.AccountID) != "" {
			if accountID, err = parseID(in.AccountID); err != nil {
				return nil, apperr.Validation("account_id is invalid")
			}
		}
		from, to, err := parseDateRange(in.From, in.To)
		if err != nil {
			return nil, err
		}
		page, err := httpx.ParsePagination(in.Page, in.PageSize)
		if err != nil {
			return nil, err
		}
		tenantID, err := tenantFrom(ctx)
		if err != nil {
			return nil, err
		}
		caps := authx.CapabilitiesFrom(ctx)
		out, err := svc.LedgerChain(ctx, tenantID, caps,
			LedgerChainFilter{AccountID: accountID, From: from, To: to}, page)
		if err != nil {
			return nil, err
		}
		return httpx.NewItem(httpx.TraceFrom(ctx), *out), nil
	})

	registerPartnerStatements(api, svc)
	registerAccountAdjustments(api, svc)
}

func registerPaymentAction(api huma.API, svc *Service, proj *policy.Projector, action, operationID, summary string, permissions ...string) {
	huma.Register(api, huma.Operation{
		OperationID: operationID,
		Method:      http.MethodPost,
		Path:        "/api/v1/payments/{id}/" + action,
		Summary:     summary,
		Tags:        []string{"finance"},
		Security:    secured,
		Middlewares: huma.Middlewares{authx.RequireAnyPerm(permissions...)},
	}, func(ctx context.Context, in *paymentIDRequest) (*httpx.Item[httpx.Projected[PaymentDTO]], error) {
		return paymentTransition(ctx, svc, proj, in.ID, action)
	})
}

func paymentTransition(ctx context.Context, svc *Service, proj *policy.Projector, rawID, action string) (*httpx.Item[httpx.Projected[PaymentDTO]], error) {
	if svc == nil {
		return nil, apperr.Internal("finance service is not configured")
	}
	id, err := parseID(rawID)
	if err != nil {
		return nil, err
	}
	tenantID, err := tenantFrom(ctx)
	if err != nil {
		return nil, err
	}
	caps := authx.CapabilitiesFrom(ctx)
	if action != "submit" {
		paymentType, err := svc.PaymentType(ctx, tenantID, id)
		if err != nil {
			return nil, err
		}
		required := map[string]string{
			"approve":   "approve",
			"unapprove": "approve",
			"void":      "void",
		}[action]
		if required == "" {
			return nil, apperr.Internal("unknown payment action")
		}
		if err := requirePaymentPerm(caps, paymentType, required); err != nil {
			return nil, err
		}
	}
	actor, err := actorFrom(ctx)
	if err != nil {
		return nil, err
	}
	var out *PaymentDTO
	switch action {
	case "submit":
		out, err = svc.SubmitPayment(ctx, tenantID, caps, id)
	case "approve":
		out, err = svc.ApprovePayment(ctx, tenantID, caps, actor, id)
	case "unapprove":
		out, err = svc.UnapprovePayment(ctx, tenantID, caps, actor, id)
	case "void":
		out, err = svc.VoidPayment(ctx, tenantID, caps, actor, id)
	default:
		return nil, apperr.Internal("unknown payment action")
	}
	if err != nil {
		return nil, err
	}
	return httpx.NewItem(httpx.TraceFrom(ctx),
		httpx.NewProjected[PaymentDTO](proj.Project(PolicyPayment, *out, caps))), nil
}

func requirePaymentPerm(caps *authx.Capabilities, paymentType, action string) error {
	if paymentType == "" {
		paymentType = TypeReceipt
	}
	code := PermissionFor(paymentType, action)
	if code == "" || caps == nil || !caps.Has(code) {
		return apperr.Forbidden("missing permission: " + code)
	}
	return nil
}

func accountInput(body accountBody, update bool) (AccountInput, error) {
	in := AccountInput{Name: body.Name, AccountType: body.AccountType, Enabled: body.Enabled}
	if strings.TrimSpace(body.InitialAmount) != "" {
		value, err := dec.Parse(body.InitialAmount)
		if err != nil {
			return in, apperr.Validation("initial_amount is invalid")
		}
		in.InitialAmount = &value
	} else if !update {
		zero := decimal.Zero
		in.InitialAmount = &zero
	}
	return in, nil
}

func accountFilter(in *accountListRequest) (AccountFilter, error) {
	var f AccountFilter
	f.Q = strings.TrimSpace(in.Q)
	f.AccountType = strings.ToUpper(strings.TrimSpace(in.AccountType))
	if f.AccountType != "" {
		if err := ValidateAccountType(f.AccountType); err != nil {
			return f, err
		}
	}
	if strings.TrimSpace(in.Enabled) != "" {
		value, err := strconv.ParseBool(strings.TrimSpace(in.Enabled))
		if err != nil {
			return f, apperr.Validation("enabled must be true or false")
		}
		f.Enabled = &value
	}
	return f, nil
}

func paymentInput(body paymentBody) (PaymentInput, error) {
	in := PaymentInput{
		PaymentType: strings.TrimSpace(body.PaymentType),
		Remark:      strings.TrimSpace(body.Remark),
		SerialNo:    strings.TrimSpace(body.SerialNo),
		Version:     body.Version,
	}
	var err error
	if in.PartnerID, err = parseOptionalID(body.PartnerID); err != nil {
		return in, apperr.Validation("partner_id is invalid")
	}
	if in.AccountID, err = parseID(body.AccountID); err != nil {
		return in, apperr.Validation("account_id is invalid")
	}
	if in.TargetAccountID, err = parseOptionalID(body.TargetAccountID); err != nil {
		return in, apperr.Validation("target_account_id is invalid")
	}
	amount, err := dec.Parse(body.Amount)
	if err != nil {
		return in, apperr.Validation("amount is invalid")
	}
	in.Amount = amount
	if in.DocDate, err = parseDate(body.DocDate); err != nil {
		return in, apperr.Validation("doc_date must be YYYY-MM-DD")
	}
	if len(body.Allocations) > 0 {
		in.Allocations = make([]AllocationInput, 0, len(body.Allocations))
		for i, raw := range body.Allocations {
			billID, err := parseID(raw.BillID)
			if err != nil {
				return in, apperr.Validation("allocations[" + strconv.Itoa(i) + "].bill_id is invalid")
			}
			amount, err := dec.Parse(raw.Amount)
			if err != nil {
				return in, apperr.Validation("allocations[" + strconv.Itoa(i) + "].amount is invalid")
			}
			in.Allocations = append(in.Allocations, AllocationInput{BillID: billID, Amount: amount})
		}
	}
	if len(body.Credits) > 0 {
		in.Credits = make([]PaymentCreditInput, 0, len(body.Credits))
		for i, raw := range body.Credits {
			returnBillID, err := parseID(raw.ReturnBillID)
			if err != nil {
				return in, apperr.Validation("credits[" + strconv.Itoa(i) + "].return_bill_id is invalid")
			}
			targetBillID, err := parseID(raw.TargetBillID)
			if err != nil {
				return in, apperr.Validation("credits[" + strconv.Itoa(i) + "].target_bill_id is invalid")
			}
			amount, err := dec.Parse(raw.Amount)
			if err != nil {
				return in, apperr.Validation("credits[" + strconv.Itoa(i) + "].amount is invalid")
			}
			in.Credits = append(in.Credits, PaymentCreditInput{
				ReturnBillID: returnBillID,
				TargetBillID: targetBillID,
				Amount:       amount,
			})
		}
	}
	if len(body.AttachmentFileIDs) > 0 {
		in.AttachmentFileIDs = make([]int64, 0, len(body.AttachmentFileIDs))
		for i, raw := range body.AttachmentFileIDs {
			fileID, err := parseID(raw)
			if err != nil {
				return in, apperr.Validation("attachment_file_ids[" + strconv.Itoa(i) + "] is invalid")
			}
			in.AttachmentFileIDs = append(in.AttachmentFileIDs, fileID)
		}
	}
	return in, nil
}

func paymentFilter(in *paymentListRequest) (PaymentFilter, error) {
	var f PaymentFilter
	f.PaymentType = strings.ToUpper(strings.TrimSpace(in.PaymentType))
	switch f.PaymentType {
	case "", TypeReceipt, TypePayment, TypeTransfer:
	default:
		return f, apperr.Validation("payment_type must be RECEIPT, PAYMENT or TRANSFER_FUND")
	}
	f.Status = strings.ToUpper(strings.TrimSpace(in.Status))
	if f.Status != "" && !ValidPaymentStatus(f.Status) {
		return f, apperr.Validation("status is invalid")
	}
	f.Q = strings.TrimSpace(in.Q)
	var err error
	if f.PartnerID, err = parseOptionalID(in.PartnerID); err != nil {
		return f, apperr.Validation("partner_id is invalid")
	}
	if f.From, f.To, err = parseDateRange(in.From, in.To); err != nil {
		return f, err
	}
	return f, nil
}

func arapFilter(in *arapRequest) (ARAPFilter, error) {
	var f ARAPFilter
	f.Family = strings.ToUpper(strings.TrimSpace(in.Type))
	var err error
	if f.PartnerID, err = parseOptionalID(in.PartnerID); err != nil {
		return f, apperr.Validation("partner_id is invalid")
	}
	if f.From, f.To, err = parseDateRange(in.From, in.To); err != nil {
		return f, err
	}
	return f, nil
}

func agingFilter(in *agingRequest) (AgingFilter, error) {
	var f AgingFilter
	f.Family = strings.ToUpper(strings.TrimSpace(in.Type))
	var err error
	if f.PartnerID, err = parseOptionalID(in.PartnerID); err != nil {
		return f, apperr.Validation("partner_id is invalid")
	}
	if strings.TrimSpace(in.AsOf) != "" {
		if f.AsOf, err = parseDate(in.AsOf); err != nil {
			return f, apperr.Validation("as_of must be YYYY-MM-DD")
		}
	}
	return f, nil
}

func parseDateRange(fromRaw, toRaw string) (*time.Time, *time.Time, error) {
	var from, to *time.Time
	if strings.TrimSpace(fromRaw) != "" {
		value, err := parseDate(fromRaw)
		if err != nil {
			return nil, nil, apperr.Validation("from must be YYYY-MM-DD")
		}
		from = &value
	}
	if strings.TrimSpace(toRaw) != "" {
		value, err := parseDate(toRaw)
		if err != nil {
			return nil, nil, apperr.Validation("to must be YYYY-MM-DD")
		}
		to = &value
	}
	if from != nil && to != nil && to.Before(*from) {
		return nil, nil, apperr.Validation("to must be on or after from")
	}
	return from, to, nil
}

func parseDate(raw string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02", strings.TrimSpace(raw), time.UTC)
}

func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, apperr.Validation("id must be a positive integer string")
	}
	return id, nil
}

func parseOptionalID(raw string) (int64, error) {
	if strings.TrimSpace(raw) == "" {
		return 0, nil
	}
	return parseID(raw)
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
