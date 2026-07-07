// Package repository is the persistence layer: raw SQL over a pgx pool. It
// translates Postgres-specific errors (no rows, 23505 unique violations) into
// the domain sentinel errors declared in the models package.
package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/hamidovnorbek/task/internal/models"
)

// driverColumns is the canonical column order shared by every read query and
// scanDriver, so a schema change is a one-line edit.
const driverColumns = `id, full_name, phone, license_number, car_model, car_plate, status, created_at, updated_at, deleted_at`

// insertDriverSQL is shared by Create and CreateIdempotent.
const insertDriverSQL = `
	INSERT INTO drivers (id, full_name, phone, license_number, car_model, car_plate, status)
	VALUES ($1, $2, $3, $4, $5, $6, $7)
	RETURNING created_at, updated_at`

// DriverRepository runs driver queries against a pgx connection pool.
type DriverRepository struct {
	pool *pgxpool.Pool
}

// NewDriverRepository wires the repository to a pool.
func NewDriverRepository(pool *pgxpool.Pool) *DriverRepository {
	return &DriverRepository{pool: pool}
}

// rowScanner is satisfied by both pgx.Row and pgx.Rows.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanDriver(row rowScanner) (*models.Driver, error) {
	var d models.Driver
	err := row.Scan(
		&d.ID, &d.FullName, &d.Phone, &d.LicenseNumber, &d.CarModel,
		&d.CarPlate, &d.Status, &d.CreatedAt, &d.UpdatedAt, &d.DeletedAt,
	)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// Create inserts a fully-formed driver. created_at/updated_at come back from the
// database. A unique violation is mapped to the matching conflict sentinel.
func (r *DriverRepository) Create(ctx context.Context, d *models.Driver) error {
	err := r.pool.QueryRow(ctx, insertDriverSQL,
		d.ID, d.FullName, d.Phone, d.LicenseNumber, d.CarModel, d.CarPlate, d.Status,
	).Scan(&d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return mapConflict(err)
	}
	return nil
}

// CreateIdempotent creates a driver under an idempotency key and reports
// whether the call replayed an earlier create. The key row is inserted first,
// inside a transaction; its primary key serialises concurrent retries. On a
// repeated key it replays the original driver (matching fingerprint) or returns
// ErrIdempotencyKeyConflict (same key, different body).
func (r *DriverRepository) CreateIdempotent(ctx context.Context, key, fingerprint string, d *models.Driver) (*models.Driver, bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after a successful Commit

	// Reserve the key first. A duplicate here means another request already
	// owns it — by the time we see 23505 that request has committed, so we can
	// safely read its result from the pool.
	_, err = tx.Exec(ctx,
		`INSERT INTO idempotency_keys (key, driver_id, request_fingerprint) VALUES ($1, $2, $3)`,
		key, d.ID, fingerprint)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			_ = tx.Rollback(ctx)
			return r.replayIdempotent(ctx, key, fingerprint)
		}
		return nil, false, err
	}

	// Key reserved: create the driver in the same transaction.
	err = tx.QueryRow(ctx, insertDriverSQL,
		d.ID, d.FullName, d.Phone, d.LicenseNumber, d.CarModel, d.CarPlate, d.Status,
	).Scan(&d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		return nil, false, mapConflict(err) // rollback drops the reserved key too
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, false, err
	}
	return d, false, nil
}

// replayIdempotent returns the driver originally created for key, using the
// pool (the reserving transaction has already committed). deleted_at is ignored
// so a replay is faithful even if the driver was later soft-deleted.
func (r *DriverRepository) replayIdempotent(ctx context.Context, key, fingerprint string) (*models.Driver, bool, error) {
	var (
		driverID uuid.UUID
		storedFP string
	)
	err := r.pool.QueryRow(ctx,
		`SELECT driver_id, request_fingerprint FROM idempotency_keys WHERE key = $1`, key).
		Scan(&driverID, &storedFP)
	if err != nil {
		return nil, false, err
	}
	if storedFP != fingerprint {
		return nil, false, models.ErrIdempotencyKeyConflict
	}

	d, err := scanDriver(r.pool.QueryRow(ctx,
		`SELECT `+driverColumns+` FROM drivers WHERE id = $1`, driverID))
	if err != nil {
		return nil, false, err
	}
	return d, true, nil
}

// GetByID returns the active (non-deleted) driver with the given id.
func (r *DriverRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Driver, error) {
	q := `SELECT ` + driverColumns + ` FROM drivers WHERE id = $1 AND deleted_at IS NULL`
	d, err := scanDriver(r.pool.QueryRow(ctx, q, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, models.ErrDriverNotFound
		}
		return nil, err
	}
	return d, nil
}

// List returns a page of drivers plus the total count matching the filter. Both
// queries share one dynamically built WHERE clause with numbered placeholders.
func (r *DriverRepository) List(ctx context.Context, f models.ListFilter) ([]models.Driver, int, error) {
	conditions := []string{"deleted_at IS NULL"}
	args := []any{}

	if f.Status != nil {
		args = append(args, *f.Status)
		conditions = append(conditions, fmt.Sprintf("status = $%d", len(args)))
	}
	if f.Search != "" {
		args = append(args, "%"+escapeLike(f.Search)+"%")
		n := len(args)
		// Same bound parameter feeds both columns; LIKE wildcards in user input
		// are escaped, injection is already prevented by the placeholder.
		conditions = append(conditions, fmt.Sprintf(
			`(full_name ILIKE $%d ESCAPE '\' OR phone ILIKE $%d ESCAPE '\')`, n, n))
	}
	where := "WHERE " + strings.Join(conditions, " AND ")

	var total int
	if err := r.pool.QueryRow(ctx, "SELECT count(*) FROM drivers "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count drivers: %w", err)
	}

	listQ := "SELECT " + driverColumns + " FROM drivers " + where +
		fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", len(args)+1, len(args)+2)
	pageArgs := make([]any, 0, len(args)+2)
	pageArgs = append(pageArgs, args...)
	pageArgs = append(pageArgs, f.Limit, (f.Page-1)*f.Limit)

	rows, err := r.pool.Query(ctx, listQ, pageArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("query drivers: %w", err)
	}
	defer rows.Close()

	drivers := make([]models.Driver, 0, f.Limit)
	for rows.Next() {
		d, err := scanDriver(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan driver: %w", err)
		}
		drivers = append(drivers, *d)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate drivers: %w", err)
	}
	return drivers, total, nil
}

// Update applies a partial update. Only non-nil fields are written; updated_at
// is always refreshed. Missing row -> ErrDriverNotFound; 23505 -> conflict.
func (r *DriverRepository) Update(ctx context.Context, id uuid.UUID, u models.DriverUpdate) (*models.Driver, error) {
	set := []string{}
	args := []any{}
	add := func(col string, val any) {
		args = append(args, val)
		set = append(set, fmt.Sprintf("%s = $%d", col, len(args)))
	}

	if u.FullName != nil {
		add("full_name", *u.FullName)
	}
	if u.Phone != nil {
		add("phone", *u.Phone)
	}
	if u.LicenseNumber != nil {
		add("license_number", *u.LicenseNumber)
	}
	if u.CarModel != nil {
		add("car_model", *u.CarModel)
	}
	if u.CarPlate != nil {
		add("car_plate", *u.CarPlate)
	}
	set = append(set, "updated_at = now()")

	args = append(args, id)
	q := fmt.Sprintf(
		"UPDATE drivers SET %s WHERE id = $%d AND deleted_at IS NULL RETURNING %s",
		strings.Join(set, ", "), len(args), driverColumns,
	)

	d, err := scanDriver(r.pool.QueryRow(ctx, q, args...))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, models.ErrDriverNotFound
		}
		return nil, mapConflict(err)
	}
	return d, nil
}

// UpdateStatus changes only the status of an active driver.
func (r *DriverRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status models.Status) (*models.Driver, error) {
	q := `UPDATE drivers SET status = $1, updated_at = now()
	      WHERE id = $2 AND deleted_at IS NULL
	      RETURNING ` + driverColumns
	d, err := scanDriver(r.pool.QueryRow(ctx, q, status, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, models.ErrDriverNotFound
		}
		return nil, err
	}
	return d, nil
}

// SoftDelete stamps deleted_at on an active driver. Already-deleted or unknown
// ids yield ErrDriverNotFound.
func (r *DriverRepository) SoftDelete(ctx context.Context, id uuid.UUID) error {
	const q = `UPDATE drivers SET deleted_at = now(), updated_at = now()
	           WHERE id = $1 AND deleted_at IS NULL`
	tag, err := r.pool.Exec(ctx, q, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return models.ErrDriverNotFound
	}
	return nil
}

// mapConflict turns a Postgres unique-violation (23505) into the matching
// sentinel, keyed by the partial index name. Anything else passes through.
func mapConflict(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case "drivers_phone_active_uq":
			return models.ErrPhoneExists
		case "drivers_license_number_active_uq":
			return models.ErrLicenseExists
		case "drivers_car_plate_active_uq":
			return models.ErrPlateExists
		}
	}
	return err
}

// escapeLike escapes the LIKE/ILIKE metacharacters so user input is matched
// literally. The backslash is the escape char declared with ESCAPE '\'.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
