package printing

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Terms is one tenant-scoped, reusable plain-text clause library entry.
type Terms struct {
	ID        int64
	TenantID  int64
	Code      string
	Name      string
	Content   string
	Enabled   bool
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
}

// TermsDTO is the client-facing terms entry.
type TermsDTO struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	Name      string `json:"name"`
	Content   string `json:"content"`
	Enabled   bool   `json:"enabled"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// TermsInput creates a terms entry.
type TermsInput struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Enabled *bool  `json:"enabled,omitempty"`
}

// TermsUpdate partially updates a terms entry. Empty code/name/content means
// "keep the current value"; Enabled is applied only when present.
type TermsUpdate struct {
	Code    string `json:"code,omitempty"`
	Name    string `json:"name,omitempty"`
	Content string `json:"content,omitempty"`
	Enabled *bool  `json:"enabled,omitempty"`
}

const (
	maxTermsCodeLen    = 64
	maxTermsNameLen    = 128
	maxTermsContentLen = 20000
)

func toTermsDTO(t Terms) TermsDTO {
	return TermsDTO{
		ID: idString(t.ID), Code: t.Code, Name: t.Name, Content: t.Content,
		Enabled:   t.Enabled,
		CreatedAt: t.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: t.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// termsFingerprint makes cached PDFs sensitive to clause changes even when the
// template version stays the same.
func termsFingerprint(t *Terms) string {
	if t == nil {
		return "no-terms"
	}
	return fmt.Sprintf("%d|%t|%s|%s", t.ID, t.Enabled, t.Name, t.Content)
}

// termsPlaceholderRE matches the small, safe placeholder language supported in
// plain-text clauses. Arbitrary template syntax is intentionally not parsed.
var termsPlaceholderRE = regexp.MustCompile(
	`\{\{\s*(today|doc\.date|doc\.no|partner\.name|company\.name)([+-]\d+[dmy])?\s*\}\}`,
)

// expandTermsContent resolves the supported placeholders before the content is
// injected into the print context. Unknown text is left untouched.
func expandTermsContent(content, docDate, docNo, partnerName, companyName string, now time.Time) string {
	if strings.TrimSpace(content) == "" {
		return ""
	}
	docBase, docOK := parseTermsDate(docDate)
	return termsPlaceholderRE.ReplaceAllStringFunc(content, func(match string) string {
		parts := termsPlaceholderRE.FindStringSubmatch(match)
		if len(parts) < 3 {
			return match
		}
		suffix := parts[2]
		switch parts[1] {
		case "doc.no":
			return docNo
		case "partner.name":
			return partnerName
		case "company.name":
			return companyName
		case "today":
			return formatTermsDate(now, suffix)
		case "doc.date":
			if !docOK {
				return ""
			}
			return formatTermsDate(docBase, suffix)
		default:
			return match
		}
	})
}

func parseTermsDate(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	for _, layout := range []string{"2006-01-02", "2006/01/02", time.RFC3339} {
		if parsed, err := time.Parse(layout, raw); err == nil {
			return parsed, true
		}
	}
	return time.Time{}, false
}

func formatTermsDate(base time.Time, suffix string) string {
	date := time.Date(base.Year(), base.Month(), base.Day(), 0, 0, 0, 0, base.Location())
	if suffix == "" {
		return date.Format("2006-01-02")
	}
	if len(suffix) < 3 || suffix[0] != '+' {
		return date.Format("2006-01-02")
	}
	amount, err := strconv.Atoi(suffix[1 : len(suffix)-1])
	if err != nil || amount < 0 {
		return date.Format("2006-01-02")
	}
	switch suffix[len(suffix)-1] {
	case 'd':
		date = date.AddDate(0, 0, amount)
	case 'm':
		date = addMonthsClamped(date, amount)
	case 'y':
		date = addMonthsClamped(date, amount*12)
	}
	return date.Format("2006-01-02")
}

// addMonthsClamped adds whole months and clamps the day to the target month's
// last day, so Jan 31 + 1 month is Feb 28/29 rather than rolling into March.
func addMonthsClamped(base time.Time, months int) time.Time {
	firstOfTarget := time.Date(base.Year(), base.Month()+time.Month(months), 1,
		0, 0, 0, 0, base.Location())
	lastDay := time.Date(firstOfTarget.Year(), firstOfTarget.Month()+1, 0,
		0, 0, 0, 0, base.Location()).Day()
	day := base.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(firstOfTarget.Year(), firstOfTarget.Month(), day,
		0, 0, 0, 0, base.Location())
}
