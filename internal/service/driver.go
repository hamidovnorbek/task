// Package service holds the business logic. It sits between the HTTP handlers
// and the repository, owning UUID generation, status defaulting and paging
// normalisation. It depends on the repository through an interface it declares
// itself, so it is unit-testable without a database.
package service

import (
	"context"

	"github.com/google/uuid"

	"github.com/hamidovnorbek/task/internal/models"
)

// DriverRepository is the persistence contract the service needs. Declaring it
// on the consumer side (here) keeps the abstraction owned by its user; the
// concrete *repository.DriverRepository satisfies it structurally.
type DriverRepository interface {
	Create(ctx context.Context, d *models.Driver) error
	CreateIdempotent(ctx context.Context, key, fingerprint string, d *models.Driver) (*models.Driver, bool, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Driver, error)
	List(ctx context.Context, f models.ListFilter) ([]models.Driver, int, error)
	Update(ctx context.Context, id uuid.UUID, u models.DriverUpdate) (*models.Driver, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status models.Status) (*models.Driver, error)
	SoftDelete(ctx context.Context, id uuid.UUID) error
}

// Paging defaults and bounds applied by List.
const (
	defaultPage  = 1
	defaultLimit = 20
	maxLimit     = 100
)

// DriverService implements the driver use cases.
type DriverService struct {
	repo DriverRepository
}

// NewDriverService wires the service to a repository.
func NewDriverService(repo DriverRepository) *DriverService {
	return &DriverService{repo: repo}
}

// CreateInput is the validated data needed to create a driver. Status may be
// empty, in which case the service applies the default.
type CreateInput struct {
	FullName      string
	Phone         string
	LicenseNumber string
	CarModel      string
	CarPlate      string
	Status        models.Status
}

// Create generates the id, applies the default status and persists the driver.
func (s *DriverService) Create(ctx context.Context, in CreateInput) (*models.Driver, error) {
	d := buildDriver(in)
	if err := s.repo.Create(ctx, d); err != nil {
		return nil, err
	}
	return d, nil
}

// CreateIdempotent creates a driver under an idempotency key, returning the
// driver and whether the call replayed an earlier create for the same key.
func (s *DriverService) CreateIdempotent(ctx context.Context, in CreateInput, key, fingerprint string) (*models.Driver, bool, error) {
	return s.repo.CreateIdempotent(ctx, key, fingerprint, buildDriver(in))
}

func buildDriver(in CreateInput) *models.Driver {
	status := in.Status
	if status == "" {
		status = models.StatusActive
	}
	return &models.Driver{
		ID:            uuid.New(),
		FullName:      in.FullName,
		Phone:         in.Phone,
		LicenseNumber: in.LicenseNumber,
		CarModel:      in.CarModel,
		CarPlate:      in.CarPlate,
		Status:        status,
	}
}

// Get returns a single active driver.
func (s *DriverService) Get(ctx context.Context, id uuid.UUID) (*models.Driver, error) {
	return s.repo.GetByID(ctx, id)
}

// ListResult bundles a page of drivers with the effective paging used, so the
// HTTP layer can build the response meta without re-deriving the clamp.
type ListResult struct {
	Drivers []models.Driver
	Total   int
	Page    int
	Limit   int
}

// List normalises paging (defaults + clamp) then delegates to the repository.
func (s *DriverService) List(ctx context.Context, f models.ListFilter) (ListResult, error) {
	f.Page, f.Limit = normalisePaging(f.Page, f.Limit)
	drivers, total, err := s.repo.List(ctx, f)
	if err != nil {
		return ListResult{}, err
	}
	return ListResult{Drivers: drivers, Total: total, Page: f.Page, Limit: f.Limit}, nil
}

// Update applies a partial update.
func (s *DriverService) Update(ctx context.Context, id uuid.UUID, u models.DriverUpdate) (*models.Driver, error) {
	return s.repo.Update(ctx, id, u)
}

// UpdateStatus changes a driver's status.
func (s *DriverService) UpdateStatus(ctx context.Context, id uuid.UUID, status models.Status) (*models.Driver, error) {
	return s.repo.UpdateStatus(ctx, id, status)
}

// Delete soft-deletes a driver.
func (s *DriverService) Delete(ctx context.Context, id uuid.UUID) error {
	return s.repo.SoftDelete(ctx, id)
}

func normalisePaging(page, limit int) (int, int) {
	if page < 1 {
		page = defaultPage
	}
	if limit < 1 {
		limit = defaultLimit
	}
	if limit > maxLimit {
		limit = maxLimit
	}
	return page, limit
}
