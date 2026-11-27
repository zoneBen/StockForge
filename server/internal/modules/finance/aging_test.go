package finance

import (
	"testing"
	"time"
)

func TestBucketForDaysBoundaries(t *testing.T) {
	tests := []struct {
		days int
		want int
	}{
		{-5, Bucket0To30},
		{0, Bucket0To30},
		{30, Bucket0To30},
		{31, Bucket31To60},
		{60, Bucket31To60},
		{61, Bucket61To90},
		{90, Bucket61To90},
		{91, BucketOver90},
		{400, BucketOver90},
	}
	for _, tt := range tests {
		if got := BucketForDays(tt.days); got != tt.want {
			t.Errorf("BucketForDays(%d) = %d, want %d", tt.days, got, tt.want)
		}
	}
}

func TestAggregateAging(t *testing.T) {
	asOf := time.Date(2026, 11, 28, 0, 0, 0, 0, time.UTC)
	bills := []AgingBill{
		{PartnerID: 2, PartnerName: "客户B", DocDate: asOf, OpenDebt: decOf("10")},
		{PartnerID: 1, PartnerName: "客户A", DocDate: asOf.AddDate(0, 0, -30), OpenDebt: decOf("20")},
		{PartnerID: 1, PartnerName: "客户A", DocDate: asOf.AddDate(0, 0, -31), OpenDebt: decOf("30")},
		{PartnerID: 1, PartnerName: "客户A", DocDate: asOf.AddDate(0, 0, -61), OpenDebt: decOf("40")},
		{PartnerID: 3, PartnerName: "客户C", DocDate: asOf.AddDate(0, 0, -91), OpenDebt: decOf("50")},
		{PartnerID: 3, PartnerName: "客户C", DocDate: asOf.AddDate(0, 0, -10), OpenDebt: decOf("-5")},
	}
	partners, totals := AggregateAging(bills, asOf)
	if len(partners) != 3 {
		t.Fatalf("partners = %d, want 3", len(partners))
	}
	if partners[0].ID != 1 || partners[1].ID != 2 || partners[2].ID != 3 {
		t.Fatalf("partners not sorted by id: %#v", partners)
	}
	if !partners[0].Values.values[Bucket0To30].Equal(decOf("20")) {
		t.Errorf("partner 1 bucket0 = %s", partners[0].Values.values[Bucket0To30])
	}
	if !partners[0].Values.values[Bucket31To60].Equal(decOf("30")) {
		t.Errorf("partner 1 bucket31 = %s", partners[0].Values.values[Bucket31To60])
	}
	if !partners[0].Values.values[Bucket61To90].Equal(decOf("40")) {
		t.Errorf("partner 1 bucket61 = %s", partners[0].Values.values[Bucket61To90])
	}
	if !partners[2].Values.values[BucketOver90].Equal(decOf("50")) {
		t.Errorf("partner 3 bucket90+ = %s", partners[2].Values.values[BucketOver90])
	}
	if !totals.values[Bucket0To30].Equal(decOf("30")) {
		t.Errorf("total bucket0 = %s", totals.values[Bucket0To30])
	}
	if !totals.total().Equal(decOf("150")) {
		t.Errorf("total = %s, want 150", totals.total())
	}
	if got := agingDTO(totals).Total; got != "150.0000" {
		t.Errorf("formatted total = %s", got)
	}
}
