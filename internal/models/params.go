package models

// ListFilter holds the parameters for a paginated driver listing. Page and
// Limit are already normalised by the service (defaults applied, limit clamped)
// before they reach the repository.
type ListFilter struct {
	Page   int
	Limit  int
	Status *Status // nil = no status filter
	Search string  // "" = no search
}

// DriverUpdate carries the fields a PATCH may change. A nil pointer means the
// field was omitted from the request and must be left untouched. Status is
// intentionally absent: it is changed only through the dedicated status
// endpoint, keeping the two update paths distinct.
type DriverUpdate struct {
	FullName      *string
	Phone         *string
	LicenseNumber *string
	CarModel      *string
	CarPlate      *string
}
