package aws

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

const (
	cleanupMinimumAge = 7 * 24 * time.Hour
	cleanupBatchLimit = 1000

	cleanupReasonProtectedPrefix     = "protected_prefix"
	cleanupReasonNotAllowedPrefix    = "not_allowed_prefix"
	cleanupReasonRecentUpload        = "recent_upload"
	cleanupReasonFolderMarker        = "folder_marker"
	cleanupReasonMissingLastModified = "missing_last_modified"
)

type CleanupService struct {
	upload            *UploadService
	repository        *CleanUpRepository
	protectedPrefixes []string
	allowedPrefixes   []string
}

func NewCleanupService(upload *UploadService, repository *CleanUpRepository) *CleanupService {
	return &CleanupService{
		upload:            upload,
		repository:        repository,
		protectedPrefixes: cleanupParsePrefixes(os.Getenv("AWS_CLEANUP_PROTECTED_PREFIXES")),
		allowedPrefixes:   cleanupParsePrefixes(os.Getenv("AWS_CLEANUP_ALLOWED_PREFIXES")),
	}
}

// Scan identifies potentially unused S3 objects. This method does not delete or modify any files.
// Scan identifies potentially unused S3 objects.
// This method does not delete or modify any files.
func (s *CleanupService) Scan(ctx context.Context) (*CleanupScanResponse, error) {
	if s.upload.bucket == "" || s.upload.region == "" {
		return nil, fmt.Errorf("S3 configuration is missing")
	}

	usedKeys, err := s.repository.GetUsedObjectKeys(ctx, s.upload.bucket, s.upload.region)
	if err != nil {
		return nil, fmt.Errorf("failed to collect used S3 keys: %w", err)
	}

	response := &CleanupScanResponse{
		UnusedFiles:       make([]CleanupObject, 0),
		ProtectedFiles:    make([]CleanupProtectedObject, 0),
		FolderStats:       make(map[string]*CleanupFolderStats),
		MinimumAgeDays:    int(cleanupMinimumAge / (24 * time.Hour)),
		DeletionEnabled:   os.Getenv("AWS_CLEANUP_DELETE_ENABLED") == "true",
		AllowedPrefixes:   append([]string{}, s.allowedPrefixes...),
		ProtectedPrefixes: append([]string{}, s.protectedPrefixes...),
	}

	cutoff := time.Now().UTC().Add(-cleanupMinimumAge)

	paginator := s3.NewListObjectsV2Paginator(
		s.upload.S3Client,
		&s3.ListObjectsV2Input{
			Bucket: aws.String(s.upload.bucket),
		},
	)

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)

		if err != nil {
			return nil, fmt.Errorf("failed to list S3 objects: %w", err)
		}

		for _, object := range page.Contents {
			key := aws.ToString(object.Key)
			size := aws.ToInt64(object.Size)

			response.TotalObjects++
			response.TotalSizeBytes += size

			// Initialize folder-wise statistics.
			folder := cleanupGetFolder(key)

			stats, exists := response.FolderStats[folder]

			if !exists {
				stats = &CleanupFolderStats{}
				response.FolderStats[folder] = stats
			}

			stats.TotalObjects++
			stats.TotalSizeBytes += size

			// Objects referenced by the database.
			if _, exists := usedKeys[key]; exists {
				response.UsedObjects++
				stats.UsedObjects++
				continue
			}

			// Objects not referenced by the database.
			response.UnreferencedObjects++
			response.UnreferencedSizeBytes += size

			stats.UnreferencedObjects++

			// Determine why an unreferenced object is protected.
			reason := s.getProtectionReason(key, object.LastModified, cutoff)

			if reason != "" {
				response.ProtectedObjects++
				response.ProtectedSizeBytes += size
				stats.ProtectedObjects++
				stats.ProtectedSizeBytes += size

				switch reason {
				case cleanupReasonProtectedPrefix:
					response.ProtectionBreakdown.ProtectedPrefix++

				case cleanupReasonNotAllowedPrefix:
					response.ProtectionBreakdown.NotAllowedPrefix++

				case cleanupReasonRecentUpload:
					response.ProtectionBreakdown.RecentUpload++

				case cleanupReasonFolderMarker:
					response.ProtectionBreakdown.FolderMarker++

				case cleanupReasonMissingLastModified:
					response.ProtectionBreakdown.MissingLastModified++
				}

				response.ProtectedFiles = append(
					response.ProtectedFiles,
					CleanupProtectedObject{
						Key:          key,
						URL:          s.objectURL(key),
						SizeBytes:    size,
						LastModified: object.LastModified,
						Reason:       reason,
					},
				)

				continue
			}

			// Unreferenced objects eligible for cleanup.
			response.UnusedObjects++
			response.UnusedSizeBytes += size

			stats.UnusedObjects++
			stats.UnusedSizeBytes += size

			response.UnusedFiles = append(
				response.UnusedFiles,
				CleanupObject{
					Key:          key,
					URL:          s.objectURL(key),
					SizeBytes:    size,
					LastModified: *object.LastModified,
				},
			)
		}
	}

	return response, nil
}

// DeleteUnused deletes selected objects after a fresh scan.
// Only enable deletion during a maintenance window,
// after stopping all application writes and uploads.
func (s *CleanupService) DeleteUnused(ctx context.Context, keys []string) (*CleanupDeleteResponse, error) {
	if len(keys) == 0 {
		return nil, fmt.Errorf("at least one object key is required")
	}

	if len(keys) > cleanupBatchLimit {
		return nil, fmt.Errorf("maximum %d keys are allowed per request", cleanupBatchLimit)
	}

	if os.Getenv("AWS_CLEANUP_DELETE_ENABLED") != "true" {
		return nil, fmt.Errorf("S3 cleanup deletion is disabled")
	}

	// Prevent misleading storage recovery results when S3 object versioning is enabled or suspended.
	versioning, err := s.upload.S3Client.GetBucketVersioning(
		ctx,
		&s3.GetBucketVersioningInput{Bucket: aws.String(s.upload.bucket)},
	)

	if err != nil {
		return nil, fmt.Errorf("failed to verify bucket versioning: %w", err)
	}

	if string(versioning.Status) != "" {
		return nil, fmt.Errorf("cleanup deletion is disabled for versioned buckets")
	}

	// Never trust object keys directly from the request. Perform a fresh scan before deletion.
	scan, err := s.Scan(ctx)
	if err != nil {
		return nil, err
	}

	unusedObjects := make(map[string]CleanupObject)

	for _, object := range scan.UnusedFiles {
		unusedObjects[object.Key] = object
	}

	response := &CleanupDeleteResponse{
		DeletedKeys: make([]string, 0),
		SkippedKeys: make([]string, 0),
		FailedKeys:  make([]string, 0),
	}

	processed := make(map[string]struct{})

	for _, key := range keys {
		if _, exists := processed[key]; exists {
			continue
		}

		processed[key] = struct{}{}
		object, exists := unusedObjects[key]

		if !exists {
			response.SkippedCount++
			response.SkippedKeys = append(response.SkippedKeys, key)
			continue
		}

		// Verify the object has not changed since scanning
		current, err := s.upload.S3Client.HeadObject(
			ctx,
			&s3.HeadObjectInput{
				Bucket: aws.String(s.upload.bucket),
				Key:    aws.String(key),
			},
		)

		if err != nil {
			response.FailedCount++
			response.FailedKeys = append(response.FailedKeys, key)
			continue
		}

		if current.LastModified == nil ||
			!current.LastModified.Equal(object.LastModified) ||
			aws.ToInt64(current.ContentLength) != object.SizeBytes {
			response.SkippedCount++
			response.SkippedKeys = append(response.SkippedKeys, key)
			continue
		}

		_, err = s.upload.S3Client.DeleteObject(
			ctx,
			&s3.DeleteObjectInput{
				Bucket: aws.String(s.upload.bucket),
				Key:    aws.String(key),
			},
		)

		if err != nil {
			response.FailedCount++
			response.FailedKeys = append(response.FailedKeys, key)
			continue
		}

		response.DeletedCount++
		response.DeletedSizeBytes += object.SizeBytes
		response.DeletedKeys = append(response.DeletedKeys, key)
	}

	return response, nil
}

// getProtectionReason returns the first applicable protection reason.
// An empty reason means the object is eligible for cleanup.
func (s *CleanupService) getProtectionReason(key string, lastModified *time.Time, cutoff time.Time) string {

	// Protect empty keys and S3 folder markers.
	if key == "" || strings.HasSuffix(key, "/") {
		return cleanupReasonFolderMarker
	}

	// Protected prefixes always take priority.
	for _, prefix := range s.protectedPrefixes {
		if strings.HasPrefix(key, prefix) {
			return cleanupReasonProtectedPrefix
		}
	}

	// Check whether the object belongs to an approved folder.
	allowed := false

	for _, prefix := range s.allowedPrefixes {
		if strings.HasPrefix(key, prefix) {
			allowed = true
			break
		}
	}

	if !allowed {
		return cleanupReasonNotAllowedPrefix
	}

	// Protect objects without modification timestamps.
	if lastModified == nil {
		return cleanupReasonMissingLastModified
	}

	// Protect recently uploaded objects.
	if lastModified.After(cutoff) {
		return cleanupReasonRecentUpload
	}

	return ""
}

func (s *CleanupService) objectURL(key string) string {
	objectURL := url.URL{
		Scheme: "https",
		Host:   fmt.Sprintf("%s.s3.%s.amazonaws.com", s.upload.bucket, s.upload.region),
		Path:   "/" + key,
	}

	return objectURL.String()
}

func cleanupParsePrefixes(value string) []string {
	prefixes := make([]string, 0)

	for _, prefix := range strings.Split(value, ",") {
		prefix = strings.TrimSpace(prefix)
		prefix = strings.Trim(prefix, "/")

		if prefix != "" {
			prefixes = append(prefixes, prefix+"/")
		}
	}

	return prefixes
}

// cleanupGetFolder returns the top-level S3 folder.
func cleanupGetFolder(key string) string {
	parts := strings.SplitN(key, "/", 2)

	if len(parts) == 2 && parts[0] != "" {
		return parts[0]
	}

	return "(root)"
}
