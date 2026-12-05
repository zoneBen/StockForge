package files

import "errors"

// Product media limits.
const (
	MaxProductImages      = 20
	MaxProductVideos      = 5
	MaxProductAttachments = 50
	// MaxDocumentMedia caps images and videos per business document.
	MaxDocumentMedia = 30
)

// Media types.
const (
	MediaImage = "IMAGE"
	MediaVideo = "VIDEO"
)

// MediaCandidate is the subset of a media row needed to choose a new primary
// image after deletion.
type MediaCandidate struct {
	ID        int64
	SortOrder int
}

// nextPrimaryID returns the image that should become primary: the lowest
// sort_order, then the lowest id. The input order does not matter.
func nextPrimaryID(candidates []MediaCandidate) int64 {
	var best MediaCandidate
	found := false
	for _, c := range candidates {
		if c.ID <= 0 {
			continue
		}
		if !found || c.SortOrder < best.SortOrder || (c.SortOrder == best.SortOrder && c.ID < best.ID) {
			best = c
			found = true
		}
	}
	if !found {
		return 0
	}
	return best.ID
}

// resolveCreatePrimary decides whether a newly added media row is primary.
// Videos can never be primary; the first image is promoted automatically.
func resolveCreatePrimary(mediaType string, requested bool, existing int) (bool, error) {
	switch mediaType {
	case MediaVideo:
		if requested {
			return false, errors.New("only images can be primary")
		}
		return false, nil
	case MediaImage:
		if existing == 0 {
			return true, nil
		}
		return requested, nil
	default:
		return false, errors.New("media_type must be IMAGE or VIDEO")
	}
}
