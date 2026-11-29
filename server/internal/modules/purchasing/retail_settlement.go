package purchasing

import (
	"context"
	"database/sql"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/audit"
)

// RetailSettlementInput describes the cash movement of an approved retail
// counter document. Amount is always the positive document total; Return
// reverses the direction (refund) and selects the PAYMENT payment type.
type RetailSettlementInput struct {
	DocumentID    int64
	DocNo         string
	DocDate       time.Time
	Amount        decimal.Decimal
	Return        bool
	AccountID     int64
	PaymentMethod string
}

// RetailSettlementRecorder posts and reverses the finance side of a retail
// sale/return in the caller's transaction. It is implemented by the finance
// service and injected through SetRetailFinance; a nil port skips settlement
// for narrow tests.
type RetailSettlementRecorder interface {
	RecordRetailSettlementTx(ctx context.Context, tx *sql.Tx, tenantID int64, actor audit.Actor, in RetailSettlementInput) (accountID int64, paymentID int64, err error)
	ReverseRetailSettlementTx(ctx context.Context, tx *sql.Tx, tenantID, documentID int64, actor audit.Actor) error
}
