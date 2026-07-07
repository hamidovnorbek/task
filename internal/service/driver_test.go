package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/hamidovnorbek/task/internal/models"
)

// fakeRepo is a hand-written in-memory implementation of DriverRepository. No
// mocking framework: every line is explicit and easy to reason about.
type idemRecord struct {
	driverID    uuid.UUID
	fingerprint string
}

type fakeRepo struct {
	byID       map[uuid.UUID]*models.Driver
	idem       map[string]idemRecord
	lastFilter models.ListFilter
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		byID: make(map[uuid.UUID]*models.Driver),
		idem: make(map[string]idemRecord),
	}
}

// compile-time check that the fake satisfies the interface.
var _ DriverRepository = (*fakeRepo)(nil)

func (f *fakeRepo) Create(_ context.Context, d *models.Driver) error {
	for _, ex := range f.byID {
		switch {
		case ex.Phone == d.Phone:
			return models.ErrPhoneExists
		case ex.LicenseNumber == d.LicenseNumber:
			return models.ErrLicenseExists
		case ex.CarPlate == d.CarPlate:
			return models.ErrPlateExists
		}
	}
	now := time.Now()
	d.CreatedAt, d.UpdatedAt = now, now
	cp := *d
	f.byID[d.ID] = &cp
	return nil
}

func (f *fakeRepo) CreateIdempotent(ctx context.Context, key, fingerprint string, d *models.Driver) (*models.Driver, bool, error) {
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
	f.idem[key] = idemRecord{driverID: d.ID, fingerprint: fingerprint}
	return d, false, nil
}

func (f *fakeRepo) GetByID(_ context.Context, id uuid.UUID) (*models.Driver, error) {
	d, ok := f.byID[id]
	if !ok {
		return nil, models.ErrDriverNotFound
	}
	cp := *d
	return &cp, nil
}

func (f *fakeRepo) List(_ context.Context, filter models.ListFilter) ([]models.Driver, int, error) {
	f.lastFilter = filter
	out := make([]models.Driver, 0, len(f.byID))
	for _, d := range f.byID {
		out = append(out, *d)
	}
	return out, len(out), nil
}

func (f *fakeRepo) Update(_ context.Context, id uuid.UUID, u models.DriverUpdate) (*models.Driver, error) {
	d, ok := f.byID[id]
	if !ok {
		return nil, models.ErrDriverNotFound
	}
	if u.FullName != nil {
		d.FullName = *u.FullName
	}
	if u.Phone != nil {
		d.Phone = *u.Phone
	}
	if u.LicenseNumber != nil {
		d.LicenseNumber = *u.LicenseNumber
	}
	if u.CarModel != nil {
		d.CarModel = *u.CarModel
	}
	if u.CarPlate != nil {
		d.CarPlate = *u.CarPlate
	}
	d.UpdatedAt = time.Now()
	cp := *d
	return &cp, nil
}

func (f *fakeRepo) UpdateStatus(_ context.Context, id uuid.UUID, status models.Status) (*models.Driver, error) {
	d, ok := f.byID[id]
	if !ok {
		return nil, models.ErrDriverNotFound
	}
	d.Status = status
	d.UpdatedAt = time.Now()
	cp := *d
	return &cp, nil
}

func (f *fakeRepo) SoftDelete(_ context.Context, id uuid.UUID) error {
	if _, ok := f.byID[id]; !ok {
		return models.ErrDriverNotFound
	}
	delete(f.byID, id)
	return nil
}

func validInput() CreateInput {
	return CreateInput{
		FullName:      "Ali Valiyev",
		Phone:         "+998901234567",
		LicenseNumber: "AB1234567",
		CarModel:      "Cobalt",
		CarPlate:      "01A123BC",
	}
}

func TestCreate_DefaultsStatusAndGeneratesID(t *testing.T) {
	svc := NewDriverService(newFakeRepo())

	got, err := svc.Create(context.Background(), validInput())
	if err != nil {
		t.Fatalf("Create() unexpected error: %v", err)
	}
	if got.ID == uuid.Nil {
		t.Error("Create() did not generate an id")
	}
	if got.Status != models.StatusActive {
		t.Errorf("Create() status = %q, want default %q", got.Status, models.StatusActive)
	}
}

func TestCreate_DuplicatePhoneConflict(t *testing.T) {
	svc := NewDriverService(newFakeRepo())
	ctx := context.Background()

	if _, err := svc.Create(ctx, validInput()); err != nil {
		t.Fatalf("first Create() failed: %v", err)
	}

	dup := validInput()
	dup.LicenseNumber = "OTHER"
	dup.CarPlate = "02B456CD"
	_, err := svc.Create(ctx, dup)
	if !errors.Is(err, models.ErrPhoneExists) {
		t.Fatalf("Create() error = %v, want ErrPhoneExists", err)
	}
}

func TestGet_NotFound(t *testing.T) {
	svc := NewDriverService(newFakeRepo())
	_, err := svc.Get(context.Background(), uuid.New())
	if !errors.Is(err, models.ErrDriverNotFound) {
		t.Fatalf("Get() error = %v, want ErrDriverNotFound", err)
	}
}

func TestList_NormalisesPaging(t *testing.T) {
	tests := []struct {
		name              string
		page, limit       int
		wantPage, wantLim int
	}{
		{"defaults applied", 0, 0, 1, 20},
		{"limit clamped to max", 1, 500, 1, 100},
		{"negative page reset", -3, 10, 1, 10},
		{"within bounds untouched", 2, 50, 2, 50},
		{"limit exactly max", 1, 100, 1, 100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := newFakeRepo()
			svc := NewDriverService(fake)

			_, err := svc.List(context.Background(), models.ListFilter{Page: tt.page, Limit: tt.limit})
			if err != nil {
				t.Fatalf("List() error: %v", err)
			}
			if fake.lastFilter.Page != tt.wantPage || fake.lastFilter.Limit != tt.wantLim {
				t.Errorf("normalised paging = (page=%d, limit=%d), want (page=%d, limit=%d)",
					fake.lastFilter.Page, fake.lastFilter.Limit, tt.wantPage, tt.wantLim)
			}
		})
	}
}

func TestUpdateStatus_HappyPath(t *testing.T) {
	fake := newFakeRepo()
	svc := NewDriverService(fake)
	ctx := context.Background()

	created, err := svc.Create(ctx, validInput())
	if err != nil {
		t.Fatalf("Create() failed: %v", err)
	}

	updated, err := svc.UpdateStatus(ctx, created.ID, models.StatusBlocked)
	if err != nil {
		t.Fatalf("UpdateStatus() error: %v", err)
	}
	if updated.Status != models.StatusBlocked {
		t.Errorf("status = %q, want %q", updated.Status, models.StatusBlocked)
	}
}

func TestDelete_NotFound(t *testing.T) {
	svc := NewDriverService(newFakeRepo())
	err := svc.Delete(context.Background(), uuid.New())
	if !errors.Is(err, models.ErrDriverNotFound) {
		t.Fatalf("Delete() error = %v, want ErrDriverNotFound", err)
	}
}
