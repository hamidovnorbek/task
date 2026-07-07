package api

// Request DTOs for the driver endpoints. They are decoded from JSON and
// validated before anything touches the service or database.

// CreateDriverRequest is the body of POST /api/v1/drivers. Status is optional
// and defaults to "active" when omitted.
type CreateDriverRequest struct {
	FullName      string `json:"full_name"`
	Phone         string `json:"phone"`
	LicenseNumber string `json:"license_number"`
	CarModel      string `json:"car_model"`
	CarPlate      string `json:"car_plate"`
	Status        string `json:"status"`
}

// UpdateDriverRequest is the body of PATCH /api/v1/drivers/{id}. Every field is
// a pointer so that "field absent" (nil) is distinguishable from "field set to
// empty". Status is not updatable here — the dedicated status endpoint owns it.
type UpdateDriverRequest struct {
	FullName      *string `json:"full_name"`
	Phone         *string `json:"phone"`
	LicenseNumber *string `json:"license_number"`
	CarModel      *string `json:"car_model"`
	CarPlate      *string `json:"car_plate"`
}

// UpdateStatusRequest is the body of PATCH /api/v1/drivers/{id}/status.
type UpdateStatusRequest struct {
	Status string `json:"status"`
}

// ListParams holds the already-parsed query parameters of GET /api/v1/drivers.
// Page/Limit normalisation (defaults, clamping) happens in the service layer.
type ListParams struct {
	Page   int
	Limit  int
	Status string
	Search string
}
