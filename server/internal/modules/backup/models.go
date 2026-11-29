package backup

// BackupInfo describes one backup archive on disk.
type BackupInfo struct {
	Name      string `json:"name" doc:"Archive file name"`
	SizeBytes int64  `json:"size_bytes" doc:"Archive size in bytes"`
	CreatedAt string `json:"created_at" doc:"RFC3339 UTC timestamp parsed from the file name"`
}

// manifest is written into every archive as manifest.json.
type manifest struct {
	CreatedAt     string `json:"created_at"`
	Database      string `json:"database"`
	AppVersion    string `json:"app_version"`
	FileCount     int    `json:"file_count"`
	FileBytes     int64  `json:"file_bytes"`
	DatabaseBytes int64  `json:"database_bytes"`
}
