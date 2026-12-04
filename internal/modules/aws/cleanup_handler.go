package aws

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
)

type CleanUpHandler struct {
	Service *CleanupService
}

func NewCleanupHandler(service *CleanupService) *CleanUpHandler {
	return &CleanUpHandler{
		Service: service,
	}
}

// Scan returns potentially unused S3 objects. No files are modified or deleted.
func (h *CleanUpHandler) Scan(w http.ResponseWriter, r *http.Request) {
	response, err := h.Service.Scan(r.Context())

	if err != nil {
		log.Printf("S3 cleanup scan failed: %v", err)
		cleanupWriteJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false,
			"message": "Failed to scan S3 objects",
		})
		return
	}

	cleanupWriteJSON(w, http.StatusOK, map[string]interface{}{
		"success": true,
		"message": "S3 cleanup scan completed successfully",
		"data":    response,
	})
}

// DeleteUnused deletes selected unused S3 objects after service-level reference validation.
func (h *CleanUpHandler) DeleteUnused(w http.ResponseWriter, r *http.Request) {
	if os.Getenv("AWS_CLEANUP_DELETE_ENABLED") != "true" {
		cleanupWriteJSON(w, http.StatusForbidden, map[string]interface{}{
			"success": false,
			"message": "S3 cleanup deletion is disabled",
		})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 2<<20)
	var request CleanupDeleteRequest

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&request); err != nil {
		cleanupWriteJSON(w, http.StatusBadRequest, map[string]interface{}{
			"success": false,
			"message": "Invalid request body",
		})
		return
	}

	// Reject additional JSON values.
	if err := decoder.Decode(new(interface{})); err != io.EOF {
		cleanupWriteJSON(w, http.StatusBadRequest, map[string]interface{}{
			"success": false,
			"message": "Invalid request body",
		})
		return
	}

	if len(request.Keys) == 0 {
		cleanupWriteJSON(w, http.StatusBadRequest, map[string]interface{}{
			"success": false,
			"message": "At least one object key is required",
		})
		return
	}

	if len(request.Keys) > cleanupBatchLimit {
		cleanupWriteJSON(w, http.StatusBadRequest, map[string]interface{}{
			"success": false,
			"message": "Maximum 1000 keys are allowed per request",
		})
		return
	}

	for _, key := range request.Keys {
		if strings.TrimSpace(key) == "" || len(key) > 1024 {
			cleanupWriteJSON(w, http.StatusBadRequest, map[string]interface{}{
				"success": false,
				"message": "Invalid S3 object key",
			})
			return
		}
	}

	response, err := h.Service.DeleteUnused(r.Context(), request.Keys)
	if err != nil {
		log.Printf("S3 cleanup deletion failed: %v", err)
		cleanupWriteJSON(w, http.StatusInternalServerError, map[string]interface{}{
			"success": false,
			"message": "S3 cleanup deletion failed",
		})
		return
	}

	message := "S3 cleanup completed successfully"

	if response.FailedCount > 0 {
		message = "S3 cleanup completed with some failures"
	} else if response.SkippedCount > 0 {
		message = "S3 cleanup completed with some objects skipped"
	}

	log.Printf("S3 cleanup: deleted=%d skipped=%d failed=%d bytes=%d", response.DeletedCount, response.SkippedCount, response.FailedCount, response.DeletedSizeBytes)

	cleanupWriteJSON(w, http.StatusOK, map[string]interface{}{
		"success": response.FailedCount == 0,
		"message": message,
		"data":    response,
	})
}

func cleanupWriteJSON(w http.ResponseWriter, status int, response interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("Failed to encode cleanup response: %v", err)
	}
}
