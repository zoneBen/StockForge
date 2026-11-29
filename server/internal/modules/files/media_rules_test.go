package files

import "testing"

func TestResolveCreatePrimary(t *testing.T) {
	tests := []struct {
		name      string
		mediaType string
		requested bool
		existing  int
		want      bool
		wantErr   bool
	}{
		{"first image auto primary", MediaImage, false, 0, true, false},
		{"first image requested", MediaImage, true, 0, true, false},
		{"later image not requested", MediaImage, false, 3, false, false},
		{"later image requested", MediaImage, true, 3, true, false},
		{"video never primary", MediaVideo, false, 0, false, false},
		{"video requested primary", MediaVideo, true, 0, false, true},
		{"invalid type", "FILE", false, 0, false, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveCreatePrimary(tc.mediaType, tc.requested, tc.existing)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNextPrimaryID(t *testing.T) {
	if got := nextPrimaryID(nil); got != 0 {
		t.Fatalf("empty candidates = %d", got)
	}
	got := nextPrimaryID([]MediaCandidate{
		{ID: 3, SortOrder: 20},
		{ID: 2, SortOrder: 10},
		{ID: 1, SortOrder: 10},
	})
	if got != 1 {
		t.Fatalf("promotion id = %d, want 1 (lowest sort then lowest id)", got)
	}
	if got := nextPrimaryID([]MediaCandidate{{ID: 0, SortOrder: 1}}); got != 0 {
		t.Fatalf("invalid candidate = %d, want 0", got)
	}
}
