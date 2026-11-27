package finance

import (
	"sort"
	"time"

	"github.com/shopspring/decimal"

	"stockforge/server/internal/core/dec"
)

// Aging bucket indexes.
const (
	Bucket0To30 = iota
	Bucket31To60
	Bucket61To90
	BucketOver90
	bucketCount
)

// BucketForDays maps an age in days (as_of - doc_date) to a bucket. Future or
// same-day bills fall into 0-30; boundaries 30/60/90 belong to the lower
// bucket, 31/61/91 start the next.
func BucketForDays(days int) int {
	switch {
	case days <= 30:
		return Bucket0To30
	case days <= 60:
		return Bucket31To60
	case days <= 90:
		return Bucket61To90
	default:
		return BucketOver90
	}
}

// AgingBill is one positive open-debt row fed to the aggregator.
type AgingBill struct {
	PartnerID   int64
	PartnerName string
	DocDate     time.Time
	OpenDebt    decimal.Decimal
}

// agingSum accumulates decimal buckets.
type agingSum struct {
	values [bucketCount]decimal.Decimal
}

func (s *agingSum) add(bucket int, amount decimal.Decimal) {
	s.values[bucket] = s.values[bucket].Add(amount)
}

func (s *agingSum) total() decimal.Decimal {
	t := decimal.Zero
	for _, v := range s.values {
		t = t.Add(v)
	}
	return t
}

// partnerAging is the internal per-partner aggregate.
type partnerAging struct {
	ID     int64
	Name   string
	Values agingSum
}

// AggregateAging groups bills by partner and bucket relative to asOf.
func AggregateAging(bills []AgingBill, asOf time.Time) ([]partnerAging, agingSum) {
	asOf = dateOnly(asOf)
	byPartner := make(map[int64]*partnerAging)
	order := make([]int64, 0)
	var totals agingSum
	for _, bill := range bills {
		if !bill.OpenDebt.IsPositive() {
			continue
		}
		p, ok := byPartner[bill.PartnerID]
		if !ok {
			p = &partnerAging{ID: bill.PartnerID, Name: bill.PartnerName}
			byPartner[bill.PartnerID] = p
			order = append(order, bill.PartnerID)
		}
		days := int(asOf.Sub(dateOnly(bill.DocDate)).Hours() / 24)
		bucket := BucketForDays(days)
		p.Values.add(bucket, bill.OpenDebt)
		totals.add(bucket, bill.OpenDebt)
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	out := make([]partnerAging, 0, len(order))
	for _, id := range order {
		out = append(out, *byPartner[id])
	}
	return out, totals
}

func agingDTO(s agingSum) AgingBucketsDTO {
	return AgingBucketsDTO{
		Bucket0To30:  dec.FormatAmount(s.values[Bucket0To30]),
		Bucket31To60: dec.FormatAmount(s.values[Bucket31To60]),
		Bucket61To90: dec.FormatAmount(s.values[Bucket61To90]),
		BucketOver90: dec.FormatAmount(s.values[BucketOver90]),
		Total:        dec.FormatAmount(s.total()),
	}
}

func dateOnly(t time.Time) time.Time {
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}
