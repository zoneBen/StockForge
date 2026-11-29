package printing

import (
	_ "embed"
	"encoding/base64"
	"sync"
)

// DefaultCompanyLogo is the fallback mark used while the product has no file
// storage for sys_company_profile.logo_file_id. It keeps built-in templates
// from rendering a broken image and is also used by previews/sample data.
//
//go:embed assets/default-logo.png
var defaultLogoPNG []byte

var (
	defaultLogoOnce    sync.Once
	defaultLogoDataURI string
)

// defaultLogo returns a data URI for the embedded 128x128 "SF" mark.
func defaultLogo() string {
	defaultLogoOnce.Do(func() {
		defaultLogoDataURI = "data:image/png;base64," + base64.StdEncoding.EncodeToString(defaultLogoPNG)
	})
	return defaultLogoDataURI
}
