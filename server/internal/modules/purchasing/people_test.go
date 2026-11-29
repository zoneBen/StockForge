package purchasing

import (
	"context"
	"testing"
)

type stubUserDirectory struct {
	active map[int64]bool
}

func (s stubUserDirectory) ActiveUser(_ context.Context, _ int64, userID int64) (bool, error) {
	return s.active[userID], nil
}

func TestApplyPeopleDefaultsSalesAndOutbound(t *testing.T) {
	actor := int64(9)
	cases := []struct {
		docType     string
		wantSales   bool
		wantHandler bool
	}{
		{DocTypeSalesOrder, true, false},
		{DocTypeSalesDelivery, true, true},
		{DocTypeSalesReturn, true, false},
		{DocTypeRetailSale, true, true},
		{DocTypeRetailReturn, true, false},
		{DocTypePurchaseReturn, false, true},
		{DocTypeOtherOut, false, true},
		{DocTypeTransfer, false, true},
		{DocTypeStocktakeAdjust, false, true},
		{DocTypePurchaseReceipt, false, false},
		{DocTypeOtherIn, false, false},
	}
	for _, tc := range cases {
		doc := &Document{DocType: tc.docType}
		applyPeopleDefaults(doc, actor)
		if got := doc.SalespersonID != nil; got != tc.wantSales {
			t.Errorf("%s: salesperson set = %v, want %v", tc.docType, got, tc.wantSales)
		}
		if got := doc.HandlerID != nil; got != tc.wantHandler {
			t.Errorf("%s: handler set = %v, want %v", tc.docType, got, tc.wantHandler)
		}
		if doc.SalespersonID != nil && *doc.SalespersonID != actor {
			t.Errorf("%s: salesperson = %d, want actor", tc.docType, *doc.SalespersonID)
		}
		if doc.HandlerID != nil && *doc.HandlerID != actor {
			t.Errorf("%s: handler = %d, want actor", tc.docType, *doc.HandlerID)
		}
	}
}

func TestApplyPeopleDefaultsKeepsExplicitValues(t *testing.T) {
	sales, handler := int64(3), int64(4)
	doc := &Document{DocType: DocTypeSalesDelivery, SalespersonID: &sales, HandlerID: &handler}
	applyPeopleDefaults(doc, 9)
	if *doc.SalespersonID != sales || *doc.HandlerID != handler {
		t.Fatalf("explicit people overridden: sales=%d handler=%d", *doc.SalespersonID, *doc.HandlerID)
	}
}

func TestValidatePeopleRejectsInactiveUser(t *testing.T) {
	svc := &Service{users: stubUserDirectory{active: map[int64]bool{7: true}}}
	id := int64(8)
	err := svc.validatePeople(context.Background(), 1, DocumentInput{SalespersonID: &id})
	if err == nil {
		t.Fatal("expected inactive salesperson to be rejected")
	}
	active := int64(7)
	if err := svc.validatePeople(context.Background(), 1, DocumentInput{SalespersonID: &active}); err != nil {
		t.Fatalf("active salesperson rejected: %v", err)
	}
}

func TestValidatePeopleSkipsWithoutDirectory(t *testing.T) {
	svc := &Service{}
	id := int64(8)
	if err := svc.validatePeople(context.Background(), 1, DocumentInput{HandlerID: &id}); err != nil {
		t.Fatalf("nil directory should skip validation: %v", err)
	}
}

func TestDocumentInputPeopleIDs(t *testing.T) {
	body := documentBody{
		DocDate:       "2026-01-01",
		WarehouseID:   "1",
		SalespersonID: "7",
		HandlerID:     "",
		Lines:         []documentLineBody{{ProductID: "1"}},
	}
	in, err := documentInput(body)
	if err != nil {
		t.Fatalf("documentInput: %v", err)
	}
	if in.SalespersonID == nil || *in.SalespersonID != 7 {
		t.Fatalf("salesperson not mapped: %+v", in.SalespersonID)
	}
	if in.HandlerID != nil {
		t.Fatalf("empty handler should be nil, got %d", *in.HandlerID)
	}
	body.SalespersonID = "0"
	if _, err := documentInput(body); err == nil {
		t.Fatal("zero salesperson id should be rejected")
	}
	body.SalespersonID = "abc"
	if _, err := documentInput(body); err == nil {
		t.Fatal("non-numeric salesperson id should be rejected")
	}
}
