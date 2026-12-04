package aws

import "time"

type UploadResponse struct {
	URL string `json:"url"`
}

type CleanupObject struct {
	Key          string    `json:"key"`
	URL          string    `json:"url"`
	SizeBytes    int64     `json:"size_bytes"`
	LastModified time.Time `json:"last_modified"`
}

type CleanupScanResponse struct {
	TotalObjects     int             `json:"total_objects"`
	UsedObjects      int             `json:"used_objects"`
	UnusedObjects    int             `json:"unused_objects"`
	ProtectedObjects int             `json:"protected_objects"`
	TotalSizeBytes   int64           `json:"total_size_bytes"`
	UnusedSizeBytes  int64           `json:"unused_size_bytes"`
	UnusedFiles      []CleanupObject `json:"unused_files"`
}

type CleanupDeleteRequest struct {
	Keys []string `json:"keys"`
}

type CleanupDeleteResponse struct {
	DeletedCount     int      `json:"deleted_count"`
	SkippedCount     int      `json:"skipped_count"`
	FailedCount      int      `json:"failed_count"`
	DeletedSizeBytes int64    `json:"deleted_size_bytes"`
	DeletedKeys      []string `json:"deleted_keys"`
	SkippedKeys      []string `json:"skipped_keys"`
	FailedKeys       []string `json:"failed_keys"`
}
