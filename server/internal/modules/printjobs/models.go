// Package printjobs implements the server-side print queue used by mobile and
// thin clients: the client enqueues a document, the server renders once and a
// background dispatcher sends the PDF to the configured printer.
package printjobs

import "time"

// Job statuses.
const (
	StatusPending  = "PENDING"
	StatusPrinting = "PRINTING"
	StatusSuccess  = "SUCCESS"
	StatusFailed   = "FAILED"
	StatusCanceled = "CANCELED"
)

// MaxAttempts is the automatic retry limit for a failed dispatch.
const MaxAttempts = 3

// Job is the persisted print job.
type Job struct {
	ID           int64
	TenantID     int64
	UserID       int64
	DocType      string
	DocID        int64
	DocNo        string
	TemplateID   int64
	Copies       int
	PrinterName  string
	PaperName    string
	Status       string
	Attempts     int
	ErrorMessage string
	FilePath     string
	SHA256       string
	SizeBytes    int64
	Device       string
	CreatedAt    time.Time
	StartedAt    *time.Time
	FinishedAt   *time.Time
}

// PaperFormDTO is one Windows printer form offered by the server host.
type PaperFormDTO struct {
	Name     string  `json:"name"`
	WidthMM  float64 `json:"width_mm"`
	HeightMM float64 `json:"height_mm"`
}

// CreateInput is one enqueue request.
type CreateInput struct {
	DocType    string
	DocID      string
	TemplateID string
	Copies     int
	Printer    string
	// Paper is nil to inherit the template paper, or a pointer (possibly to
	// an empty string) to override it explicitly.
	Paper *string
	// ProductIDs selects products for label jobs; empty labels every line of
	// the source document.
	ProductIDs []string
	Device     string
}

// JobDTO is the client-facing job.
type JobDTO struct {
	ID           string  `json:"id"`
	DocType      string  `json:"doc_type"`
	DocID        string  `json:"doc_id"`
	DocNo        string  `json:"doc_no"`
	TemplateID   *string `json:"template_id"`
	Copies       int     `json:"copies"`
	PrinterName  string  `json:"printer_name,omitempty"`
	PaperName    string  `json:"paper_name,omitempty"`
	Status       string  `json:"status"`
	Attempts     int     `json:"attempts"`
	ErrorMessage string  `json:"error_message,omitempty"`
	SHA256       string  `json:"sha256"`
	SizeBytes    int64   `json:"size_bytes"`
	Device       string  `json:"device,omitempty"`
	CreatedAt    string  `json:"created_at"`
	StartedAt    *string `json:"started_at,omitempty"`
	FinishedAt   *string `json:"finished_at,omitempty"`
}

func toDTO(job Job) JobDTO {
	dto := JobDTO{
		ID: idString(job.ID), DocType: job.DocType, DocID: idString(job.DocID),
		DocNo: job.DocNo, Copies: job.Copies, PrinterName: job.PrinterName,
		PaperName: job.PaperName,
		Status:    job.Status, Attempts: job.Attempts, ErrorMessage: job.ErrorMessage,
		SHA256: job.SHA256, SizeBytes: job.SizeBytes, Device: job.Device,
		CreatedAt: timeString(job.CreatedAt),
	}
	if job.TemplateID > 0 {
		value := idString(job.TemplateID)
		dto.TemplateID = &value
	}
	dto.StartedAt = timePtrString(job.StartedAt)
	dto.FinishedAt = timePtrString(job.FinishedAt)
	return dto
}
