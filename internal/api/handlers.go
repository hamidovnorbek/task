package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/hamidovnorbek/task/internal/models"
	"github.com/hamidovnorbek/task/internal/service"
)

// Handlers holds the dependencies for the driver HTTP endpoints.
type Handlers struct {
	svc *service.DriverService
}

// NewHandlers builds the driver handlers around a service.
func NewHandlers(svc *service.DriverService) *Handlers {
	return &Handlers{svc: svc}
}

// CreateDriver handles POST /api/v1/drivers.
func (h *Handlers) CreateDriver(w http.ResponseWriter, r *http.Request) {
	var req CreateDriverRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, "invalid request body: "+err.Error())
		return
	}
	if err := req.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, codeValidation, err.Error())
		return
	}

	driver, err := h.svc.Create(r.Context(), service.CreateInput{
		FullName:      req.FullName,
		Phone:         req.Phone,
		LicenseNumber: req.LicenseNumber,
		CarModel:      req.CarModel,
		CarPlate:      req.CarPlate,
		Status:        models.Status(req.Status),
	})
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
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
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
