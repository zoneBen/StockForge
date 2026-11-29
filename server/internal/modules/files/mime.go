package files

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strings"

	"stockforge/server/internal/core/filestore"
)

// Upload kinds accepted by POST /api/v1/files.
const (
	KindImage      = "image"
	KindVideo      = "video"
	KindAttachment = "attachment"
)

// Per-kind upload ceilings.
const (
	MaxImageBytes      int64 = 15 << 20
	MaxVideoBytes      int64 = 300 << 20
	MaxAttachmentBytes int64 = 50 << 20
)

// ErrUnsupportedType is returned when a file is not in the whitelist or its
// declared and sniffed types disagree.
var ErrUnsupportedType = errors.New("files: unsupported file type")

var (
	imageTypes = map[string]bool{
		"image/jpeg": true,
		"image/png":  true,
		"image/webp": true,
		"image/gif":  true,
	}
	videoTypes = map[string]bool{
		"video/mp4":       true,
		"video/webm":      true,
		"video/quicktime": true,
	}
	attachmentTypes = map[string]bool{
		"application/pdf":          true,
		"text/plain":               true,
		"text/csv":                 true,
		"application/zip":          true,
		"application/msword":       true,
		"application/vnd.ms-excel": true,
		"application/vnd.openxmlformats-officedocument.wordprocessingml.document": true,
		"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":       true,
	}
	blockedMIME = map[string]bool{
		"image/svg+xml":                                 true,
		"text/html":                                     true,
		"application/xhtml+xml":                         true,
		"application/x-msdownload":                      true,
		"application/x-dosexec":                         true,
		"application/x-executable":                      true,
		"application/vnd.microsoft.portable-executable": true,
	}
	blockedExtension = map[string]bool{
		".exe": true, ".dll": true, ".bat": true, ".cmd": true, ".com": true,
		".msi": true, ".scr": true, ".ps1": true, ".vbs": true, ".js": true,
		".svg": true, ".html": true, ".htm": true, ".xhtml": true,
	}
)

const (
	mimePDF  = "application/pdf"
	mimeZip  = "application/zip"
	mimeText = "text/plain"
	mimeCSV  = "text/csv"
	mimeDoc  = "application/msword"
	mimeXls  = "application/vnd.ms-excel"
	mimeDocx = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	mimeXlsx = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
)

// NormalizeKind validates the optional "kind" form field.
func NormalizeKind(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", KindAttachment:
		return KindAttachment, nil
	case KindImage:
		return KindImage, nil
	case KindVideo:
		return KindVideo, nil
	default:
		return "", fmt.Errorf("%w: kind must be image, video or attachment", ErrUnsupportedType)
	}
}

// LimitForKind returns the maximum accepted size for a kind.
func LimitForKind(kind string) int64 {
	switch kind {
	case KindImage:
		return MaxImageBytes
	case KindVideo:
		return MaxVideoBytes
	default:
		return MaxAttachmentBytes
	}
}

// Classify validates a file against its upload kind. It trusts neither the
// declared multipart Content-Type nor the extension alone: a declared type in
// the whitelist must agree with the magic bytes, while a generic
// application/octet-stream declaration falls back to magic bytes plus the
// filename extension.
func Classify(kind, declared, filename string, head []byte) (string, error) {
	declared = baseMIME(declared)
	sniffed := baseMIME(http.DetectContentType(head))
	ext := filestore.Extension(filename)

	if blockedExtension[ext] {
		return "", fmt.Errorf("%w: %s files are not allowed", ErrUnsupportedType, ext)
	}
	if blockedMIME[declared] || blockedMIME[sniffed] {
		return "", fmt.Errorf("%w: %s is not allowed", ErrUnsupportedType, firstNonEmpty(declared, sniffed))
	}

	switch kind {
	case KindImage:
		if imageTypes[declared] && sniffed == declared {
			return declared, nil
		}
		if genericMIME(declared) && imageTypes[sniffed] {
			return sniffed, nil
		}
	case KindVideo:
		if declared == "video/quicktime" &&
			(sniffed == "" || sniffed == "video/quicktime" || sniffed == "video/mp4" || sniffed == "application/octet-stream") {
			return declared, nil
		}
		if videoTypes[declared] && sniffed == declared {
			return declared, nil
		}
		if genericMIME(declared) && videoTypes[sniffed] {
			return sniffed, nil
		}
	case KindAttachment:
		if attachmentTypes[declared] && attachmentCompatible(declared, sniffed) {
			return declared, nil
		}
		if genericMIME(declared) {
			if ct, ok := attachmentFromSniff(sniffed, ext); ok {
				return ct, nil
			}
		}
	default:
		return "", fmt.Errorf("%w: unknown upload kind", ErrUnsupportedType)
	}

	return "", fmt.Errorf("%w: declared %q does not match detected %q", ErrUnsupportedType, declared, sniffed)
}

func baseMIME(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if mt, _, err := mime.ParseMediaType(raw); err == nil {
		return strings.ToLower(mt)
	}
	return strings.ToLower(strings.TrimSpace(strings.Split(raw, ";")[0]))
}

func genericMIME(v string) bool {
	return v == "" || v == "application/octet-stream"
}

func attachmentCompatible(declared, sniffed string) bool {
	switch declared {
	case mimePDF:
		return sniffed == mimePDF
	case mimeText, mimeCSV:
		return sniffed == mimeText
	case mimeZip, mimeDocx, mimeXlsx:
		return sniffed == mimeZip
	case mimeDoc, mimeXls:
		return sniffed == "application/octet-stream" || sniffed == declared || sniffed == "application/x-ole-storage"
	default:
		return sniffed == declared
	}
}

func attachmentFromSniff(sniffed, ext string) (string, bool) {
	switch sniffed {
	case mimePDF:
		return mimePDF, true
	case mimeText:
		if ext == ".csv" {
			return mimeCSV, true
		}
		return mimeText, true
	case mimeZip:
		switch ext {
		case ".docx":
			return mimeDocx, true
		case ".xlsx":
			return mimeXlsx, true
		default:
			return mimeZip, true
		}
	case "application/octet-stream":
		switch ext {
		case ".doc":
			return mimeDoc, true
		case ".xls":
			return mimeXls, true
		}
	}
	return "", false
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}
