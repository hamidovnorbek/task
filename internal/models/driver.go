// Package models holds the core domain types and the sentinel errors that flow
// between the repository, service and HTTP layers.
package models

import (
	"time"

	"github.com/google/uuid"
)

// Status is the lifecycle state of a driver.
type Status string

const (
	StatusActive   Status = "active"
	StatusInactive Status = "inactive"
	StatusBlocked  Status = "blocked"
)

// IsValid reports whether s is one of the allowed statuses.
func (s Status) IsValid() bool {
	switch s {
	case StatusActive, StatusInactive, StatusBlocked:
		return true
	default:
		return false
	}
}

// Driver is a registered driver. DeletedAt backs soft deletion and is never
// exposed to clients (json:"-").
type Driver struct {
	ID            uuid.UUID  `json:"id"`
	FullName      string     `json:"full_name"`
	Phone         string     `json:"phone"`
	LicenseNumber string     `json:"license_number"`
	CarModel      string     `json:"car_model"`
	CarPlate      string     `json:"car_plate"`
	Status        Status     `json:"status"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
	DeletedAt     *time.Time `json:"-"`
}
