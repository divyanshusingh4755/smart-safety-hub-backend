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

type CleanupProtectedObject struct {
	Key          string     `json:"key"`
	URL          string     `json:"url"`
	SizeBytes    int64      `json:"size_bytes"`
	LastModified *time.Time `json:"last_modified"`
	Reason       string     `json:"reason"`
}

type CleanupProtectionBreakdown struct {
	ProtectedPrefix     int `json:"protected_prefix"`
	NotAllowedPrefix    int `json:"not_allowed_prefix"`
	RecentUpload        int `json:"recent_upload"`
	FolderMarker        int `json:"folder_marker"`
	MissingLastModified int `json:"missing_last_modified"`
}

type CleanupFolderStats struct {
	TotalObjects        int   `json:"total_objects"`
	UsedObjects         int   `json:"used_objects"`
	UnusedObjects       int   `json:"unused_objects"`
	ProtectedObjects    int   `json:"protected_objects"`
	UnreferencedObjects int   `json:"unreferenced_objects"`
	TotalSizeBytes      int64 `json:"total_size_bytes"`
	UnusedSizeBytes     int64 `json:"unused_size_bytes"`
	ProtectedSizeBytes  int64 `json:"protected_size_bytes"`
}

type CleanupScanResponse struct {
	TotalObjects          int   `json:"total_objects"`
	UsedObjects           int   `json:"used_objects"`
	UnusedObjects         int   `json:"unused_objects"`
	ProtectedObjects      int   `json:"protected_objects"`
	UnreferencedObjects   int   `json:"unreferenced_objects"`
	TotalSizeBytes        int64 `json:"total_size_bytes"`
	UnusedSizeBytes       int64 `json:"unused_size_bytes"`
	ProtectedSizeBytes    int64 `json:"protected_size_bytes"`
	UnreferencedSizeBytes int64 `json:"unreferenced_size_bytes"`

	MinimumAgeDays    int      `json:"minimum_age_days"`
	DeletionEnabled   bool     `json:"deletion_enabled"`
	AllowedPrefixes   []string `json:"allowed_prefixes"`
	ProtectedPrefixes []string `json:"protected_prefixes"`

	ProtectionBreakdown CleanupProtectionBreakdown     `json:"protection_breakdown"`
	FolderStats         map[string]*CleanupFolderStats `json:"folder_stats"`
	UnusedFiles         []CleanupObject                `json:"unused_files"`
	ProtectedFiles      []CleanupProtectedObject       `json:"protected_files"`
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
