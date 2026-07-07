package api

import (
	"strings"
	"testing"
)

func ptr[T any](v T) *T { return &v }

func TestCreateDriverRequest_Validate(t *testing.T) {
	valid := CreateDriverRequest{
		FullName:      "Ali Valiyev",
		Phone:         "+998901234567",
		LicenseNumber: "AB1234567",
		CarModel:      "Chevrolet Cobalt",
		CarPlate:      "01A123BC",
	}

	tests := []struct {
		name    string
		mutate  func(r *CreateDriverRequest)
		wantErr bool
	}{
		{"valid", func(*CreateDriverRequest) {}, false},
		{"valid with explicit status", func(r *CreateDriverRequest) { r.Status = "blocked" }, false},

		{"name too short (2 ascii)", func(r *CreateDriverRequest) { r.FullName = "Al" }, true},
		{"name min boundary (3 ascii)", func(r *CreateDriverRequest) { r.FullName = "Abc" }, false},
		{"name max boundary (100 ascii)", func(r *CreateDriverRequest) { r.FullName = strings.Repeat("a", 100) }, false},
		{"name too long (101 ascii)", func(r *CreateDriverRequest) { r.FullName = strings.Repeat("a", 101) }, true},

		// Rune vs byte: Cyrillic chars are 2 bytes each. A byte-based length check
		// would misjudge all of these.
		{"cyrillic 2 runes invalid", func(r *CreateDriverRequest) { r.FullName = strings.Repeat("я", 2) }, true},
		{"cyrillic 100 runes valid (200 bytes)", func(r *CreateDriverRequest) { r.FullName = strings.Repeat("я", 100) }, false},
		{"cyrillic 101 runes invalid", func(r *CreateDriverRequest) { r.FullName = strings.Repeat("я", 101) }, true},
		{"whitespace-only name", func(r *CreateDriverRequest) { r.FullName = "     " }, true},

		{"phone missing plus", func(r *CreateDriverRequest) { r.Phone = "998901234567" }, true},
		{"phone wrong country", func(r *CreateDriverRequest) { r.Phone = "+998" }, true},
		{"phone too many digits", func(r *CreateDriverRequest) { r.Phone = "+9989012345678" }, true},
		{"phone too few digits", func(r *CreateDriverRequest) { r.Phone = "+99890123456" }, true},
		{"phone with letters", func(r *CreateDriverRequest) { r.Phone = "+99890123456a" }, true},
		{"phone empty", func(r *CreateDriverRequest) { r.Phone = "" }, true},

		{"missing license", func(r *CreateDriverRequest) { r.LicenseNumber = "" }, true},
		{"missing car model", func(r *CreateDriverRequest) { r.CarModel = "" }, true},
		{"missing car plate", func(r *CreateDriverRequest) { r.CarPlate = "" }, true},
		{"invalid status", func(r *CreateDriverRequest) { r.Status = "deleted" }, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := valid
			tt.mutate(&req)
			err := req.Validate()
			if tt.wantErr != (err != nil) {
				t.Fatalf("Validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestUpdateDriverRequest_Validate(t *testing.T) {
	tests := []struct {
		name    string
		req     UpdateDriverRequest
		wantErr bool
	}{
		{"no fields at all", UpdateDriverRequest{}, true},
		{"single valid field", UpdateDriverRequest{CarModel: ptr("Malibu")}, false},
		{"valid phone update", UpdateDriverRequest{Phone: ptr("+998911112233")}, false},
		{"invalid phone update", UpdateDriverRequest{Phone: ptr("12345")}, true},
		{"blank required field", UpdateDriverRequest{CarPlate: ptr("")}, true},
		{"short name update", UpdateDriverRequest{FullName: ptr("Al")}, true},
		{"multiple fields one invalid", UpdateDriverRequest{
			FullName: ptr("Valid Name"),
			Phone:    ptr("bad"),
		}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.req.Validate(); tt.wantErr != (err != nil) {
				t.Fatalf("Validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestUpdateStatusRequest_Validate(t *testing.T) {
	tests := []struct {
		name    string
		status  string
		wantErr bool
	}{
		{"active", "active", false},
		{"inactive", "inactive", false},
		{"blocked", "blocked", false},
		{"empty", "", true},
		{"invalid", "paused", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := UpdateStatusRequest{Status: tt.status}
			if err := r.Validate(); tt.wantErr != (err != nil) {
				t.Fatalf("Validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

func TestListParams_Validate(t *testing.T) {
	tests := []struct {
		name    string
		status  string
		wantErr bool
	}{
		{"no status filter", "", false},
		{"valid status filter", "active", false},
		{"invalid status filter", "banned", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := ListParams{Status: tt.status}
			if err := p.Validate(); tt.wantErr != (err != nil) {
				t.Fatalf("Validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}
