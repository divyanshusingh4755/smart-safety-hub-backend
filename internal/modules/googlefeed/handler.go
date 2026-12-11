package googlefeed

import (
	"encoding/json"
	"log"
	"net/http"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{
		service: service,
	}
}

// Preview returns catalogue statistics and validation issues.
func (h *Handler) Preview(w http.ResponseWriter, r *http.Request) {
	response, err := h.service.Preview(r.Context())
	if err != nil {
		log.Printf("Google feed preview failed: %v", err)

		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"success": false,
			"message": "Failed to generate catalogue preview",
		})

		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"success": true,
		"message": "Catalogue preview generated successfully",
		"data":    response,
	})
}

// ExportXML generates a read-only product catalogue XML.
func (h *Handler) ExportXML(w http.ResponseWriter, r *http.Request) {
	content, err := h.service.GenerateXML(r.Context())
	if err != nil {
		log.Printf("Google feed XML generation failed: %v", err)

		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"success": false,
			"message": "Failed to generate catalogue XML",
		})

		return
	}

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="google-products.xml"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	w.WriteHeader(http.StatusOK)

	if _, err := w.Write(content); err != nil {
		log.Printf("Failed to write catalogue XML: %v", err)
	}
}

func writeJSON(w http.ResponseWriter, status int, response any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)

	if err := json.NewEncoder(w).Encode(response); err != nil {
		log.Printf("Google feed JSON response failed: %v", err)
	}
}

// PublicFeed returns the public RFQ product catalogue XML.
func (h *Handler) PublicFeed(w http.ResponseWriter, r *http.Request) {
	content, err := h.service.GenerateXML(r.Context())

	if err != nil {
		log.Printf("Public Google feed generation failed: %v", err)

		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"success": false,
			"message": "Failed to generate product feed",
		})

		return
	}

	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)

	if _, err := w.Write(content); err != nil {
		log.Printf("Failed to write public Google feed: %v", err)
	}
}
