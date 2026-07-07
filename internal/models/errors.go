package models

import "errors"

// Sentinel errors form the shared vocabulary across layers: the repository
// returns them, the service passes them through, and the HTTP layer maps each
// one to a specific status code and error envelope. Handlers compare with
// errors.Is, so the concrete values must stay stable.
var (
	// ErrDriverNotFound is returned when no active driver matches the id.
	ErrDriverNotFound = errors.New("driver not found")

	// ErrPhoneExists / ErrLicenseExists / ErrPlateExists map a Postgres 23505
	// unique-violation on the corresponding partial index to a typed conflict.
	ErrPhoneExists   = errors.New("phone already exists")
	ErrLicenseExists = errors.New("license number already exists")
	ErrPlateExists   = errors.New("car plate already exists")

	// ErrIdempotencyKeyConflict means an Idempotency-Key was reused with a
	// different request body than the one it originally created.
	ErrIdempotencyKeyConflict = errors.New("idempotency key reused with a different request")
)
