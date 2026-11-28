package printing

import (
	"context"
	"strconv"
	"testing"

	"stockforge/server/internal/core/apperr"
	"stockforge/server/internal/core/audit"
)

func TestRenderBatchRejectsOversizedCopyExpansion(t *testing.T) {
	ids := make([]string, MaxBatchDocuments)
	for i := range ids {
		ids[i] = strconv.Itoa(i + 1)
	}
	svc := &Service{} // validation fails before the store/renderer is touched

	_, err := svc.RenderBatch(context.Background(), 1, nil, audit.Actor{}, BatchRenderInput{
		DocType: DocTypeProductionReceipt, DocIDs: ids, Copies: 99,
	})
	assertValidationCode(t, err)

	_, err = svc.RenderBatch(context.Background(), 1, nil, audit.Actor{}, BatchRenderInput{
		DocType: DocTypeProductionReceipt, DocIDs: ids[:1], Copies: 100,
	})
	assertValidationCode(t, err)
}

func TestPDFPageCountRejectsEmpty(t *testing.T) {
	if _, err := pdfPageCount(nil); err == nil {
		t.Fatal("empty PDF must not yield a page count")
	}
}

func assertValidationCode(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected a validation error")
	}
	appErr, ok := apperr.As(err)
	if !ok {
		t.Fatalf("error %v is not an *apperr.Error", err)
	}
	if appErr.Code != apperr.CodeValidation {
		t.Fatalf("error code = %s, want %s", appErr.Code, apperr.CodeValidation)
	}
}

func TestLimitedBufferCapsMergeOutput(t *testing.T) {
	buffer := &limitedBuffer{limit: 4}
	if _, err := buffer.Write([]byte("abc")); err != nil {
		t.Fatalf("write within limit: %v", err)
	}
	if _, err := buffer.Write([]byte("de")); err == nil {
		t.Fatalf("write beyond limit should fail")
	}
}
