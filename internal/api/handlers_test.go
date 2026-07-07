package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hamidovnorbek/task/internal/models"
	"github.com/hamidovnorbek/task/internal/service"
)

// apiFakeRepo is an in-memory repository used to drive the real service and
// router through httptest — no database involved.
type apiIdemRecord struct {
	driverID    uuid.UUID
	fingerprint string
}

type apiFakeRepo struct {
	byID map[uuid.UUID]*models.Driver
	idem map[string]apiIdemRecord
}

func newAPIFakeRepo() *apiFakeRepo {
	return &apiFakeRepo{
		byID: make(map[uuid.UUID]*models.Driver),
		idem: make(map[string]apiIdemRecord),
	}
}

func (f *apiFakeRepo) CreateIdempotent(ctx context.Context, key, fingerprint string, d *models.Driver) (*models.Driver, bool, error) {
	if rec, ok := f.idem[key]; ok {
		if rec.fingerprint != fingerprint {
			return nil, false, models.ErrIdempotencyKeyConflict
		}
		cp := *f.byID[rec.driverID]
		return &cp, true, nil
	}
	if err := f.Create(ctx, d); err != nil {
		return nil, false, err
	}
	f.idem[key] = apiIdemRecord{driverID: d.ID, fingerprint: fingerprint}
	return d, false, nil
}

func (f *apiFakeRepo) Create(_ context.Context, d *models.Driver) error {
	for _, ex := range f.byID {
		if ex.Phone == d.Phone {
			return models.ErrPhoneExists
		}
	}
	now := time.Now()
	d.CreatedAt, d.UpdatedAt = now, now
	cp := *d
	f.byID[d.ID] = &cp
	return nil
}

func (f *apiFakeRepo) GetByID(_ context.Context, id uuid.UUID) (*models.Driver, error) {
	if d, ok := f.byID[id]; ok {
		cp := *d
		return &cp, nil
	}
	return nil, models.ErrDriverNotFound
}

func (f *apiFakeRepo) List(_ context.Context, _ models.ListFilter) ([]models.Driver, int, error) {
	out := make([]models.Driver, 0, len(f.byID))
	for _, d := range f.byID {
		out = append(out, *d)
	}
	return out, len(out), nil
}

func (f *apiFakeRepo) Update(_ context.Context, id uuid.UUID, _ models.DriverUpdate) (*models.Driver, error) {
	if d, ok := f.byID[id]; ok {
		cp := *d
		return &cp, nil
	}
	return nil, models.ErrDriverNotFound
}

func (f *apiFakeRepo) UpdateStatus(_ context.Context, id uuid.UUID, s models.Status) (*models.Driver, error) {
	if d, ok := f.byID[id]; ok {
		d.Status = s
		cp := *d
		return &cp, nil
	}
	return nil, models.ErrDriverNotFound
}

func (f *apiFakeRepo) SoftDelete(_ context.Context, id uuid.UUID) error {
	if _, ok := f.byID[id]; !ok {
		return models.ErrDriverNotFound
	}
	delete(f.byID, id)
	return nil
}

func newTestRouter() (http.Handler, *apiFakeRepo) {
	repo := newAPIFakeRepo()
	svc := service.NewDriverService(repo)
	h := NewHandlers(svc)
	stubHealth := func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }
	return NewRouter(RouterDeps{Handlers: h, Healthz: stubHealth}), repo
}

func doJSON(t *testing.T, router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, path, http.NoBody)
	} else {
		r = httptest.NewRequest(method, path, strings.NewReader(body))
	}
	r.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, r)
	return rec
}

const validBody = `{"full_name":"Ali Valiyev","phone":"+998901234567","license_number":"AB1234567","car_model":"Cobalt","car_plate":"01A123BC"}`

func TestCreateDriver_ValidationError(t *testing.T) {
	router, _ := newTestRouter()

	rec := doJSON(t, router, http.MethodPost, "/api/v1/drivers",
		`{"full_name":"Ali Valiyev","phone":"12345","license_number":"AB","car_model":"Cobalt","car_plate":"01A"}`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}

	var env errorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("response is not a valid error envelope: %v", err)
	}
	if env.Error.Code != codeValidation {
		t.Errorf("error code = %q, want %q", env.Error.Code, codeValidation)
	}
	if env.Error.Message == "" {
		t.Error("error message is empty")
	}
}

func TestCreateDriver_UnknownFieldRejected(t *testing.T) {
	router, _ := newTestRouter()
	rec := doJSON(t, router, http.MethodPost, "/api/v1/drivers",
		`{"full_name":"Ali Valiyev","phone":"+998901234567","license_number":"AB1234567","car_model":"Cobalt","car_plate":"01A123BC","admin":true}`)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for unknown field", rec.Code)
	}
}

func TestCreateDriver_Success(t *testing.T) {
	router, _ := newTestRouter()

	rec := doJSON(t, router, http.MethodPost, "/api/v1/drivers", validBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201; body=%s", rec.Code, rec.Body.String())
	}

	var got models.Driver
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("cannot decode created driver: %v", err)
	}
	if got.ID == uuid.Nil {
		t.Error("created driver has no id")
	}
	if got.Status != models.StatusActive {
		t.Errorf("status = %q, want default active", got.Status)
	}
	// deleted_at must never be serialised.
	if strings.Contains(rec.Body.String(), "deleted_at") {
		t.Error("response leaked deleted_at field")
	}
}

func TestCreateDriver_DuplicatePhoneConflict(t *testing.T) {
	router, _ := newTestRouter()

	if rec := doJSON(t, router, http.MethodPost, "/api/v1/drivers", validBody); rec.Code != http.StatusCreated {
		t.Fatalf("seed create status = %d, want 201", rec.Code)
	}

	rec := doJSON(t, router, http.MethodPost, "/api/v1/drivers", validBody)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want 409", rec.Code)
	}
	var env errorEnvelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Error.Code != codePhoneConflict {
		t.Errorf("error code = %q, want %q", env.Error.Code, codePhoneConflict)
	}
}

func TestGetDriver_NotFound(t *testing.T) {
	router, _ := newTestRouter()
	rec := doJSON(t, router, http.MethodGet, "/api/v1/drivers/"+uuid.New().String(), "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	var env errorEnvelope
	_ = json.Unmarshal(rec.Body.Bytes(), &env)
	if env.Error.Code != codeNotFound {
		t.Errorf("error code = %q, want %q", env.Error.Code, codeNotFound)
	}
}

func TestGetDriver_InvalidID(t *testing.T) {
	router, _ := newTestRouter()
	rec := doJSON(t, router, http.MethodGet, "/api/v1/drivers/not-a-uuid", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for malformed id", rec.Code)
	}
}

func TestDeleteDriver_NoContent(t *testing.T) {
	router, repo := newTestRouter()

	rec := doJSON(t, router, http.MethodPost, "/api/v1/drivers", validBody)
	var created models.Driver
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	del := doJSON(t, router, http.MethodDelete, "/api/v1/drivers/"+created.ID.String(), "")
	if del.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", del.Code)
	}
	if del.Body.Len() != 0 {
		t.Errorf("204 response must have empty body, got %q", del.Body.String())
	}
	if _, ok := repo.byID[created.ID]; ok {
		t.Error("driver was not deleted from the store")
	}
}

func TestListDrivers_Envelope(t *testing.T) {
	router, _ := newTestRouter()
	_ = doJSON(t, router, http.MethodPost, "/api/v1/drivers", validBody)

	rec := doJSON(t, router, http.MethodGet, "/api/v1/drivers?page=1&limit=20", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	var resp struct {
		Data []models.Driver `json:"data"`
		Meta listMeta        `json:"meta"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("cannot decode list response: %v", err)
	}
	if resp.Meta.Page != 1 || resp.Meta.Limit != 20 || resp.Meta.Total != 1 {
		t.Errorf("meta = %+v, want page=1 limit=20 total=1", resp.Meta)
	}
	if len(resp.Data) != 1 {
		t.Errorf("data length = %d, want 1", len(resp.Data))
	}
}

func TestListDrivers_BadLimit(t *testing.T) {
	router, _ := newTestRouter()
	rec := doJSON(t, router, http.MethodGet, "/api/v1/drivers?limit=abc", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400 for non-numeric limit", rec.Code)
	}
}

func TestCreateDriver_Idempotency(t *testing.T) {
	router, _ := newTestRouter()
	const key = "req-2026-07-07-0001"

	post := func(body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/drivers", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Idempotency-Key", key)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, r)
		return rec
	}

	// First call creates the driver.
	first := post(validBody)
	if first.Code != http.StatusCreated {
		t.Fatalf("first call status = %d, want 201", first.Code)
	}
	var d1 models.Driver
	_ = json.Unmarshal(first.Body.Bytes(), &d1)

	// Retry with the same key and body: replayed, same driver, 200.
	second := post(validBody)
	if second.Code != http.StatusOK {
		t.Fatalf("replay status = %d, want 200", second.Code)
	}
	if second.Header().Get("Idempotent-Replayed") != "true" {
		t.Error("replay missing Idempotent-Replayed header")
	}
	var d2 models.Driver
	_ = json.Unmarshal(second.Body.Bytes(), &d2)
	if d1.ID != d2.ID {
		t.Errorf("replay returned a different driver: %s vs %s", d1.ID, d2.ID)
	}

	// Same key, different body: conflict.
	third := post(`{"full_name":"Other Person","phone":"+998911112233","license_number":"ZZ9","car_model":"Spark","car_plate":"99Z999ZZ"}`)
	if third.Code != http.StatusConflict {
		t.Fatalf("mismatched body status = %d, want 409", third.Code)
	}
	var env errorEnvelope
	_ = json.Unmarshal(third.Body.Bytes(), &env)
	if env.Error.Code != codeIdempotency {
		t.Errorf("error code = %q, want %q", env.Error.Code, codeIdempotency)
	}
}
