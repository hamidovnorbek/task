package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hamidovnorbek/task/internal/models"
	"github.com/hamidovnorbek/task/internal/service"
)

// maxBodyBytes caps request bodies to guard against oversized payloads.
const maxBodyBytes = 1 << 20 // 1 MiB

// Handlers holds the dependencies for the driver HTTP endpoints.
type Handlers struct {
	svc *service.DriverService
}

// NewHandlers builds the driver handlers around a service.
func NewHandlers(svc *service.DriverService) *Handlers {
	return &Handlers{svc: svc}
}

// CreateDriver handles POST /api/v1/drivers. When an Idempotency-Key header is
// present, a retry with the same key returns the originally created driver
// (200) instead of creating a duplicate; the same key with a different body is
// a 409.
func (h *Handlers) CreateDriver(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes))
	if err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, "could not read request body")
		return
	}

	var req CreateDriverRequest
	if err := decodeJSONStrict(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, "invalid request body: "+err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, err.Error())
		return
	}

	input := service.CreateInput{
		FullName:      req.FullName,
		Phone:         req.Phone,
		LicenseNumber: req.LicenseNumber,
		CarModel:      req.CarModel,
		CarPlate:      req.CarPlate,
		Status:        models.Status(req.Status),
	}

	if key := strings.TrimSpace(r.Header.Get("Idempotency-Key")); key != "" {
		driver, replayed, err := h.svc.CreateIdempotent(r.Context(), input, key, fingerprint(body))
		if err != nil {
			writeServiceError(w, r, err)
			return
		}
		if replayed {
			w.Header().Set("Idempotent-Replayed", "true")
			writeJSON(w, http.StatusOK, driver)
			return
		}
		writeJSON(w, http.StatusCreated, driver)
		return
	}

	driver, err := h.svc.Create(r.Context(), input)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, driver)
}

// GetDriver handles GET /api/v1/drivers/{id}.
func (h *Handlers) GetDriver(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, "invalid driver id")
		return
	}
	driver, err := h.svc.Get(r.Context(), id)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, driver)
}

// ListDrivers handles GET /api/v1/drivers with pagination, status filter and search.
func (h *Handlers) ListDrivers(w http.ResponseWriter, r *http.Request) {
	params, err := parseListParams(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, err.Error())
		return
	}
	if err := params.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, err.Error())
		return
	}

	var statusFilter *models.Status
	if params.Status != "" {
		s := models.Status(params.Status)
		statusFilter = &s
	}

	result, err := h.svc.List(r.Context(), models.ListFilter{
		Page:   params.Page,
		Limit:  params.Limit,
		Status: statusFilter,
		Search: params.Search,
	})
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, listResponse{
		Data: result.Drivers,
		Meta: listMeta{Page: result.Page, Limit: result.Limit, Total: result.Total},
	})
}

// UpdateDriver handles PATCH /api/v1/drivers/{id}.
func (h *Handlers) UpdateDriver(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, "invalid driver id")
		return
	}

	var req UpdateDriverRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, "invalid request body: "+err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, err.Error())
		return
	}

	driver, err := h.svc.Update(r.Context(), id, models.DriverUpdate{
		FullName:      req.FullName,
		Phone:         req.Phone,
		LicenseNumber: req.LicenseNumber,
		CarModel:      req.CarModel,
		CarPlate:      req.CarPlate,
	})
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, driver)
}

// UpdateStatus handles PATCH /api/v1/drivers/{id}/status.
func (h *Handlers) UpdateStatus(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, "invalid driver id")
		return
	}

	var req UpdateStatusRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, "invalid request body: "+err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, err.Error())
		return
	}

	driver, err := h.svc.UpdateStatus(r.Context(), id, models.Status(req.Status))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, driver)
}

// DeleteDriver handles DELETE /api/v1/drivers/{id}.
func (h *Handlers) DeleteDriver(w http.ResponseWriter, r *http.Request) {
	id, err := parseID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, "invalid driver id")
		return
	}
	if err := h.svc.Delete(r.Context(), id); err != nil {
		writeServiceError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent) // 204: no body
}

// listResponse is the paginated list envelope: {"data": [...], "meta": {...}}.
type listResponse struct {
	Data []models.Driver `json:"data"`
	Meta listMeta        `json:"meta"`
}

type listMeta struct {
	Page  int `json:"page"`
	Limit int `json:"limit"`
	Total int `json:"total"`
}

// --- request helpers ---

// decodeJSON strictly decodes the request body, rejecting unknown fields so
// typos and stray keys surface as a clear 400 instead of being silently ignored.
func decodeJSON(r *http.Request, dst any) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

// decodeJSONStrict is decodeJSON over an already-read byte slice, used where the
// raw bytes are also needed (idempotency fingerprint).
func decodeJSONStrict(body []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}

// fingerprint hashes the raw request body so a repeated idempotency key can be
// checked against the exact payload it was first used with.
func fingerprint(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func parseID(r *http.Request) (uuid.UUID, error) {
	return uuid.Parse(chi.URLParam(r, "id"))
}

func parseListParams(r *http.Request) (ListParams, error) {
	q := r.URL.Query()
	p := ListParams{Status: q.Get("status"), Search: q.Get("search")}

	page, err := parseIntParam(q, "page")
	if err != nil {
		return p, err
	}
	limit, err := parseIntParam(q, "limit")
	if err != nil {
		return p, err
	}
	p.Page, p.Limit = page, limit
	return p, nil
}

// parseIntParam returns 0 for an absent value (the service then applies the
// default) and an error for a present-but-non-numeric value.
func parseIntParam(q url.Values, key string) (int, error) {
	v := q.Get(key)
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, &paramError{key: key}
	}
	return n, nil
}

type paramError struct{ key string }

func (e *paramError) Error() string { return e.key + " must be an integer" }
