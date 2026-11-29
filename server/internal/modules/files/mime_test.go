package files

import (
	"net/http"
	"strings"
	"testing"
)

// magic bytes used by the classifier tests.
var (
	pngHead  = []byte("\x89PNG\r\n\x1a\n" + strings.Repeat("\x00", 16))
	jpegHead = []byte("\xff\xd8\xff\xe0" + strings.Repeat("\x00", 16))
	gifHead  = []byte("GIF89a" + strings.Repeat("\x00", 16))
	webpHead = append([]byte("RIFF\x10\x00\x00\x00WEBPVP8 "), make([]byte, 16)...)
	mp4Head  = []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'm', 'p', '4', '2', 0, 0, 0, 0, 'm', 'p', '4', '1', 0, 0, 0, 0}
	webmHead = append([]byte("\x1a\x45\xdf\xa3"), make([]byte, 16)...)
	pdfHead  = []byte("%PDF-1.7\n")
	zipHead  = []byte("PK\x03\x04" + strings.Repeat("\x00", 16))
	htmlHead = []byte("<html><body>hi</body></html>")
)

func TestLimitForKind(t *testing.T) {
	if LimitForKind(KindImage) != 15<<20 {
		t.Errorf("image limit = %d", LimitForKind(KindImage))
	}
	if LimitForKind(KindVideo) != 300<<20 {
		t.Errorf("video limit = %d", LimitForKind(KindVideo))
	}
	if LimitForKind(KindAttachment) != 50<<20 {
		t.Errorf("attachment limit = %d", LimitForKind(KindAttachment))
	}
}

func TestNormalizeKind(t *testing.T) {
	for raw, want := range map[string]string{
		"":           KindAttachment,
		"IMAGE":      KindImage,
		" video ":    KindVideo,
		"attachment": KindAttachment,
	} {
		got, err := NormalizeKind(raw)
		if err != nil || got != want {
			t.Errorf("NormalizeKind(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	if _, err := NormalizeKind("document"); err == nil {
		t.Error("expected invalid kind to fail")
	}
}

func TestClassifyAcceptsWhitelistedTypes(t *testing.T) {
	tests := []struct {
		name     string
		kind     string
		declared string
		filename string
		head     []byte
		want     string
	}{
		{"png", KindImage, "image/png", "photo.png", pngHead, "image/png"},
		{"jpeg", KindImage, "image/jpeg", "photo.jpg", jpegHead, "image/jpeg"},
		{"gif", KindImage, "image/gif", "anim.gif", gifHead, "image/gif"},
		{"webp", KindImage, "image/webp", "photo.webp", webpHead, "image/webp"},
		{"mp4", KindVideo, "video/mp4", "clip.mp4", mp4Head, "video/mp4"},
		{"webm", KindVideo, "video/webm", "clip.webm", webmHead, "video/webm"},
		{"quicktime", KindVideo, "video/quicktime", "clip.mov", append([]byte("\x00\x00\x00\x14ftypqt  "), make([]byte, 16)...), "video/quicktime"},
		{"pdf", KindAttachment, "application/pdf", "manual.pdf", pdfHead, "application/pdf"},
		{"text", KindAttachment, "text/plain", "readme.txt", []byte("hello world"), "text/plain"},
		{"csv", KindAttachment, "text/csv", "rows.csv", []byte("a,b\n1,2\n"), "text/csv"},
		{"zip", KindAttachment, "application/zip", "bundle.zip", zipHead, "application/zip"},
		{"docx", KindAttachment, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "guide.docx", zipHead, "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{"xlsx", KindAttachment, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "sheet.xlsx", zipHead, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Classify(tc.kind, tc.declared, tc.filename, tc.head)
			if err != nil {
				t.Fatalf("classify: %v", err)
			}
			if got != tc.want {
				t.Fatalf("classify = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestClassifyGenericDeclaredUsesMagicAndExtension(t *testing.T) {
	if got, err := Classify(KindImage, "application/octet-stream", "photo.png", pngHead); err != nil || got != "image/png" {
		t.Fatalf("generic image classify = %q, %v", got, err)
	}
	if got, err := Classify(KindAttachment, "", "manual.pdf", pdfHead); err != nil || got != "application/pdf" {
		t.Fatalf("generic pdf classify = %q, %v", got, err)
	}
	if got, err := Classify(KindAttachment, "", "guide.docx", zipHead); err != nil || got != "application/vnd.openxmlformats-officedocument.wordprocessingml.document" {
		t.Fatalf("generic docx classify = %q, %v", got, err)
	}
}

func TestClassifyRejectsDangerousAndMismatchedTypes(t *testing.T) {
	tests := []struct {
		name     string
		kind     string
		declared string
		filename string
		head     []byte
	}{
		{"svg", KindImage, "image/svg+xml", "evil.svg", []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>")},
		{"svg renamed", KindImage, "image/png", "evil.svg", pngHead},
		{"html", KindAttachment, "text/html", "page.html", htmlHead},
		{"html spoofed as text", KindAttachment, "text/plain", "page.txt", htmlHead},
		{"exe", KindAttachment, "application/octet-stream", "setup.exe", []byte("MZ")},
		{"mismatch", KindImage, "image/png", "photo.png", pdfHead},
		{"unknown", KindAttachment, "application/x-shockwave-flash", "x.swf", []byte("FWS")},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Classify(tc.kind, tc.declared, tc.filename, tc.head); err == nil {
				t.Fatal("expected classification to fail")
			}
		})
	}
}

func TestDetectContentTypeSanity(t *testing.T) {
	// Guard the test fixtures against Go changing the sniffing table.
	if got := http.DetectContentType(pngHead); !strings.HasPrefix(got, "image/png") {
		t.Fatalf("png fixture sniffs as %q", got)
	}
	if got := http.DetectContentType(pdfHead); !strings.HasPrefix(got, "application/pdf") {
		t.Fatalf("pdf fixture sniffs as %q", got)
	}
}
